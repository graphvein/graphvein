package clients

import (
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/testscope"
)

// AssumeOpenServer is the id of what a link to a route path without a literal
// segment rests on: that the call is meant for the server that holds it (row
// LF-4).
const AssumeOpenServer = "LF-V1"

// openServerAdjudicated counts the judged servers behind such links.
const openServerAdjudicated = 0

// serverAssumption is, on a linked path entry, the text of AssumeOpenServer.
const serverAssumption = "server_assumption"

// openServerBand is the confidence of a link under AssumeOpenServer.
func openServerBand() float64 {
	c, _, ok := entry.InferredFamily{Family: "LF-4", Set: AssumeOpenServer, Adjudicated: openServerAdjudicated}.Band()
	if !ok {
		return 0
	}
	return c
}

// OpenServerText is the shown text of AssumeOpenServer for a call's stored
// attributes: one text for each server, joined.
func OpenServerText(attrs map[string]any) string {
	var out []string
	for _, p := range objectList(attrs["paths"]) {
		if text, _ := p[serverAssumption].(string); text != "" && !slices.Contains(out, text) {
			out = append(out, text)
		}
	}
	return strings.Join(out, "; ")
}

// takesAny reports that only a path of r without a literal segment takes the
// call.
func (r route) takesAny(call []string) bool {
	free := false
	for _, p := range r.paths {
		t := segments(p.Template)
		_, ok := pathScore(call, t)
		if !ok && p.Optional && len(t) > 0 {
			_, ok = pathScore(call, t[:len(t)-1])
		}
		if !ok {
			continue
		}
		if !literalFree(p.Template) {
			return false
		}
		free = true
	}
	return free
}

// placeOpen decides a link to a route path without a literal segment (row
// LF-4), which needs a server that the call is known to talk to. It rests on
// that server; where code that is not read may answer, there is no link, and the
// address names the route and that code. before are the address's attributes
// before it was matched.
func (m matcher) placeOpen(edges []contract.Edge, method string, call []string, before, attrs map[string]any) []contract.Edge {
	if len(edges) != 1 {
		return edges
	}
	at := slices.IndexFunc(m, func(r route) bool { return r.identity == edges[0].Target })
	if at < 0 || m[at].server == nil || !m[at].takesAny(call) {
		return edges
	}
	r := m[at]
	linkTag("LF-4")
	if missing := r.server.programs.mayAnswer(r.server.file, method, call); len(missing) > 0 {
		clear(attrs)
		maps.Copy(attrs, before)
		name := method
		if r.method != "ANY" {
			name = r.method
		}
		for _, p := range r.paths {
			if literalFree(p.Template) {
				name += " " + p.Template
				break
			}
		}
		attrs["status"] = "unmatched"
		attrs[possibleList] = []map[string]any{{"id": r.identity, "name": name}}
		attrs[possibleCount], attrs[possibleUnread] = 1, UnreadServer
		attrs[possibleMissing], attrs[possibleMissingCount] = missing[:min(len(missing), maxPossibleRoutes)], len(missing)
		return nil
	}
	list, _ := attrs["assumes"].([]string)
	attrs["assumes"] = append(slices.Clone(list), AssumeOpenServer)
	attrs[serverAssumption] = r.server.text
	edges[0].Confidence = min(edges[0].Confidence, openServerBand())
	return edges
}

// withOwnServers marks the routes of servers that a test file makes for itself
// (row LF-7): only the calls of that file, or of its package in its language,
// reach them.
func (m matcher) withOwnServers(p *programs) matcher {
	for i := range m {
		made, ok := p.stubs[m[i].identity]
		if !ok {
			continue
		}
		m[i].own = func(file string) bool {
			if file == made || path.Dir(file) == path.Dir(made) {
				return true
			}
			kind := programKinds[path.Ext(made)]
			return kind != "" && kind == programKinds[path.Ext(file)] && p.packageDir(file) == p.packageDir(made)
		}
	}
	return m
}

// withStoredServers is withOwnServers for stored nodes, which do not say where a
// package ends: the calls of the same directory, and those in the language of the
// test file.
func (m matcher) withStoredServers(nodes []contract.Node) matcher {
	stubs := map[string]string{}
	for _, n := range nodes {
		if n.Kind == "route" && n.Attributes["scope"] == "test" && testscope.TestFile(n.File) {
			stubs[n.Identity] = n.File
		}
	}
	for i := range m {
		if made, ok := stubs[m[i].identity]; ok {
			m[i].own = func(file string) bool {
				kind := programKinds[path.Ext(made)]
				return path.Dir(file) == path.Dir(made) || kind != "" && kind == programKinds[path.Ext(file)]
			}
		}
	}
	return m
}

// ownServers is m for a test's call in file, without the servers other tests
// make for themselves.
func (m matcher) ownServers(file string, attrs map[string]any) matcher {
	if attrs["scope"] != "test" || file == "" || !slices.ContainsFunc(m, func(r route) bool { return r.own != nil && !r.own(file) }) {
		return m
	}
	linkTag("LF-7")
	return slices.DeleteFunc(slices.Clone(m), func(r route) bool { return r.own != nil && !r.own(file) })
}
