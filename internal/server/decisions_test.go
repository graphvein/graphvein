package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/decision"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

// indexDecisions copies and indexes the fixture of internal/decision.
func indexDecisions(t *testing.T, s store.Store) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../decision/testdata/records")); err != nil {
		t.Fatal(err)
	}
	indexRoot(t, root, s)
	return root
}

// TestDecisionContract keeps decisionRows and the document's table 1:1.
func TestDecisionContract(t *testing.T) {
	data, err := os.ReadFile("../../docs/contract/claims/decision-records.md")
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile("decisions_test.go")
	if err != nil {
		t.Fatal(err)
	}
	var got, want []string
	for _, m := range regexp.MustCompile(`(?m)^\| (DL-\w+) \| ([^|]+) \|`).FindAllStringSubmatch(string(data), -1) {
		got = append(got, m[1]+" "+m[2])
	}
	for _, r := range decisionRows {
		want = append(want, r.ID+" "+r.Topic)
		if !strings.Contains(string(source), "func "+r.Test+"(") {
			t.Errorf("%s names no test: %s", r.ID, r.Test)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("document rows\n%q\ncode rows\n%q", got, want)
	}
}

// TestDecisions reads the list with its filters (rows DL-2 to DL-7).
func TestDecisions(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		opt := testOptions(indexDecisions(t, write), read)
		list := func(query string) decisionsResponse {
			t.Helper()
			rec := get(t, opt, http.MethodGet, decisionsPath+query, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
			}
			var out decisionsResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
			return out
		}
		paths := func(r decisionsResponse) []string {
			out := []string{}
			for _, i := range r.Records {
				out = append(out, strings.TrimSuffix(strings.TrimPrefix(i.Path, "docs/adr/"), ".md"))
			}
			return out
		}
		all := list("")
		if !all.Known || all.Total != 13 || len(all.Records) != 13 || all.LeftOutTotal != 7 || len(all.LeftOut) != 0 || len(all.Folders) != 5 {
			t.Fatalf("known %v, %d of %d records, %d left out, folders %+v", all.Known, len(all.Records), all.Total, all.LeftOutTotal, all.Folders)
		}
		if want := map[string]int{"accepted": 3, "as_written": 5, "not_read": 2, "proposed": 1, "rejected": 1, "superseded": 1}; !reflect.DeepEqual(all.Statuses, want) {
			t.Errorf("statuses %v, want %v", all.Statuses, want)
		}
		left := list("?left_out=true")
		if len(left.LeftOut) != 7 || left.Total != 7 || len(left.Records) != 0 || left.LeftOutTotal != 7 {
			t.Errorf("left out: %+v", left)
		}
		if page := list("?left_out=true&limit=2&offset=6"); !slices.Equal(page.LeftOut, left.LeftOut[6:]) || page.Total != 7 {
			t.Errorf("last page of files left out: %+v", page.LeftOut)
		}
		for i, l := range left.LeftOut {
			if left.Reasons[l.Reason] == "" || l.Row == "" {
				t.Errorf("left out %d without a reason: %+v", i, l)
			}
		}
		// DL-6: the older record does not say it, or says it in its own words.
		second := all.Records[1]
		if second.Status.Text != "Accepted" || second.StatusGroup != "as_written" || len(second.ReplacedBy) != 1 || second.ReplacedBy[0].Path != "docs/adr/0004-send-mail-through-a-provider.md" || len(second.ReplacedBy[0].Stated) != 2 {
			t.Errorf("replaced record: %+v", second)
		}
		fourth := all.Records[3]
		if len(fourth.Replaces) != 1 || len(fourth.Amends) != 1 || fourth.Amends[0].Path != "docs/adr/0007-email-template-engine.md" {
			t.Errorf("replacing record: %+v", fourth)
		}
		if first := all.Records[0]; !reflect.DeepEqual(first.Names, map[string]int{"file": 2, "route": 3, "service": 1}) || len(first.AmendedBy) != 1 {
			t.Errorf("names %v, amended by %v", first.Names, first.AmendedBy)
		}
		if got := paths(list("?limit=2&offset=1")); !slices.Equal(got, []string{"0002-send-mail-from-a-queue", "0003-cache-prices"}) {
			t.Errorf("page: %v", got)
		}
		if got := list("?status=accepted"); got.Total != 3 || got.Statuses["proposed"] != 1 {
			t.Errorf("accepted: %+v", got)
		}
		if got := list("?folder=docs/rfcs"); got.Total != 2 || got.Records[0].Status.Declared == nil || got.Records[0].StatusGroup != "accepted" {
			t.Errorf("folder: %+v", got.Records)
		}
		if got := paths(list("?names=services/orders/store.go")); !slices.Equal(got, []string{"0001-keep-orders-in-postgres", "0003-cache-prices"}) {
			t.Errorf("records naming a file: %v", got)
		}
		if got := paths(list("?names=" + url.QueryEscape("route:services/orders/server.js#POST%20%2Fapi%2Forders"))); !slices.Equal(got, []string{"0001-keep-orders-in-postgres"}) {
			t.Errorf("records naming a route: %v", got)
		}
		for query, code := range map[string]int{"?names=nowhere.go": 404, "?names=../x": 400, "?status=done": 400, "?limit=0": 400, "?offset=-1": 400, "?limit=x": 400, "?left_out=x": 400, "?left_out=true&status=accepted": 400} {
			if rec := get(t, opt, http.MethodGet, decisionsPath+query, nil); rec.Code != code {
				t.Errorf("%s: %d, want %d", query, rec.Code, code)
			}
		}
	})
}

