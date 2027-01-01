package routes

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Server is the router at the root of a path: one program may run several, and
// only the one that holds a route answers for it (row LF-4 of
// docs/extract/clients.md).
type Server struct {
	// Key tells the servers of a repository apart.
	Key string
	// File and Line are where the router is made.
	File string
	Line int
	// Private: it listens on a port of the developer's own machine, in the
	// function that makes it, such as the page a command serves during a login.
	Private bool
}

// ServedPath is a path of a route with the servers it is composed from. None
// is given for a framework whose reader does not tell them.
type ServedPath struct {
	Template string
	Test     bool
	Servers  []Server
}

// ServedPaths reads them from a route that a linker has just made; a route read
// from the store has none.
func ServedPaths(n contract.Node) []ServedPath {
	var out []ServedPath
	add := func(p pathEntry) {
		out = append(out, ServedPath{Template: p.Template, Test: p.Scope == testscope.Test || n.Attributes["scope"] == "test", Servers: p.servers})
	}
	switch list := n.Attributes["paths"].(type) {
	case []pathEntry:
		for _, p := range list {
			add(p)
		}
	case []fastapiPathEntry:
		for _, p := range list {
			add(p.pathEntry)
		}
	case []goPathEntry:
		for _, p := range list {
			add(p.pathEntry)
		}
	}
	return out
}

