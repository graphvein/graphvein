package server

import (
	"path"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/rpc"
	"github.com/graphvein/graphvein/internal/frameworkname"
)

// This file states the short view of a component's inside that its card
// shows as it grows (ADR 0156): enough to go from the architecture towards the
// code without another request. The whole inside is
// GET /api/v0/architecture/component.

// insideLimit bounds the groups an answer lists per component.
const insideLimit = 24

// archInside lists the largest groups of one kind; Total counts all groups.
type archInside struct {
	// Kind is procedures (by the part of their name before the first dot),
	// routes (one per method and path) or folders (files).
	Kind  string           `json:"kind"`
	Total int              `json:"total"`
	Items []archInsideItem `json:"items"`
}

type archInsideItem struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// technologyOf names a component's frameworks.
func (c *archComponent) technologyOf() []string {
	var out []string
	for _, f := range c.Frameworks {
		name := frameworkname.Of(f)
		if name == "Spring" {
			for _, n := range c.packages {
				if build, _ := n.Attributes["java_build"].(map[string]any); build != nil && build["spring_boot_major"] != nil {
					name = "Spring Boot"
				}
			}
		}
		out = append(out, name)
	}
	return distinct(append(out, c.ProcedureFrameworks...))
}

// inside fills Technology and Inside of every component.
func (m *archModel) inside() {
	procedures, routes, folders := map[string]map[string]int{}, map[string]map[string]int{}, map[string]map[string]int{}
	count := func(in map[string]map[string]int, dir, name string) {
		if in[dir] == nil {
			in[dir] = map[string]int{}
		}
		in[dir][name]++
	}
	for _, n := range m.nodesByKind[rpc.KindProcedure] {
		if n.Attributes["scope"] == "test" {
			continue
		}
		name, _ := n.Attributes["path"].(string)
		if list := stringList(n.Attributes["paths"]); len(list) > 0 {
			name = list[0]
		}
		group, _, _ := strings.Cut(name, ".")
		count(procedures, m.componentOfNode(n), group)
	}
	for _, n := range m.nodesByKind["route"] {
		if n.Attributes["scope"] == "test" {
			continue
		}
		p := routePath(n, scopeProduction)
		if p == nil {
			p = prefixPath(n, scopeProduction)
		}
		if p == nil {
			p = stringAttr(n, "pattern")
		}
		if p == nil {
			continue
		}
		method, _ := n.Attributes["method"].(string)
		count(routes, m.componentOfNode(n), strings.TrimSpace(method+" "+*p))
	}
	for _, f := range m.files {
		dir := m.fileOf[f]
		rel := f
		if dir != "." {
			rel = strings.TrimPrefix(f, dir+"/")
		}
		parts := strings.Split(path.Dir(rel), "/")
		if parts[0] == "." {
			continue
		}
		name := parts[0]
		if name == "src" && len(parts) > 1 {
			name += "/" + parts[1]
		}
		count(folders, dir, name)
	}
	for _, dir := range m.order {
		c := m.components[dir]
		c.Technology = c.technologyOf()
		for _, k := range []struct {
			kind string
			in   map[string]map[string]int
		}{{"procedures", procedures}, {"routes", routes}, {"folders", folders}} {
			if len(k.in[dir]) == 0 {
				continue
			}
			in := &archInside{Kind: k.kind, Total: len(k.in[dir]), Items: []archInsideItem{}}
			for name, n := range k.in[dir] {
				in.Items = append(in.Items, archInsideItem{name, n})
			}
			sort.Slice(in.Items, func(i, j int) bool {
				if in.Items[i].Count != in.Items[j].Count {
					return in.Items[i].Count > in.Items[j].Count
				}
				return in.Items[i].Name < in.Items[j].Name
			})
			if len(in.Items) > insideLimit {
				in.Items = in.Items[:insideLimit]
			}
			c.Inside = in
			break
		}
	}
}