// TestDecision reads one record (rows DL-8 and DL-9).
func TestDecision(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		opt := testOptions(indexDecisions(t, write), read)
		one := func(path string) decisionResponse {
			t.Helper()
			rec := get(t, opt, http.MethodGet, decisionPath+"?path="+path, nil)
			var out decisionResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &out); rec.Code != http.StatusOK || err != nil {
				t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
			}
			return out
		}
		first := one("docs/adr/0001-keep-orders-in-postgres.md")
		var got []string
		for _, m := range first.Mentions {
			for _, to := range m.Targets {
				got = append(got, m.Provenance+" "+to.Label)
			}
			if m.Assumption != "" && first.Assumptions[m.Assumption] == "" {
				t.Errorf("no text of %s", m.Assumption)
			}
		}
		if want := []string{"fact services/orders/store.go", "fact services/orders/list.go", "inferred GET /api/orders/:id", "inferred GET /api/orders", "inferred POST /api/orders", "inferred orders"}; !slices.Equal(got, want) {
			t.Errorf("mentions %q, want %q", got, want)
		}
		second := one("docs/adr/0002-send-mail-from-a-queue.md")
		if len(second.Relations) != 1 || len(second.NamedBy) != 1 || second.NamedBy[0].Path != "docs/adr/0004-send-mail-through-a-provider.md" {
			t.Errorf("relations %+v, named by %+v", second.Relations, second.NamedBy)
		}
		for _, code := range []decision.Reason{decision.StatusSaysMore, decision.FileMissing, decision.RouteMissing} {
			if second.Reasons[code] == "" {
				t.Errorf("no text of %s", code)
			}
		}
		for query, code := range map[string]int{"": 400, "?path=": 400, "?path=/x": 400, "?path=docs/adr/README.md": 404} {
			if rec := get(t, opt, http.MethodGet, decisionPath+query, nil); rec.Code != code {
				t.Errorf("%s: %d, want %d", query, rec.Code, code)
			}
		}
	})
}

// TestDecisionsNotKnown: row DL-1.
func TestDecisionsNotKnown(t *testing.T) {
	run := func(name, version string) *lastRun {
		return &lastRun{Indexer: contract.Indexer{Name: name, Version: version}}
	}
	for _, c := range []struct {
		last  *lastRun
		known bool
	}{{nil, false}, {run("other", "extractors-72"), false}, {run("graphvein", "extractors-71"), false}, {run("graphvein", "extractors-72"), true}, {run("graphvein", "x"), false}} {
		if known, reason := decisionsKnown(c.last); known != c.known || known != (reason == "") {
			t.Errorf("%+v: %v %q", c.last, known, reason)
		}
	}
}

// TestDecisionsNamed: row DL-10.
func TestDecisionsNamed(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := indexDecisions(t, write)
		opt := testOptions(root, read)
		rec := get(t, opt, http.MethodGet, decisionsNamedPath+"?limit=200", nil)
		var out decisionsNamedResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &out); rec.Code != http.StatusOK || err != nil {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		for i, c := range out.Named {
			if i > 0 && c.Records > out.Named[i-1].Records {
				t.Errorf("%s comes after a code that fewer records name", c.Label)
			}
			if strings.HasSuffix(c.File, ".md") {
				t.Errorf("%s is no code", c.File)
			}
			if c.Kind == "file" && c.File == "services/orders/store.go" && c.Records != 2 {
				t.Errorf("%s is named by %d records, want 2", c.File, c.Records)
			}
		}
		golden.CheckRoot(t, "testdata/decisions-named.golden.json", out.Named, root)
		if rec := get(t, opt, http.MethodGet, decisionsNamedPath+"?limit=0", nil); rec.Code != http.StatusBadRequest {
			t.Errorf("limit 0: %d", rec.Code)
		}
	})
}

// TestDecisionText: row DL-11.
func TestDecisionText(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := indexDecisions(t, write)
		opt := testOptions(root, read)
		const path = "docs/adr/0003-cache-prices.md"
		text := func(query string) *decisionText {
			t.Helper()
			rec := get(t, opt, http.MethodGet, decisionPath+"?path="+path+query, nil)
			var out decisionResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &out); rec.Code != http.StatusOK || err != nil {
				t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
			}
			return out.Text
		}
		if got := text(""); got != nil {
			t.Errorf("text without asking: %+v", got)
		}
		file := filepath.Join(root, filepath.FromSlash(path))
		want, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if got := text("&text=1"); got == nil || got.State != "" || got.Text != strings.ReplaceAll(string(want), "\r\n", "\n") {
			t.Errorf("text: %+v", got)
		}
		// Assembled here, so that no file of the repository holds one.
		key := "AKIA" + "IOSFODNN7" + "ABCDEFG"
		if err := os.WriteFile(file, append(want, []byte("\naws_access_key_id = "+key+"\n")...), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := text("&text=1"); got.State != sourceChanged || strings.Contains(got.Text, key) || !strings.Contains(got.Text, "aws_access_key_id") {
			t.Errorf("changed text: %+v", got)
		}
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		if got := text("&text=1"); got.State != sourceMissing || got.Text != "" {
			t.Errorf("text of a file that is gone: %+v", got)
		}
		if rec := get(t, opt, http.MethodGet, decisionPath+"?path="+path+"&text=yes", nil); rec.Code != http.StatusBadRequest {
			t.Errorf("text=yes: %d", rec.Code)
		}
	})
}
