package store_test

import (
	"bytes"
	"context"
	"database/sql"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/projectlink"
	"github.com/graphvein/graphvein/internal/store"
)

const outboundProjectFixture = "../../testdata/fixtures/outbound-project"

// outboundProjectPlanted is the fixture's planted secret: it must reach
// no index stream, stored node or project outcome.
const outboundProjectPlanted = "planted-token-7781"

// restoreFixture copies a fixture to a temporary directory and restores
// its inert names (a leading `_` and a trailing `_` are dropped).
func restoreFixture(t *testing.T, fixture string) string {
	t.Helper()
	root := t.TempDir()
	err := filepath.WalkDir(fixture, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(fixture, p)
		if rel == "README.md" {
			return nil
		}
		dir, base := filepath.Split(rel)
		if strings.HasPrefix(base, "_") {
			base = strings.TrimSuffix(base[1:], "_")
		}
		target := filepath.Join(root, dir, base)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// outboundCall is what the golden records of one server-side call.
type outboundCall struct {
	Identity string         `json:"identity"`
	Status   string         `json:"status"`
	Attrs    map[string]any `json:"attributes"`
	Links    []string       `json:"links,omitempty"`
}

// TestOutboundProject indexes the outbound-project fixture (a monorepo of
// two Go services, a gateway and Kubernetes manifests, and a second
// member) into every backend: each Go call gets the row its README names
// (PL-L8 inside the repository for placed calls, never by path alone), the
// project pass gives PL-R14 to PL-R16 and the declared SI-4 link, and the
// planted secret reaches no record.
func TestOutboundProject(t *testing.T) {
	backends(t, func(t *testing.T, s store.Store, _ *sql.DB) {
		ctx := context.Background()
		root := restoreFixture(t, outboundProjectFixture)
		calls := map[string]outboundCall{}
		edges := map[string][]contract.Edge{}
		for _, m := range []string{"shop", "billing"} {
			var stream bytes.Buffer
			opt := index.Options{Repository: m, GeneratedAt: "2026-12-13T00:00:00Z", Parser: parse.Options{Workers: 1, CacheDir: parsetest.CacheDir(t)}}
			if _, err := index.Emit(ctx, filepath.Join(root, m), s, &stream, opt); err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(stream.Bytes(), []byte(outboundProjectPlanted)) {
				t.Errorf("%s: the index stream holds the planted value", m)
			}
			if _, err := ingest.StreamWithWrites(ctx, bytes.NewReader(stream.Bytes()), s); err != nil {
				t.Fatal(err)
			}
			if m != "shop" {
				continue
			}
			snapshot, err := s.Dump(ctx, m)
			if err != nil {
				t.Fatal(err)
			}
			for _, n := range snapshot.Nodes {
				if n.Kind == "client_call" {
					calls[n.QualifiedName] = outboundCall{Identity: n.Identity, Status: n.Attributes["status"].(string), Attrs: n.Attributes}
				}
			}
			for _, e := range snapshot.Edges {
				if e.Kind == "calls_route" || e.Kind == "calls_external" {
					edges[e.Source] = append(edges[e.Source], e)
				}
			}
		}
		want := map[string]struct{ status, row, target string }{
			"Items.GET os.Getenv(\"INVENTORY_URL\")+\"/items/\"+id":            {"linked", "SI-2", "route:inventory/main.go#GET%20%2Fitems%2F%7Bid%7D"},
			"Health.GET \"http://inventory:8080/health\"":                      {"linked", "SI-1", "route:inventory/main.go#GET%20%2Fhealth"},
			"Prices.GET u+\"/prices\"":                                         {"linked", "SI-3", "route:inventory/main.go#GET%20%2Fprices"},
			"Things.GET os.Getenv(\"INVENTORY_URL\")+\"/things/\"+id":          {"ambiguous", "SI-2", ""},
			"Stock.GET os.Getenv(\"STOCK_URL\")+\"/items/1\"":                  {"linked", "SI-5", "route:inventory/main.go#GET%20%2Fitems%2F%7Bid%7D"},
			"StockDirect.GET \"http://stock.shop.svc/items/2\"":                {"linked", "SI-16", "route:inventory/main.go#GET%20%2Fitems%2F%7Bid%7D"},
			"Charge.POST os.Getenv(\"PAYMENTS_URL\")+\"/charges\"":             {"external", "SI-E2", "external_system:.#api.stripe.com"},
			"Releases.GET \"https://api.github.com/repos/acme/shop/releases\"": {"external", "SI-E1", "external_system:.#api.github.com"},
			"ThroughGateway.GET os.Getenv(\"GATEWAY_URL\")+\"/api/items\"":     {"unplaced", "SI-G4", ""},
			"Invoices.GET os.Getenv(\"BILLING_URL\")+\"/invoices\"":            {"unplaced", "SI-6", ""},
			"Ledger.GET os.Getenv(\"LEDGER_URL\")+\"/ledger\"":                 {"unplaced", "SI-6", ""},
			"Example.GET \"https://api.example.com/v1/items\"":                 {"unplaced", "SI-6", ""},
			"Token.GET os.Getenv(\"ORDERS_API_TOKEN\")+\"/x\"":                 {"unplaced", "SI-6", ""},
		}
		for name, w := range want {
			c, ok := calls[name]
			if !ok {
				t.Errorf("no call %s (calls: %v)", name, keys(calls))
				continue
			}
			id, _ := c.Attrs["service_identity"].(map[string]any)
			if c.Status != w.status || id["row"] != w.row {
				t.Errorf("%s: status %s row %v, want %s %s (%v)", name, c.Status, id["row"], w.status, w.row, id)
			}
			var targets []string
			for _, e := range edges[c.Identity] {
				targets = append(targets, e.Target)
				if e.Provenance != "inferred" && w.row != "SI-E1" {
					t.Errorf("%s: %s edge is %s", name, e.Kind, e.Provenance)
				}
				// SI-5's sets SI-V5, SI-V15 and SI-V17 are adjudicated
				// (limited band, 0.6); every other set is unchecked (0.3).
				band := 0.3
				if w.row == "SI-5" {
					band = 0.6
				}
				if e.Kind == "calls_route" && e.Confidence != band {
					t.Errorf("%s: confidence %v, want the band's %v", name, e.Confidence, band)
				}
			}
			if w.target == "" && len(targets) > 0 || w.target != "" && (len(targets) != 1 || targets[0] != w.target) {
				t.Errorf("%s: edges %v, want %q", name, targets, w.target)
			}
		}
		// Never by path alone: orders' own /health is no target of a call.
		for _, list := range edges {
			for _, e := range list {
				if strings.Contains(e.Target, "orders/main.go") {
					t.Errorf("a call links to the caller's own route %s", e.Target)
				}
			}
		}
		if r := calls["Example.GET \"https://api.example.com/v1/items\""].Attrs["unplaced_reason"]; r != "placeholder_host" {
			t.Errorf("placeholder host: reason %v", r)
		}
		golden.Check(t, filepath.Join(outboundProjectFixture+".calls.golden.json"), sortedCalls(calls, edges))

		for _, name := range []string{"undeclared", "declared"} {
			data, err := os.ReadFile(filepath.Join(root, "scenarios", name+".yaml"))
			if err != nil {
				t.Fatal(err)
			}
			project, err := config.ParseProject(root, data, nil)
			if err != nil {
				t.Fatal(err)
			}
			result, _, err := projectlink.Run(ctx, s, project, "sha256:"+name)
			if err != nil {
				t.Fatal(err)
			}
			stored, err := s.ProjectLinks(ctx, project.Name)
			if err != nil {
				t.Fatal(err)
			}
			if len(stored.Outcomes) != len(result.Outcomes) {
				t.Fatalf("%s: %d stored outcomes, %d computed", name, len(stored.Outcomes), len(result.Outcomes))
			}
			rows := map[string]projectlink.Outcome{}
			for _, o := range result.Outcomes {
				if o.Source.Repository == "shop" && o.Kind == projectlink.KindCallsRoute {
					rows[o.Source.Identity] = o
				}
				if strings.Contains(o.Reason, outboundProjectPlanted) {
					t.Errorf("%s: an outcome reason holds the planted value", name)
				}
			}
			check := func(call, row string) projectlink.Outcome {
				t.Helper()
				o := rows[calls[call].Identity]
				if o.Row != row {
					t.Errorf("%s %s: row %s (%s), want %s", name, call, o.Row, o.Reason, row)
				}
				return o
			}
			check("Items.GET os.Getenv(\"INVENTORY_URL\")+\"/items/\"+id", projectlink.RowInRepository)
			check("Releases.GET \"https://api.github.com/repos/acme/shop/releases\"", projectlink.RowServerExternal)
			check("ThroughGateway.GET os.Getenv(\"GATEWAY_URL\")+\"/api/items\"", projectlink.RowServerGateway)
			o := check("Invoices.GET os.Getenv(\"BILLING_URL\")+\"/invoices\"", projectlink.RowServerUnplaced)
			if len(o.Candidates) != 1 || o.Candidates[0].Repository != "billing" || !strings.Contains(o.Reason, "suggested target") {
				t.Errorf("%s: suggested target %+v %q", name, o.Candidates, o.Reason)
			}
			ledger := "Ledger.GET os.Getenv(\"LEDGER_URL\")+\"/ledger\""
			if name == "declared" {
				check(ledger, projectlink.RowCallSelector)
				if len(stored.Links) != 1 || stored.Links[0].Target.Repository != "billing" {
					t.Errorf("declared: links %+v", stored.Links)
				}
			} else {
				check(ledger, projectlink.RowServerUnplaced)
				if len(stored.Links) != 0 {
					t.Errorf("undeclared: links %+v (a server-side call never links by path alone)", stored.Links)
				}
			}
			golden.Check(t, filepath.Join(outboundProjectFixture+"."+name+".golden.json"), result.Outcomes)
		}
	})
}

func keys[V any](m map[string]V) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// sortedCalls is the calls golden: every call with its attributes and
// link targets, by qualified name.
func sortedCalls(calls map[string]outboundCall, edges map[string][]contract.Edge) []outboundCall {
	var out []outboundCall
	for _, name := range keys(calls) {
		c := calls[name]
		for _, e := range edges[c.Identity] {
			c.Links = append(c.Links, e.Kind+" "+e.Target)
		}
		out = append(out, c)
	}
	return out
}
