package clients

import (
	"fmt"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/secretclass"
)

// Declared environment bases (ADR 0108, rows HR-20..HR-23 of
// docs/contract/claims/help-read-more.md): graphvein.yaml's
// clients.env_bases states the value an unresolved base expression holds
// in each environment, and which environment the index links with (use).
// It is read at link time only, never in cached syntax. A call whose
// unresolved base is exactly a declared expression, and whose used value
// is a path ("/" or "/api"), gets that path as its configured base, so the
// matcher compares its full path (the exact tier, 0.9 at most: inferred,
// never a fact). Every such call carries user_declared_env_base and the
// declared_env_base attribute naming the declaration. An origin value
// (http://...) applies to links by the path part it implies ("/" when it
// has none, config.EnvBase.LinkPath): the server itself is the user's
// statement, which the assumption names; the repository does not prove
// it.

// AssumeUserDeclaredEnvBase is the assumption id of every call whose base
// comes from a clients.env_bases declaration.
const AssumeUserDeclaredEnvBase = "user_declared_env_base"

// EnvBaseUnapplied is the transient attribute holding a call's base and
// paths as read before a declared environment base rewrote them; the
// server-side pass restores a server-side call from it and removes it
// from every call before anything is stored.
const EnvBaseUnapplied = "env_base_unapplied"

// EnvBaseNotApplied reasons, as the preview and the questions list name
// them.
const (
	EnvBaseOrigin = "origin_value"
	EnvBaseMixed  = "mixed_bases"
)

// envBaseApplicable reports whether a declaration's used value applies to
// links: a path, or an origin through the path part it implies.
func envBaseApplicable(b config.EnvBase) bool {
	return b.LinkPath() != ""
}

// applyEnvBase rewrites a call's freshly built path attributes when its
// unresolved base is a declared expression (before matching). ev's base
// table follows the rewritten templates, as linkPaths reads it.
func applyEnvBase(attrs map[string]any, ev *evaluation, bases map[string]config.EnvBase) {
	if len(bases) == 0 || attrs["base"] != "unresolved" {
		return
	}
	expression, _ := attrs["base_expression"].(string)
	b, ok := bases[secretclass.StoredText(expression)]
	if !ok || !envBaseApplicable(b) {
		return
	}
	if own, ok := attrs[EnvBaseUnapplied].(map[string]any); ok {
		// The declaration says what the base is: no address below a path
		// the source writes in its place stands (row AB-2).
		attrs["paths"] = own["paths"]
	}
	paths, _ := attrs["paths"].([]map[string]any)
	for _, p := range paths {
		if e, has := p["base_expression"]; has && e != expression {
			return
		}
		if p["origin_resolution"] == "unresolved" && b.LinkPath() != "/" {
			// The base gives the origin only: a path value is not a
			// statement about it.
			return
		}
	}
	value := b.LinkPath()
	// The call as read before the declaration, for the server-side pass
	// (internal/extract/outboundts), which places a server-side call by
	// the declared origin's host and port instead (row SI-D4) and removes
	// this attribute from every call.
	for _, p := range paths {
		StripBaseReading(p)
	}
	unapplied := map[string]any{"base": attrs["base"], "base_expression": attrs["base_expression"]}
	var before []map[string]any
	for _, p := range paths {
		c := make(map[string]any, len(p))
		for k, v := range p {
			c[k] = v
		}
		before = append(before, c)
	}
	unapplied["paths"] = before
	attrs[EnvBaseUnapplied] = unapplied
	for _, p := range paths {
		template, isTemplate := p["template"].(string)
		if !isTemplate {
			continue
		}
		oldKey := fmt.Sprint(p["template"], p["trailing_slash"])
		if p["origin_resolution"] == "unresolved" {
			delete(p, "origin_resolution")
		} else if value != "/" {
			template = normalize(value + "/" + template)
			p["template"] = template
		}
		if _, has := p["base"]; has {
			p["base"] = "configured"
		}
		delete(p, "base_expression")
		if ev != nil {
			delete(ev.bases, oldKey)
			ev.bases[fmt.Sprint(p["template"], p["trailing_slash"])] = "configured"
		}
	}
	attrs["base"] = "configured"
	delete(attrs, "base_expression")
	attrs["declared_env_base"] = map[string]any{"expression": b.Expression, "environment": b.Use, "value": b.UsedValue()}
}

// declaredEnvBaseAttributes adds the assumption after every other the
// matcher stored.
func declaredEnvBaseAttributes(attrs map[string]any) {
	if _, ok := attrs["declared_env_base"]; !ok {
		return
	}
	list, _ := attrs["assumes"].([]string)
	attrs["assumes"] = append(append([]string(nil), list...), AssumeUserDeclaredEnvBase)
}

// DeclaredEnvBaseText is the shown text of the user_declared_env_base
// assumption of a call whose stored declared_env_base attribute names a
// declaration; "" when it names none.
func DeclaredEnvBaseText(attrs map[string]any) string {
	d, ok := attrs["declared_env_base"].(map[string]any)
	if !ok {
		return ""
	}
	e, _ := d["expression"].(string)
	env, _ := d["environment"].(string)
	v, _ := d["value"].(string)
	if e == "" || env == "" || v == "" {
		return ""
	}
	return fmt.Sprintf("declared by you in graphvein.yaml (clients.env_bases): %s holds %s in %s, the environment links use; the source does not prove this value", e, v, env)
}

// envBaseIndex keys the declarations by expression.
func envBaseIndex(list []config.EnvBase) map[string]config.EnvBase {
	out := map[string]config.EnvBase{}
	for _, b := range list {
		out[b.Expression] = b
	}
	return out
}

// ApplyEnvBaseStored returns a copy of a stored call's attributes with the
// declarations applied as the link pass applies them (the preview of
// "Help Graphvein read more" reruns the matcher on it); attrs is not
// changed.
func ApplyEnvBaseStored(attrs map[string]any, bases []config.EnvBase) map[string]any {
	out := map[string]any{}
	for k, v := range attrs {
		out[k] = v
	}
	var paths []map[string]any
	for _, p := range objectList(attrs["paths"]) {
		c := map[string]any{}
		for k, v := range p {
			c[k] = v
		}
		paths = append(paths, c)
	}
	out["paths"] = paths
	applyEnvBase(out, nil, envBaseIndex(bases))
	delete(out, EnvBaseUnapplied)
	return out
}
