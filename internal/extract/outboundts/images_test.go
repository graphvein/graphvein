package outboundts_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/golden"
)

// restoreInert copies a fixture and gives every inert name its real one
// (a leading and a trailing `_` are dropped).
func restoreInert(t *testing.T, name string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../../testdata/fixtures/"+name)); err != nil {
		t.Fatal(err)
	}
	var renames [][2]string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasPrefix(d.Name(), "_") {
			renames = append(renames, [2]string{p, filepath.Join(filepath.Dir(p), strings.TrimSuffix(strings.TrimPrefix(d.Name(), "_"), "_"))})
		}
		return nil
	})
	for _, r := range renames {
		if err := os.Rename(r[0], r[1]); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestImageJoinFixture indexes testdata/fixtures/outbound-images: the
// Compose services only run images (no build folder), and the Kubernetes
// workloads run images that a skaffold.yaml and a build script build
// (rows KS-19 to KS-21). The calls are placed through the Kubernetes
// rows (SI-5) and each links only to its endpoint's route, though every
// service serves POST /events.
func TestImageJoinFixture(t *testing.T) {
	root := restoreInert(t, "outbound-images")
	nodes, edges, _ := indexed(t, root)
	golden.Check(t, "../../../testdata/fixtures/outbound-images.golden.json", projection(nodes, edges))
	cases := []struct {
		file, needle, target string
	}{
		{"orders/server.js", "HUB_URL", route("hub/server.js", "POST /events")},
		{"reviews/server.js", "HUB_URL", route("hub/server.js", "POST /events")},
		{"search/server.js", "HUB_URL}/events`, {", route("hub/server.js", "POST /events")},
		{"search/server.js", "axios.get", route("hub/server.js", "GET /events")},
		{"hub/server.js", "ORDERS_URL", route("orders/server.js", "POST /events")},
		{"hub/server.js", "SEARCH_URL", route("search/server.js", "POST /events")},
	}
	for _, c := range cases {
		found := callsAt(nodes, c.file, lineOf(t, root, c.file, c.needle))
		if len(found) != 1 {
			t.Fatalf("%s %s: %d calls", c.file, c.needle, len(found))
		}
		si, _ := found[0].Attributes["service_identity"].(map[string]any)
		if got := targets(edges, found[0].Identity); strings.Join(got, ",") != c.target || si["row"] != outbound.RowKubernetes {
			t.Errorf("%s %s: %v %v, want %s by %s", c.file, c.needle, got, si["row"], c.target, outbound.RowKubernetes)
		}
	}
}

// TestImageJoinRootFixture indexes testdata/fixtures/outbound-images-root
// (the review's reproduction of a build from the repository root): a
// build whose context is the root and whose Dockerfile is not in the
// context's top folder joins no folder (rows KS-20, KS-22), so the orders
// workload's calls stay unplaced and no call links to the admin route; a
// Makefile `.ONESHELL` recipe's `cd` joins search to its own folder.
func TestImageJoinRootFixture(t *testing.T) {
	root := restoreInert(t, "outbound-images-root")
	nodes, edges, _ := indexed(t, root)
	golden.Check(t, "../../../testdata/fixtures/outbound-images-root.golden.json", projection(nodes, edges))
	cases := []struct {
		file, needle, target, reason string
	}{
		{"search/server.js", "HUB_URL}/events`, {", route("hub/server.js", "POST /events"), ""},
		{"hub/server.js", "SEARCH_URL", route("search/server.js", "POST /events"), ""},
		{"hub/server.js", "ORDERS_URL", "", outbound.ReasonServiceFolderUnknown},
		{"hub/server.js", "REVIEWS_URL", route("reviews/server.js", "POST /events"), ""},
		{"orders/server.js", "HUB_URL", "", ""},
		{"admin/server.js", "orders-svc", "", outbound.ReasonServiceFolderUnknown},
		{"admin/server.js", "reviews-svc", "", ""},
		{"admin/server.js", "search-svc", "", ""},
	}
	for _, c := range cases {
		found := callsAt(nodes, c.file, lineOf(t, root, c.file, c.needle))
		if len(found) != 1 {
			t.Fatalf("%s %s: %d calls", c.file, c.needle, len(found))
		}
		got := strings.Join(targets(edges, found[0].Identity), ",")
		reason, _ := found[0].Attributes["unplaced_reason"].(string)
		if got != c.target || c.reason != "" && reason != c.reason {
			t.Errorf("%s %s: targets %q reason %q, want %q %q", c.file, c.needle, got, reason, c.target, c.reason)
		}
		for _, e := range edges {
			if e.Source == found[0].Identity && strings.Contains(e.Target, "admin/server.js") {
				t.Errorf("%s %s links to the admin route", c.file, c.needle)
			}
		}
	}
}
