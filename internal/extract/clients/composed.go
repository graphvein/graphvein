package clients

import (
	"regexp"
	"strings"
)

// composedAuthority reads a URL whose authority is built from parts (row
// OB-A5 of docs/contract/claims/outbound-http.md for TypeScript): a
// literal scheme `http://` or `https://`, then a host that is an OB-E5
// environment read (`process.env.X`, optionally `|| "d"` or `?? "d"`),
// written directly or through a module-level binding declared once and
// never written again, then a literal that starts the port (`:8080/...`)
// or the path. It returns the attribute composed_authority, which only
// the TypeScript server-side pass reads (browser code keeps the call
// dynamic), and false for any other form.
func (r *resolver) composedAuthority(file string, scope int, pieces []piece) (map[string]any, bool) {
	var parts []piece
	for _, p := range pieces {
		if p.literal && len(parts) > 0 && parts[len(parts)-1].literal {
			parts[len(parts)-1].text += p.text
		} else {
			parts = append(parts, p)
		}
	}
	if len(parts) < 2 || !parts[0].literal || parts[1].literal {
		return nil, false
	}
	scheme := strings.ToLower(parts[0].text)
	if scheme != "http://" && scheme != "https://" {
		return nil, false
	}
	env, def, hasDefault, ok := r.hostEnv(file, scope, parts[1].expression)
	if !ok {
		return nil, false
	}
	rest := parts[2:]
	port := ""
	if len(rest) > 0 && rest[0].literal {
		text := rest[0].text
		if m := portLead.FindStringSubmatch(text); m != nil {
			port, text = m[1], text[len(m[0]):]
		}
		if text != "" && text[0] != '/' {
			return nil, false
		}
		rest = append([]piece{{literal: true, text: text}}, rest[1:]...)
	} else if len(rest) > 0 {
		// A dynamic piece right after the host is still the authority.
		return nil, false
	}
	if len(rest) == 0 || rest[0].text == "" && len(rest) == 1 {
		rest = []piece{{literal: true, text: "/"}}
	}
	if !strings.HasPrefix(rest[0].text, "/") {
		return nil, false
	}
	u := r.template(file, scope, rest)
	if !u.valid || u.origin != "" {
		return nil, false
	}
	a := map[string]any{"scheme": strings.TrimSuffix(scheme, "://"), "host_env": env, "template": u.path}
	if hasDefault {
		a["host_default"] = def
	}
	if port != "" {
		a["port"] = port
	}
	if u.slash && u.path != "/" {
		a["trailing_slash"] = true
	}
	return a, true
}

// composedEligible reports a request whose URL alone decides where it
// goes: fetch (and undici's and node-fetch's), npm request without a
// baseUrl, axios without a base or allowAbsoluteUrls (an absolute URL
// ignores baseURL).
func (r *resolver) composedEligible(file string, scope int, q request) bool {
	if q.pageOrigin || q.object.absoluteAppended {
		return false
	}
	if _, ok := property(q.config, "allowAbsoluteUrls"); ok {
		return false
	}
	switch q.library {
	case "fetch", "axios", libraryUndici:
		return true
	case LibraryEffect:
		return !q.effect.Unread && q.effect.Base == nil
	case libraryRequest:
		_, has, known := r.option(file, scope, q, "baseUrl")
		return known && !has
	}
	return false
}

// portLead is a literal port right after the host.
var portLead = regexp.MustCompile(`^:([0-9]{1,5})`)

// processEnv is `process.env.X` in the compact spelling.
var processEnv = regexp.MustCompile(`^process\.env\.([A-Za-z_$][A-Za-z0-9_$]*)$`)

// hostEnv reads a host expression: `process.env.X`, `process.env.X || "d"`
// or `?? "d"`, directly or as the value of a module-level binding that is
// declared once and holds its initializer at every read (a `const`, or a
// `let` or `var` no write site names).
func (r *resolver) hostEnv(file string, scope int, e expr) (env, def string, hasDefault, ok bool) {
	if e.Kind == "identifier" {
		b, at, found := r.binding(file, scope, e.Name)
		if !found || at != 0 || b.Module != "" {
			return "", "", false, false
		}
		mb, _, found, _ := newEvaluation(r).binding(evaluationContext{file: file}, e.Name)
		if !found {
			return "", "", false, false
		}
		v := mb.Evaluation
		// A string is immutable: references passed to calls do not
		// change it; only a write of the name (or dynamic code, which
		// marks every binding Mutated) does. An importer cannot assign
		// an imported binding.
		if v == nil || !v.Single || v.Mutated || v.Reassigned || v.Helper != nil {
			return "", "", false, false
		}
		e = b.Value
	}
	if m := processEnv.FindStringSubmatch(compact(e.Text)); m != nil && envMember(e) {
		return m[1], "", false, true
	}
	if e.Kind == "binary_expression" && (e.Operator() == "||" || e.Operator() == "??") && len(e.Parts()) == 2 {
		left, right := e.Parts()[0], e.Parts()[1]
		m := processEnv.FindStringSubmatch(compact(left.Text))
		if m == nil || !envMember(left) || right.Kind != "literal" {
			return "", "", false, false
		}
		return m[1], right.Name, true, true
	}
	return "", "", false, false
}