// uniteServers keeps the servers of both entries of one path.
func uniteServers(a, b []Server) []Server {
	out := slices.Clip(a)
	for _, s := range b {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// ownPort is a listener on the developer's own machine, or on a free port.
var ownPort = regexp.MustCompile("[\"`](?:(?:127\\.0\\.0\\.1|localhost|\\[::1\\]):|:0[\"`])")

// server is the root object of a chain.
func (l *goLinker) server(root string) []Server {
	o := l.objects[root]
	if o == nil {
		return nil
	}
	s := Server{Key: root, File: o.file, Line: o.span.StartLine}
	if rec := l.createdIn[root]; rec != nil {
		s.Private = ownPort.MatchString(l.text(rec))
	}
	return []Server{s}
}

// text is the source of a function.
func (l *goLinker) text(rec *goRecord) string {
	lines := strings.Split(string(l.sources[rec.file]), "\n")
	from, to := rec.fn.Span.StartLine, rec.fn.Span.EndLine
	if from < 1 || to > len(lines) || from > to {
		return ""
	}
	return strings.Join(lines[from-1:to], "\n")
}

// UnreadRoute is a registration or a mount of a server that is not read: it may
// take any address.
type UnreadRoute struct {
	File string
	Line int
	// Text is the pattern or the router as the code writes it.
	Text string
	// Pattern tells a registration from a mount.
	Pattern bool
}

func (u UnreadRoute) Place() string {
	if u.Line == 0 {
		return u.File
	}
	return fmt.Sprintf("%s:%d", u.File, u.Line)
}

// unreadAt is the end of a route reader's message: the expression's span.
var unreadAt = regexp.MustCompile(`(?s)^(.*) at (\d+):\d+-\d+:\d+$`)

// UnreadRoutes are those of the program's own code, in the order of their
// places: the patterns that are not constant and the mounts that are not
// followed.
func UnreadRoutes(rules testscope.Rules, diagnostics ...[]contract.Diagnostic) []UnreadRoute {
	var out []UnreadRoute
	for _, list := range diagnostics {
		for _, d := range list {
			if d.Code != "route_dynamic_pattern" && d.Code != WithheldCode || IsWithheldRegistration(d) || testscope.Classify(d.File, rules) == testscope.Test {
				continue
			}
			u := UnreadRoute{File: d.File, Text: d.Message, Pattern: d.Code == "route_dynamic_pattern"}
			if m := unreadAt.FindStringSubmatch(d.Message); m != nil {
				u.Text = m[1]
				fmt.Sscan(m[2], &u.Line)
			}
			// What follows the expression in brackets says why.
			if at := strings.Index(u.Text, " ("); at > 0 {
				u.Text = u.Text[:at]
			}
			out = append(out, u)
		}
	}
	slices.SortFunc(out, func(a, b UnreadRoute) int {
		return strings.Compare(fmt.Sprintf("%s:%09d", a.File, a.Line), fmt.Sprintf("%s:%09d", b.File, b.Line))
	})
	return slices.Compact(out)
}

// objectServer is a root object of the readers that keep a file by object.
func objectServer(key, file string) []Server { return []Server{{Key: key, File: file}} }

// unixSocket is the attribute of a route whose router is served on a local
// socket only (row LF-8): no address of an HTTP client leads to it.
const unixSocket = "served_on"

// UnixSocket reports such a route.
func UnixSocket(n contract.Node) bool { return n.Attributes[unixSocket] == "unix_socket" }

// The forms of a listener in a function: one on a local socket, any other, and
// the use of one.
var (
	unixListener  = regexp.MustCompile(`(\w+)\s*,\s*\w+\s*:?=\s*net\.Listen(?:Unix)?\(\s*"unix"`)
	otherListener = regexp.MustCompile(`\bListenAndServe|\bListenTCP\(|\.Listen\(\s*(?:"[^u]|[^"\s])`)
	serveCall     = regexp.MustCompile(`\.Serve(?:TLS)?\(\s*(\w+)`)
	goLineComment = regexp.MustCompile(`(?m)//.*$`)
)

// unixOnly reports a function whose servers listen on a local socket only: its
// one kind of listener is net.Listen("unix", ...), and every Serve takes it.
func (l *goLinker) unixOnly(rec *goRecord) bool {
	if out, ok := l.unixMemo[rec]; ok {
		return out
	}
	if l.unixMemo == nil {
		l.unixMemo = map[*goRecord]bool{}
	}
	body := goLineComment.ReplaceAllString(l.text(rec), "")
	names := map[string]bool{}
	for _, m := range unixListener.FindAllStringSubmatch(body, -1) {
		names[m[1]] = true
	}
	served := serveCall.FindAllStringSubmatch(body, -1)
	out := len(names) > 0 && len(served) > 0 && !otherListener.MatchString(body) && !slices.ContainsFunc(served, func(m []string) bool { return !names[m[1]] })
	l.unixMemo[rec] = out
	return out
}

// onUnixSocket reports a route whose every router is served on a local socket
// only: the routers above its own, through the mounts and parameters that lead
// there, a mount that gives no path included.
func (l *goLinker) onUnixSocket(objects []string) bool {
	seen, found := map[string]bool{}, false
	for queue := slices.Clone(objects); len(queue) > 0; queue = queue[1:] {
		id := queue[0]
		if seen[id] {
			continue
		}
		seen[id] = true
		for _, s := range l.served[id] {
			if l.testServe(s.file, nil) {
				continue
			}
			if !s.unix {
				return false
			}
			found = true
		}
		above := 0
		if l.graph != nil {
			for _, e := range l.graph.in[id] {
				queue, above = append(queue, e.parent), above+1
			}
		}
		if o := l.objects[id]; o != nil && o.parent != "" {
			queue, above = append(queue, o.parent), above+1
		}
		for _, b := range l.bindings {
			if b.param == id {
				queue, above = append(queue, b.object), above+1
			}
		}
		if above == 0 && !slices.ContainsFunc(l.served[id], func(s goServe) bool { return s.unix }) && l.fieldOnUnixSocket(id) {
			found = true
		} else if above == 0 && !slices.ContainsFunc(l.served[id], func(s goServe) bool { return s.unix }) {
			// A router nothing is known to serve may be reached over HTTP.
			return false
		}
	}
	return found
}

// fieldOnUnixSocket reports a router that is stored in a struct field whose
// every use as the handler of a server, in any file of the program, stands in a
// function that listens on a local socket only.
func (l *goLinker) fieldOnUnixSocket(id string) bool {
	field := ""
	for key, writes := range l.fieldWrites {
		for _, w := range writes {
			if w.value != nil && w.value.Kind == facts.GoIdentifier && slices.Contains(l.eval(w.at, w.value, "unix").objects, id) {
				name := key[strings.LastIndexAny(key, ".\x00/")+1:]
				if field != "" && field != name {
					return false
				}
				field = name
			}
		}
	}
	if field == "" {
		return false
	}
	if out, ok := l.unixFields[field]; ok {
		return out
	}
	if l.unixFields == nil {
		l.unixFields = map[string]bool{}
	}
	l.unixFields[field] = false
	use := regexp.MustCompile(`(?:Handler\s*[:=]|\b(?:Serve|ServeTLS|ListenAndServe|ListenAndServeTLS)\()[^\n]*\.` + regexp.QuoteMeta(field) + `\b`)
	found := false
	for file, source := range l.sources {
		if path.Ext(file) != ".go" || l.testServe(file, nil) {
			continue
		}
		for _, at := range use.FindAllIndex(source, -1) {
			line := 1 + strings.Count(string(source[:at[0]]), "\n")
			var in *goRecord
			for _, rec := range l.records[file] {
				if rec.parent == nil && rec.fn.Span.StartLine <= line && line <= rec.fn.Span.EndLine {
					in = rec
				}
			}
			if in == nil || !l.unixOnly(in) {
				return false
			}
			found = true
		}
	}
	l.unixFields[field] = found
	return found
}
