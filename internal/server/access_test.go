package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/access"
	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/store"
)

func accessOf(t *testing.T, opt Options, query string) accessResponse {
	t.Helper()
	rec := get(t, opt, http.MethodGet, accessPath+query, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: %d %s", query, rec.Code, rec.Body.String())
	}
	var out accessResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func accessRow(t *testing.T, r accessResponse, name string) access.Row {
	t.Helper()
	for _, row := range r.Rows {
		if row.Name() == name {
			return row
		}
	}
	t.Fatalf("no row %s", name)
	return access.Row{}
}

func previewMark(t *testing.T, opt Options, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, accessPreviewPath, strings.NewReader(body))
	req.Host = testHost
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	NewHandler(opt, testHosts).ServeHTTP(rec, req)
	return rec
}

// TestAccess answers the login checks of the fixture on both backends:
// states, filter, and a mark with its preview and its undo (rows
// LC-23 and LC-24).
func TestAccess(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/login-checks")); err != nil {
			t.Fatal(err)
		}
		indexRoot(t, root, w)
		opt := testOptions(root, s)
		all := accessOf(t, opt, "")
		if all.Total != len(all.Rows) || all.Counts[logincheck.Seen] == 0 || all.Counts[logincheck.NoneSeen] == 0 || all.Counts[logincheck.NotKnown] == 0 {
			t.Fatalf("counts %v of %d", all.Counts, all.Total)
		}
		for _, row := range all.Rows {
			if (row.State == logincheck.NotKnown || row.State == logincheck.NoneSeen) == (row.Why == "") {
				t.Errorf("%s is %s with the reason %q", row.Name(), row.State, row.Why)
			}
			if len(row.Reasons) > access.MaxReasons {
				t.Errorf("%s lists %d reasons", row.Name(), len(row.Reasons))
			}
		}
		none := accessOf(t, opt, "?state=none_seen")
		if len(none.Rows) != all.Counts[logincheck.NoneSeen] || none.Total != all.Total {
			t.Errorf("filter: %d rows of %d, want %d", len(none.Rows), none.Total, all.Counts[logincheck.NoneSeen])
		}
		if rec := get(t, opt, http.MethodGet, accessPath+"?state=protected", nil); rec.Code != http.StatusBadRequest {
			t.Errorf("an unknown state answers %d", rec.Code)
		}

		// Marking the library of a route that is not known.
		target := "GET /unknown/cron"
		before := accessRow(t, all, target)
		if before.State != logincheck.NotKnown || len(before.Steps) == 0 {
			t.Fatalf("%s is %s with %d steps", target, before.State, len(before.Steps))
		}
		res := previewMark(t, opt, `{"op":"mark","function":"Auth.Cron","file":"ginapp/app.go"}`)
		var preview accessPreviewResponse
		if err := json.Unmarshal(res.Body.Bytes(), &preview); res.Code != http.StatusOK || err != nil {
			t.Fatalf("preview: %d %s", res.Code, res.Body.String())
		}
		if preview.Routes != 1 || preview.Changes[0].After != logincheck.Declared || preview.Diff == "" || preview.BaseHash == "" {
			t.Fatalf("preview %+v", preview)
		}
		file := filepath.Join(root, config.File)
		if _, err := os.Stat(file); err == nil {
			t.Fatal("a preview wrote graphvein.yaml")
		}
		if err := os.WriteFile(file, []byte(preview.Text), 0o644); err != nil {
			t.Fatal(err)
		}
		marked := accessOf(t, opt, "")
		row := accessRow(t, marked, target)
		if row.State != logincheck.Declared || row.Declared == nil || row.Declared.Changed || marked.Counts[logincheck.Declared] != 1 {
			t.Errorf("marked %+v", row)
		}
		// The code of the function changed since: the mark stays and says so.
		text := strings.Replace(preview.Text, "hash: sha256:", "hash: sha256:0", 1)
		text = strings.Replace(text, text[strings.Index(text, "sha256:"):strings.Index(text, "sha256:")+72], "sha256:"+strings.Repeat("0", 64), 1)
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if row = accessRow(t, accessOf(t, opt, ""), target); row.Declared == nil || !row.Declared.Changed {
			t.Errorf("a changed function: %+v\n%s", row.Declared, text)
		}
		res = previewMark(t, opt, `{"op":"unmark","function":"Auth.Cron","file":"ginapp/app.go"}`)
		if err := json.Unmarshal(res.Body.Bytes(), &preview); res.Code != http.StatusOK || err != nil || preview.Routes != 1 || preview.Changes[0].After != logincheck.NotKnown {
			t.Errorf("undo: %d %s", res.Code, res.Body.String())
		}

		// Open on purpose stays among the routes without a check.
		if err := os.WriteFile(file, []byte("version: 1\naccess:\n  open:\n    - route: GET /none/optional\n      reason: visitors may read\n    - route: GET /gone\n  checks:\n    - function: Gone\n      file: ginapp/app.go\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		open := accessOf(t, opt, "")
		if open.Counts[logincheck.NoneSeen] != all.Counts[logincheck.NoneSeen] || open.OpenOnPurpose == 0 || len(open.Unused) != 2 {
			t.Errorf("open: %v, %d on purpose, unused %+v", open.Counts, open.OpenOnPurpose, open.Unused)
		}
		if got := accessOf(t, opt, "?state=none_seen&open=false"); len(got.Rows) != open.Counts[logincheck.NoneSeen]-open.OpenOnPurpose {
			t.Errorf("without the open ones: %d rows", len(got.Rows))
		}
		for _, body := range []string{`{"op":"mark","function":"Nope","file":"ginapp/app.go"}`, `{"op":"open","route":"GET /nope"}`} {
			if res := previewMark(t, opt, body); res.Code != http.StatusNotFound {
				t.Errorf("%s: %d", body, res.Code)
			}
		}
	})
}
