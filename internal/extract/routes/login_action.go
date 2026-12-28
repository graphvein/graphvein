package routes

import (
	"path"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Login checks of Next.js server actions (row LC-28 of
// docs/contract/claims/login-checks.md).

// tsNoData are packages whose functions neither read nor write data: they
// shape or check values. Every other package may reach a database.
var tsNoData = setOfNames(`next react react-dom zod yup joi ajv valibot superstruct class-validator class-transformer crypto buffer path url util querystring bcrypt bcryptjs argon2 jose
	jsonwebtoken uuid nanoid dayjs moment date-fns ms qs winston pino debug http-status-codes http-status http-errors slugify clsx`)

// Touches implements logincheck.Toucher.
func (h *tsLogin) Touches(c *logincheck.Call) bool {
	if !h.action {
		// Only an action is judged by the data it reaches.
		return false
	}
	if c.Recv != nil && (c.Recv.K == logincheck.Thing || c.Recv.Shown || c.Recv.Cred && c.Recv.K != logincheck.Unknown) {
		return false
	}
	name := c.Expr.O.Dotted()
	p, external := strings.CutPrefix(c.Callee.S, tsExternal)
	if !external {
		return !logincheck.Harmless(name)
	}
	module, member, _ := strings.Cut(p, "#")
	module = strings.TrimPrefix(module, "node:")
	switch {
	case module == "":
		return member == "fetch"
	case tsNoData[module] || strings.HasPrefix(module, "next/") || strings.HasPrefix(module, "lodash") || strings.HasPrefix(module, "date-fns/"):
		return false
	case speaks(module):
		return false
	case strings.HasPrefix(module, "@supabase/"):
		// Making a client and asking for the login read no data.
		return !strings.HasPrefix(member, "create") || strings.Contains(member, "().") && !strings.Contains(member, "().auth.")
	}
	return true
}

// actionWay decides the login check of a server action.
func (h *tsLogin) actionWay(info *routeInfo) logincheck.Result {
	way := &logincheck.Way{}
	h.action = true
	n := info.node
	h.actionFile(way, n)
	fn := h.nextFunction(info, false)
	if fn == nil {
		way.AddReason(logincheck.CauseHandler, logincheck.Step{}, "")
		return way.Result()
	}
	// What a visitor sends is not known.
	args := make([]logincheck.Value, len(fn.Fn.Params))
	for i := range args {
		args[i] = logincheck.Value{Shown: true}
	}
	run := func(y logincheck.Reply) ([]logincheck.End, bool) {
		return logincheck.FollowReply(h, fn, args, nil, logincheck.Depth, y)
	}
	ends, ok := run(logincheck.Reply{})
	signedIn, _ := run(logincheck.Reply{Login: true})
	j := logincheck.JudgeAction(ends, ok, signedIn)
	addHandler(way, h, fn, args, nil, j, false)
	r := way.Result()
	for i := range r.Checks {
		if r.Checks[i].Place == logincheck.PlaceHandler {
			r.Checks[i].Rule = "LC-28"
		}
	}
	return r
}

// actionFile notes a middleware file above the action. An action is a request
// to the page that shows it, and which pages do is not read, so the file is a
// reason unless it asks for no login at all.
func (h *tsLogin) actionFile(way *logincheck.Way, n *contract.Node) {
	for dir := path.Dir(n.File); ; dir = path.Dir(dir) {
		for _, name := range []string{"middleware", "proxy"} {
			for _, ext := range []string{".ts", ".js", ".mjs", ".mts"} {
				file := strings.TrimPrefix(path.Join(dir, name+ext), "./")
				if !h.runsForPages(file, name) {
					continue
				}
				one, s, ok := h.nextFileJudged(file, name)
				if ok && one.Verdict == logincheck.Neutral {
					way.AddStep(s)
				} else {
					way.AddReason(logincheck.CausePath, s, "")
				}
				return
			}
		}
		if dir == "." || dir == "/" {
			return
		}
	}
}

// runsForPages reports a file that Next.js runs in front of pages: it exports
// middleware or proxy, or the config of one.
func (h *tsLogin) runsForPages(file, name string) bool {
	f, ok := h.l.r.files[file]
	if !ok || f.Routes == nil || len(f.Routes.Scopes) == 0 {
		return ok
	}
	for _, export := range []string{name, "@default", "config"} {
		if _, ok := f.Routes.Scopes[0].Bindings[export]; ok {
			return true
		}
	}
	return slices.ContainsFunc(f.ExportClauses, func(c facts.ExportClause) bool { return c.Alias == name || c.Alias == "default" })
}
