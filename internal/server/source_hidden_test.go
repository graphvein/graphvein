package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/secretmask/planted"
	"github.com/graphvein/graphvein/internal/store"
)

// TestNoAnswerShowsAPlantedSecret indexes every form of a planted secret and
// asks for its file, for each of its lines, for the lines around each place of
// the security overview, and for a search that finds every line. No answer holds
// a planted text, whole or in one of its words.
func TestNoAnswerShowsAPlantedSecret(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := t.TempDir()
		words := map[string][]string{}
		for i, f := range planted.Files {
			text, secrets := f.Plain()
			file := fmt.Sprintf("p%d/%s", i, f.File)
			at := filepath.Join(root, filepath.FromSlash(file))
			if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, s := range secrets {
				for _, w := range strings.Fields(s) {
					if len(w) > 3 {
						words[file] = append(words[file], w)
					}
				}
			}
		}
		indexRoot(t, root, write)
		opt := testOptions(root, read)
		ask := func(path string) (int, string) {
			t.Helper()
			rec := get(t, opt, http.MethodGet, path, nil)
			return rec.Code, rec.Body.String()
		}
		check := func(file, path, body string) {
			t.Helper()
			for _, w := range words[file] {
				if strings.Contains(body, w) {
					t.Errorf("%s holds %q of %s", path, w, file)
				}
			}
		}
		asked := 0
		for i, f := range planted.Files {
			file := fmt.Sprintf("p%d/%s", i, f.File)
			id := url.QueryEscape(storedFileID(file, map[string]string{file: ""}))
			path := "/api/v0/source?from=1&id=" + id
			code, body := ask(path)
			if code == http.StatusNotFound {
				continue // a file no index holds, such as a local env file
			}
			if code != http.StatusOK {
				t.Fatalf("%s: %d %s", path, code, body)
			}
			asked++
			check(file, path, body)
			for line := 1; line <= strings.Count(f.Text, "\n")+1; line++ {
				path := fmt.Sprintf("/api/v0/source?unchanged=1&context=%d&line=%d&id=%s", line%3, line, id)
				if code, body := ask(path); code != http.StatusOK {
					t.Errorf("%s: %d %s", path, code, body)
				} else {
					check(file, path, body)
				}
			}
		}
		if asked < len(planted.Files)*3/4 {
			t.Errorf("only %d of %d files are in the index", asked, len(planted.Files))
		}
		_, body := ask(securityPath + "?tests=true")
		for file := range words {
			check(file, securityPath, body)
		}
		var overview struct {
			Kinds []struct {
				Kind string
				Rows []struct {
					File, Source string
					Line         int
				}
			}
		}
		if err := json.Unmarshal([]byte(body), &overview); err != nil {
			t.Fatal(err)
		}
		places := 0
		for _, k := range overview.Kinds {
			if k.Kind != "passwords" && k.Kind != "ports" {
				continue
			}
			for _, r := range k.Rows {
				path := fmt.Sprintf("/api/v0/source?unchanged=1&line=%d&id=%s", r.Line, url.QueryEscape(r.Source))
				code, body := ask(path)
				if code != http.StatusOK || !strings.Contains(body, `"state":"exact"`) {
					t.Errorf("%s: %d %s", path, code, body)
				}
				check(r.File, path, body)
				places++
			}
		}
		if places < 60 {
			t.Errorf("only %d places", places)
		}
		_, body = ask("/api/v0/search/text?regexp=1&scope=all&context=2&limit=500&q=" + url.QueryEscape("."))
		for file := range words {
			at := strings.Index(body, `"`+file+`"`)
			if at < 0 {
				continue
			}
			end := strings.Index(body[at:], `"file":`)
			if end < 0 {
				end = len(body) - at
			}
			check(file, "the text search", body[at:at+end])
		}
	})
}

// TestSourceOfAnUnchangedFileOnly: with unchanged=1 a file that is not the
// indexed one any more shows no line, and the state says why.
func TestSourceOfAnUnchangedFileOnly(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := t.TempDir()
		at := filepath.Join(root, "compose.yml")
		text := "services:\n  db:\n    image: postgres:16\n    ports: [\"5432:5432\"]\n"
		if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		indexRoot(t, root, write)
		opt := testOptions(root, read)
		ask := func(query string) sourceView {
			t.Helper()
			rec := get(t, opt, http.MethodGet, "/api/v0/source?id="+url.QueryEscape(storedFileID("compose.yml", map[string]string{"compose.yml": ""}))+query, nil)
			var out sourceResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			return out.Source
		}
		if s := ask("&line=4&unchanged=1"); s.State != sourceExact || len(s.Lines) != 4 || s.Highlight == nil {
			t.Errorf("unchanged: %+v", s)
		}
		if err := os.WriteFile(at, []byte("# a new line\n"+text), 0o644); err != nil {
			t.Fatal(err)
		}
		if s := ask("&line=4&unchanged=1"); s.State != sourceChanged || len(s.Lines) != 0 || s.FirstLine != nil || s.Highlight != nil {
			t.Errorf("changed: %+v", s)
		}
		if s := ask("&line=4"); s.State != sourceChanged || len(s.Lines) != 5 {
			t.Errorf("changed, without unchanged=1: %+v", s)
		}
		if err := os.Remove(at); err != nil {
			t.Fatal(err)
		}
		if s := ask("&line=4&unchanged=1"); s.State != sourceMissing || len(s.Lines) != 0 {
			t.Errorf("removed: %+v", s)
		}
	})
}
