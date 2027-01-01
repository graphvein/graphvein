// Package listeners reads the ports the programs of a repository listen on
// from their code (rows LP-1, LP-6 and LP-7 of
// docs/extract/service-identity.md), once and before any pass that places a
// call: Python, JavaScript, Go, Rust and page calls then see the same
// listeners.
package listeners

import (
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Input is the cached syntax the pass reads.
type Input struct {
	TypeScript, Go map[string]facts.Facts
	// Python are the listeners of Python code (pycalls.Listeners).
	Python []contract.Node
	// Folders are the application folders (identity.AppFolders).
	Folders []string
	Tests   testscope.Rules
}

// Link gives one service_listener node per listen call. A test's server is
// no service.
func Link(in Input) []contract.Node {
	out := append([]contract.Node(nil), in.Python...)
	for _, file := range facts.Paths(in.TypeScript) {
		r := in.TypeScript[file].Routes
		if r == nil || testscope.Classify(file, in.Tests) == testscope.Test {
			continue
		}
		for _, c := range r.Clients {
			e := c.Expression
			if e.Kind != "call_expression" || e.Object == nil || e.Object.Kind != "member_expression" || e.Object.Name != "listen" || e.Object.Object == nil || len(e.Args) == 0 {
				continue
			}
			if !server(r, c.Scope, *e.Object.Object) {
				continue
			}
			if port, env, ok := jsPort(r, c.Scope, e.Args[0], 0); ok {
				out = append(out, node(in, file, c.Span.StartLine, port, env, "listen in "+file))
			}
		}
	}
	for _, file := range facts.Paths(in.Go) {
		g := in.Go[file]
		if g.Go == nil || g.Go.Routes == nil || testscope.Classify(file, in.Tests) == testscope.Test {
			continue
		}
		name := netHTTP(g.Imports)
		if name == "" {
			continue
		}
		for _, fn := range g.Go.Routes.Funcs {
			for _, c := range fn.Calls {
				if port, call, ok := goPort(c.Call, name); ok {
					out = append(out, node(in, file, c.Span.StartLine, port, "", "http."+call+" in "+file))
				}
			}
			for _, b := range fn.Bindings {
				for _, v := range b.Values {
					if port, call, ok := goPort(v, name); ok {
						out = append(out, node(in, file, b.Span.StartLine, port, "", "http."+call+" in "+file))
					}
				}
			}
			for _, b := range fn.Returns {
				for _, v := range b.Values {
					if port, call, ok := goPort(v, name); ok {
						out = append(out, node(in, file, b.Span.StartLine, port, "", "http."+call+" in "+file))
					}
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Identity < out[j].Identity })
	unique := out[:0]
	for i, n := range out {
		if i == 0 || n.Identity != out[i-1].Identity {
			unique = append(unique, n)
		}
	}
	return unique
}

// node is the listener of the program that holds a file: its application
// folder, or the file's own folder where the only application folder is the
// repository.
func node(in Input, file string, line int, port, env, detail string) contract.Node {
	folder := path.Dir(file)
	best := ""
	for _, f := range in.Folders {
		if f != "." && strings.HasPrefix(file, f+"/") && len(f) > len(best) {
			best = f
		}
	}
	if best != "" {
		folder = best
	}
	return identity.ProgramListener(file, line, port, folder, env, detail)
}

// server reports the receiver of a listen call that is a server: a call, or
// a name the file binds to one (express(), http.createServer(...), await
// NestFactory.create(...)).
func server(r *facts.RouteFacts, scope int, e facts.RouteExpr) bool {
	switch e.Kind {
	case "await_expression", "call_expression", "new_expression":
		return true
	case "identifier":
		b, _, ok := binding(r, scope, e.Name)
		if !ok {
			return false
		}
		// An imported application, or one a call makes.
		return b.Module != "" || b.Value.Kind == "call_expression" || b.Value.Kind == "new_expression" || b.Value.Kind == "await_expression"
	}
	return false
}

func binding(r *facts.RouteFacts, scope int, name string) (facts.RouteBinding, int, bool) {
	for at := scope; at >= 0 && at < len(r.Scopes); at = r.Scopes[at].Parent {
		if b, ok := r.Scopes[at].Bindings[name]; ok {
			return b, at, true
		}
	}
	return facts.RouteBinding{}, 0, false
}

// jsPort reads a port argument: a number, `process.env.X || <number>` (or
// `??`), or a const holding one of them. env is X.
func jsPort(r *facts.RouteFacts, scope int, e facts.RouteExpr, depth int) (port, env string, ok bool) {
	text := strings.Join(strings.Fields(e.Text), "")
	if isPort(text) {
		return text, "", true
	}
	if e.Kind == "identifier" && depth < 2 {
		b, at, found := binding(r, scope, e.Name)
		if !found || b.Mutable || b.Module != "" {
			return "", "", false
		}
		return jsPort(r, at, b.Value, depth+1)
	}
	for _, op := range []string{"||", "??"} {
		read, def, cut := strings.Cut(text, op)
		name, isEnv := strings.CutPrefix(read, "process.env.")
		def = strings.Trim(def, `"'`)
		if cut && isEnv && envName(name) && isPort(def) {
			return def, name, true
		}
	}
	return "", "", false
}

func envName(s string) bool {
	return s != "" && !strings.ContainsFunc(s, func(r rune) bool {
		return !(r == '_' || r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z')
	})
}

func isPort(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n > 0 && n < 65536 && strconv.Itoa(n) == s
}

// netHTTP is the name a Go file imports net/http by.
func netHTTP(list []facts.Import) string {
	for _, i := range list {
		if i.Module == "net/http" {
			for name := range i.Bindings {
				if name != "_" && name != "." {
					return name
				}
			}
		}
	}
	return ""
}

// goPort is the port of http.ListenAndServe(":<number>", ...) or
// ListenAndServeTLS, also inside log.Fatal(...). call names the function.
func goPort(e facts.GoExpr, name string) (port, call string, ok bool) {
	if e.Kind != facts.GoCall || e.Callee == nil {
		return "", "", false
	}
	c := e.Callee
	if c.Kind == facts.GoSelector && (c.Name == "ListenAndServe" || c.Name == "ListenAndServeTLS") && c.Object != nil && c.Object.Kind == facts.GoIdentifier && c.Object.Name == name {
		if len(e.Args) > 1 && e.Args[0].Kind == facts.GoString {
			if i := strings.LastIndex(e.Args[0].Value, ":"); i >= 0 && isPort(e.Args[0].Value[i+1:]) {
				return e.Args[0].Value[i+1:], c.Name, true
			}
		}
		return "", "", false
	}
	for _, a := range e.Args {
		if p, f, ok := goPort(a, name); ok {
			return p, f, true
		}
	}
	return "", "", false
}
