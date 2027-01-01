package index_test

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
)

// TestNextConfigForms indexes the nextjs-config fixture (row NX-P2,
// assumption NX-V4): which configurations are read, and that none that is not
// read gives a full path.
func TestNextConfigForms(t *testing.T) {
	const fixture = "../../testdata/fixtures/nextjs-config"
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	golden.Check(t, fixture+".golden.json", nextSnapshot(t, snapshot))

	type route struct{ path, prefix, assumption, reason string }
	got := map[string]route{}
	for _, n := range snapshot.Nodes {
		if n.Kind != "route" {
			continue
		}
		var attrs struct {
			Project string
			Reason  string `json:"prefix_unknown_reason"`
			Paths   []struct {
				Template    string
				Resolution  string
				Assumptions []string
			}
		}
		data, _ := json.Marshal(n.Attributes)
		if err := json.Unmarshal(data, &attrs); err != nil {
			t.Fatal(err)
		}
		r := route{reason: attrs.Reason}
		for _, p := range attrs.Paths {
			r.path, r.prefix = p.Template, p.Resolution
			if len(p.Assumptions) > 0 {
				r.assumption = p.Assumptions[0]
			}
		}
		got[attrs.Project] = r
	}
	links := map[string]float64{}
	for _, e := range snapshot.Edges {
		if e.Kind == "calls_route" {
			links[e.Evidence[0].File] = e.Confidence
		}
	}
	if len(links) != 2 || links["function-config/call.ts"] != 0.3 || links["sentry-options/call.ts"] != 0.9 {
		t.Errorf("links %v", links)
	}
	// named is a configuration whose file names basePath in a place that is not
	// read; unread one that it does not lead to at all.
	const why = "Graphvein could not read the configuration in "
	named := func(file string) route {
		return route{"/api/health", "unresolved", "", why + file + ", which can set a basePath"}
	}
	unread := func(file string) route {
		return route{"/api/health", "unresolved", "NX-V4", why + file + ", which can set a basePath"}
	}
	shop := route{"/shop/api/health", "literal", "", ""}
	want := map[string]route{
		"sentry-name-options": {"/api/health", "unresolved", "", ""},
		"sentry-options":      shop,
		"sentry-require":      shop,
		"name-call":           shop,
		"plugin-options":      shop,
		"options-first":       unread("options-first/next.config.mjs"),
		"two-configs":         unread("two-configs/next.config.mjs"),
		"unknown-options":     unread("unknown-options/next.config.mjs"),
		"own-sentry":          unread("own-sentry/next.config.mjs"),
		"function-config":     unread("function-config/next.config.mjs"),
		"changed":             unread("changed/next.config.mjs"),
		"own-plugin":          named("own-plugin/next.config.js"),
		"own-plugin-writes":   named("own-plugin-writes/next.config.js"),
		"options-written":     named("options-written/next.config.js"),
		"other-name":          named("other-name/next.config.js"),
		"merged":              named("merged/next.config.js"),
		"export-written":      named("export-written/next.config.js"),
		"computed-key":        unread("computed-key/next.config.js"),
		"getter":              {"/api/health", "unresolved", "", ""},
		"from-environment":    {"/api/health", "unresolved", "", ""},
		"other-text":          {"/api/health", "literal", "", ""},
	}
	var names []string
	for name := range want {
		names = append(names, name)
	}
	for name := range got {
		if _, ok := want[name]; !ok {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		if got[name] != want[name] {
			t.Errorf("%s: %+v, want %+v", name, got[name], want[name])
		}
	}
}
