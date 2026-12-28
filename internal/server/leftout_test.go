package server

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/scan/scantest"
	"github.com/graphvein/graphvein/internal/store"
)

const leftOutFixture = "../../testdata/fixtures/left-out-folders"

// TestUnreadFoldersThatAddNothing checks rows CR-48 and CR-51 on the fixture
// left-out-unread: a folder whose languages have no reader is named without a
// line, and an included folder in which Git tracks nothing is said to add
// nothing, where the page lists the line.
func TestUnreadFoldersThatAddNothing(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		hs := newHelpServerAt(t, scantest.Checkout(t, "../../testdata/fixtures/left-out-unread"), w, s)
		page := unreadGet(t, testOptions(hs.root, s), "/api/v0/unread").LeftOutFolders
		golden.Check(t, "testdata/left-out-unread.golden.json", page)
		if c := causeByID(t, causesGet(t, testOptions(hs.root, s), unreadCausesPath).Causes, causeLeftOut); c.First.Groups[0].Note != "" {
			t.Errorf("the page offers a line that adds nothing: %q", c.First.Groups[0].Note)
		}
		answer := hs.questions("")
		for _, q := range answer.Questions.Items {
			if q.Key == "ui/dist/" {
				t.Errorf("a folder no line helps with is asked about: %+v", q)
			}
		}
		if len(answer.Causes) == 0 || answer.Causes[0].ID != causeUnusedAnswers || *answer.Stale.Items[0].Declared.Reason != "Git tracks no file in this folder" {
			t.Errorf("the line that adds nothing: %+v", answer.Causes)
		}
	})
}

// TestUnreadLeftOutFolders checks rows CR-48 and CR-52 as served: the
// folders of the fixture with their reasons, sentences and include lines,
// the count in scope, the same part at its own path, a call of the `build`
// folder that is read, and what is said without Git or a run that records
// the folders.
func TestUnreadLeftOutFolders(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := scantest.Checkout(t, leftOutFixture)
		indexRoot(t, root, w)
		opt := testOptions(root, s)
		all := unreadGet(t, opt, "/api/v0/unread?scope=all")
		golden.Check(t, "testdata/left-out-folders.golden.json", all.LeftOutFolders)
		page := unreadGet(t, opt, "/api/v0/unread")
		if n := count(t, page, countFoldersLeftOut); n != 3 {
			t.Errorf("%d folders in production scope", n)
		}
		if page.LeftOutFolders.Text == nil || *page.LeftOutFolders.Text != "3 folders with source code were left out because of their names. Calls and routes in them are not on the map." {
			t.Errorf("text %v", page.LeftOutFolders.Text)
		}
		if n := count(t, unreadGet(t, opt, "/api/v0/unread?scope=test"), countFoldersLeftOut); n != 1 {
			t.Errorf("%d folders in test scope", n)
		}
		if page.Files.ScannerGaps.Total != 0 || page.Files.NotRead.Total != 0 {
			t.Errorf("a left-out folder is listed as a file: %+v %+v", page.Files.ScannerGaps, page.Files.NotRead)
		}
		rec := get(t, opt, http.MethodGet, leftOutFoldersPath, nil)
		var own leftOutFoldersResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &own); err != nil || rec.Code != http.StatusOK {
			t.Fatal(rec.Code, err)
		}
		if !reflect.DeepEqual(own.LeftOutFolders, page.LeftOutFolders) {
			t.Errorf("own path %+v\npage %+v", own.LeftOutFolders, page.LeftOutFolders)
		}
		snapshot, err := s.Dump(context.Background(), "fixture")
		if err != nil {
			t.Fatal(err)
		}
		var links []string
		for _, e := range snapshot.Edges {
			if e.Kind == "calls_route" {
				links = append(links, e.Source)
			}
		}
		if len(links) != 1 || !strings.Contains(links[0], "app/screens/build/show.ts") {
			t.Errorf("links of the folder that is read: %v", links)
		}
		changed, err := index.Freshness(context.Background(), root, "fixture", s)
		if err != nil || len(changed) != 0 {
			t.Errorf("changed after the index run: %v %v", changed, err)
		}
	})
	t.Run("without Git", func(t *testing.T) {
		backends(t, func(t *testing.T, w, s store.Store) {
			root := t.TempDir()
			if err := os.Mkdir(filepath.Join(root, "dist"), 0o755); err != nil {
				t.Fatal(err)
			}
			indexRoot(t, root, w)
			part := unreadGet(t, testOptions(root, s), "/api/v0/unread").LeftOutFolders
			if part.Count != nil || part.Text == nil || !reflect.DeepEqual(part.NotChecked, []string{"dist"}) || part.Folders.Total != 0 {
				t.Errorf("%+v", part)
			}
		})
	})
	t.Run("runs that record nothing", func(t *testing.T) {
		for _, c := range []struct{ name, version, want string }{
			{"graphvein", "extractors-71", reasonBeforePass}, {"graphvein", "extractors-72", ""}, {"graphvein", "dev", reasonVersionUnreadable}, {"other", "1", reasonExternalIndexer},
		} {
			if got := leftOutUnknown(&lastRun{Indexer: contract.Indexer{Name: c.name, Version: c.version}}); got != c.want {
				t.Errorf("%s %s: %q", c.name, c.version, got)
			}
		}
		if got := leftOutUnknown(nil); got != reasonNotIndexed {
			t.Errorf("no run: %q", got)
		}
		if index.Version != "extractors-72" && leftOutUnknown(&lastRun{Indexer: contract.Indexer{Name: builtinIndexer, Version: index.Version}}) != "" {
			t.Errorf("this version's own run is not known")
		}
	})
}
