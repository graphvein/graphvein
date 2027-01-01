package index_test

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/golden"
)

// storedAttributes are a record's attributes as the store gives them.
func storedAttributes(t *testing.T, n contract.Node) map[string]any {
	t.Helper()
	data, err := json.Marshal(n.Attributes)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestPossibleRoutes indexes the possible-routes fixture (row PR-1): what an
// address without a link says of the routes that fit it, and that no other
// address says anything.
func TestPossibleRoutes(t *testing.T) {
	const fixture = "../../testdata/fixtures/possible-routes"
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
	got := map[string]string{}
	for _, n := range snapshot.Nodes {
		if n.Kind != "client_call" {
			continue
		}
		attrs := storedAttributes(t, n)
		if attrs["status"] != "unmatched" {
			t.Errorf("%s is stored as %v", n.Identity, attrs["status"])
		}
		text := clients.GroupStatus(attrs)
		for _, p := range attrs["paths"].([]any) {
			if why := clients.PossibleOf(p.(map[string]any)).Text(); why != "" {
				text += ": " + why
			}
		}
		_, name, _ := strings.Cut(n.Identity, "#")
		name, _, _ = strings.Cut(name, "%20")
		// "Client.daily.GET" is daily, as is "daily.GET".
		name = strings.TrimPrefix(name, "Client.")
		name, _, _ = strings.Cut(name, ".")
		got[name] = text
	}
	for _, e := range snapshot.Edges {
		if e.Kind == "calls_route" {
			t.Errorf("a link: %s -> %s", e.Source, e.Target)
		}
	}
	want := map[string]string{
		"daily":    "possible_route: Graphvein can't read the start of this address. The rest fits GET /reports/daily",
		"session":  "possible_route: Graphvein can't read the start of this address. The rest fits 2 routes",
		"teams":    "possible_route: Graphvein can't read the start of this address. The rest fits GET …/teams, whose start isn't known either",
		"projects": "possible_route: GET …/projects fits, but the start of its path isn't known",
		"local":    "possible_route: GET …/projects fits, but the start of its path isn't known",
		"removed":  "unmatched",
		"posted":   "unmatched",
		"nothing":  "unmatched",
		"outside":  "unmatched",
	}
	if !maps.Equal(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

// TestNextBaseSetting indexes the nextjs-base-setting fixture (row NX-L4,
// assumption NX-V5).
func TestNextBaseSetting(t *testing.T) {
	const fixture = "../../testdata/fixtures/nextjs-base-setting"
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
	confidence := map[string]float64{}
	for _, e := range snapshot.Edges {
		if e.Kind == "calls_route" {
			confidence[e.Source] = e.Confidence
		}
	}
	type link struct {
		confidence float64
		text       string
	}
	got := map[string]link{}
	for _, n := range snapshot.Nodes {
		if c, linked := confidence[n.Identity]; linked {
			var text []string
			for _, a := range clients.LinkAssumptions(storedAttributes(t, n), "") {
				text = append(text, a.ID+" "+a.Text)
			}
			project, _, _ := strings.Cut(n.File, "/")
			_, name, _ := strings.Cut(n.Identity, "#")
			name, _, _ = strings.Cut(name, ".")
			got[project+" "+name] = link{c, strings.Join(text, "; ")}
		}
	}
	prefix := "UP-V1 " + clients.UnknownPrefixAssumptions[clients.AssumeUnknownPrefix] + "; UP-V2 "
	empty := link{0.3, "NX-V5 `NEXT_PUBLIC_BASE_PATH` is empty, so `/api/health` is the whole address"}
	want := map[string]link{
		"setting-alone whole":     empty,
		"empty-default whole":     empty,
		"undefined-default whole": empty,
		"checked-setting whole":   empty,
		"written-by-test whole":   empty,
		"checked-setting same":    {0.6, prefix + "`NEXT_PUBLIC_BASE_PATH` stands in front of the address of this call and of the route"},
		"checked-setting other":   {0.6, prefix + clients.UnknownPrefixAssumptions[clients.AssumeSamePrefix]},
		"path-in-file below":      {0.3, "NX-V5 `NEXT_PUBLIC_BASE_PATH` is `/shop`, as in `path-in-file/.env.production`, so `/shop/api/health` is the whole address"},
		"path-default below":      {0.3, "NX-V5 `NEXT_PUBLIC_BASE_PATH` is not set, so the code uses `/shop` and `/shop/api/health` is the whole address"},
	}
	if !maps.Equal(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}
