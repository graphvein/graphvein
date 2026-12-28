package store_test

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/projectlink"
	"github.com/graphvein/graphvein/internal/store"
)

const outboundReposFixture = "../../testdata/fixtures/outbound-repos"

// TestOutboundRepos indexes the outbound-repos fixture (microservices in
// separate repositories) member by member into every backend and runs the
// project pass for each scenario manifest: a server-side call its own
// repository left unplaced is linked across members (row PL-L8) when the
// project's deployment files (a project-level Compose file, or a member's
// Compose file building a sibling's checkout) place it on another member,
// only to that member's routes, under the placement's assumptions; a
// placement on the caller's own member, on a folder of no member, or
// without a match never links.
func TestOutboundRepos(t *testing.T) {
	backends(t, func(t *testing.T, s store.Store, _ *sql.DB) {
		ctx := context.Background()
		root := restoreFixture(t, outboundReposFixture)
		calls := map[string]map[string]string{}
		for _, m := range []string{"orders", "users", "billing", "ledger"} {
			var stream bytes.Buffer
			opt := index.Options{Repository: m, GeneratedAt: "2026-12-14T00:00:00Z", Parser: parse.Options{Workers: 1, CacheDir: parsetest.CacheDir(t)}}
			if _, err := index.Emit(ctx, filepath.Join(root, m), s, &stream, opt); err != nil {
				t.Fatal(err)
			}
			if _, err := ingest.StreamWithWrites(ctx, bytes.NewReader(stream.Bytes()), s); err != nil {
				t.Fatal(err)
			}
			snapshot, err := s.Dump(ctx, m)
			if err != nil {
				t.Fatal(err)
			}
			calls[m] = map[string]string{}
			for _, n := range snapshot.Nodes {
				if n.Kind == "client_call" {
					calls[m][n.QualifiedName] = n.Identity
					if n.Attributes["status"] != "unplaced" {
						t.Errorf("%s %s: own status %v, want unplaced (its repository alone cannot place it)", m, n.QualifiedName, n.Attributes["status"])
					}
				}
			}
		}
		type want struct {
			member, call, row, target string
		}
		scenarios := map[string][]want{
			"project-compose": {
				{"orders", `profile.GET f"{USERS}/users/{uid}"`, projectlink.RowAcrossMembers, "route:main.py#GET%20%2Fusers%2F%7Buser_id%7D"},
				{"orders", `me.GET "http://users:8000/users/me"`, projectlink.RowAcrossMembers, "route:main.py#GET%20%2Fusers%2Fme"},
				{"orders", `missing.GET "http://users:8000/nothing/here"`, projectlink.RowNoCandidate, ""},
				{"orders", `legacy.GET "http://legacy:9000/old"`, projectlink.RowServerUnplaced, ""},
				{"orders", `own.GET os.environ["ORDERS_SELF_URL"] + "/health"`, projectlink.RowServerUnplaced, ""},
			},
			"sibling-compose": {
				{"billing", `Entries.GET os.Getenv("LEDGER_URL")+"/entries"`, projectlink.RowAcrossMembers, "route:main.go#GET%20%2Fentries"},
			},
			"one-member": {
				{"orders", `me.GET "http://users:8000/users/me"`, projectlink.RowServerUnplaced, ""},
			},
		}
		for _, name := range []string{"project-compose", "sibling-compose", "one-member"} {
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
			byCall := map[string]projectlink.Outcome{}
			for _, o := range result.Outcomes {
				byCall[o.Source.Repository+" "+o.Source.Identity] = o
			}
			links := 0
			for _, w := range scenarios[name] {
				id, ok := calls[w.member][w.call]
				if !ok {
					t.Errorf("%s: no call %s in %s (%v)", name, w.call, w.member, keys(calls[w.member]))
					continue
				}
				o := byCall[w.member+" "+id]
				if o.Row != w.row {
					t.Errorf("%s %s: row %s (%s), want %s", name, w.call, o.Row, o.Reason, w.row)
				}
				if w.target == "" {
					continue
				}
				links++
				found := false
				for _, l := range stored.Links {
					if l.Source.Identity != id {
						continue
					}
					found = true
					if l.Target.Identity != w.target || l.Target.Repository == w.member || l.Confidence != 0.3 || l.Provenance != "inferred" ||
						!strings.HasPrefix(l.Assumption, projectlink.DeploymentNote) || len(l.Assumes) == 0 {
						t.Errorf("%s %s: link %+v", name, w.call, l)
					}
				}
				if !found {
					t.Errorf("%s %s: no stored link", name, w.call)
				}
			}
			if len(stored.Links) != links {
				t.Errorf("%s: %d links, want %d: %+v", name, len(stored.Links), links, stored.Links)
			}
			// Run IDs differ per run: the golden keeps the rest.
			kept := append([]store.ProjectLink{}, stored.Links...)
			for i := range kept {
				kept[i].Source.Run, kept[i].Target.Run = "", ""
			}
			golden.Check(t, filepath.Join(outboundReposFixture+"."+name+".golden.json"), map[string]any{"outcomes": result.Outcomes, "links": kept})
		}
	})
}
