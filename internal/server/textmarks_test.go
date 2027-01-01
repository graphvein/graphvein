package server

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/shownhash"
	"github.com/graphvein/graphvein/internal/store"
)

const markedCode = `const express = require('express')
const app = express()
function checkLogin(req, res, next) {
  if (req.headers.token !== 'zebra7quartz') return res.status(401).end()
  next()
}
function plainCheck(req, res, next) {
  if (!req.user) return res.status(401).end()
  next()
}
app.get('/a', checkLogin, (req, res) => res.json([]))
app.get('/b', plainCheck, (req, res) => res.json([]))
app.get('/c', requireToken('zebra7quartz'), (req, res) => res.json([]))
module.exports = app
`

// TestMarksHoldNoPlainHash: HM-7. The hash of a function with a hidden part is
// that of its text with the stars, in the preview and in the file; the plain one
// of an older mark still fits and is written anew by the next edit.
func TestMarksHoldNoPlainHash(t *testing.T) {
	defer shownhash.Keyed()()
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		write := func(file, text string) {
			t.Helper()
			if err := os.MkdirAll(filepath.Dir(filepath.Join(root, file)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, file), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		write("package.json", `{"name":"shop","dependencies":{"express":"^4"}}`)
		write("src/app.js", markedCode)
		indexRoot(t, root, w)
		opt := testOptions(root, s)
		hashes := map[string]string{}
		nodes, err := s.Nodes(context.Background(), "fixture", store.Query{File: "src/app.js"})
		if err != nil {
			t.Fatal(err)
		}
		route := ""
		for _, n := range nodes {
			hashes[n.Name] = n.ContentHash
			if n.Kind == "route" && n.Span != nil && n.Span.StartLine == 13 {
				route, hashes["route"] = n.Identity, n.ContentHash
			}
		}
		preview := func(function string) accessPreviewResponse {
			t.Helper()
			res := previewMark(t, opt, `{"op":"mark","function":"`+function+`","file":"src/app.js"}`)
			var out accessPreviewResponse
			if err := json.Unmarshal(res.Body.Bytes(), &out); res.Code != http.StatusOK || err != nil {
				t.Fatalf("preview of %s: %d %s", function, res.Code, res.Body)
			}
			return out
		}
		secret, plain := preview("checkLogin"), preview("plainCheck")
		if strings.Contains(secret.Text+secret.Diff, hashes["checkLogin"]) || !strings.Contains(secret.Text, "hash: sha256:") {
			t.Errorf("the mark of a function with a hidden part: %s", secret.Text)
		}
		if !strings.Contains(plain.Text, hashes["plainCheck"]) {
			t.Errorf("the mark of a function without one: %s", plain.Text)
		}
		changed := func(function string) bool {
			t.Helper()
			for _, r := range accessOf(t, opt, "").Rows {
				if r.Declared != nil && r.Declared.Function == function {
					return r.Declared.Changed
				}
			}
			cfg, _ := config.Load(root)
			m, err := NewTextMarks(context.Background(), s, "fixture", root)
			if err != nil {
				t.Fatal(err)
			}
			a, err := m.Access(cfg.Access)
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range a.Checks {
				if c.Function == function {
					return c.Hash != hashes[function]
				}
			}
			t.Fatalf("no mark of %s", function)
			return false
		}
		write(config.File, secret.Text)
		if changed("checkLogin") {
			t.Error("the new form does not fit")
		}
		// The form v0.4.4 wrote.
		write(config.File, "version: 1\naccess:\n  checks:\n    - function: checkLogin\n      file: src/app.js\n      hash: "+hashes["checkLogin"]+"\n")
		if changed("checkLogin") {
			t.Error("the old form does not fit")
		}
		if next := preview("plainCheck"); strings.Contains(next.Text, hashes["checkLogin"]) || !strings.Contains(next.Text, "function: checkLogin") {
			t.Errorf("the next edit keeps the old form: %s", next.Text)
		}
		// The registration of a path value.
		if route != "" {
			hash, err := explorerValuesHandler{opt: opt}.registration(context.Background(), route, "/x/c")
			if err != nil || hash == "" || hash == hashes["route"] {
				t.Errorf("registration %q, error %v", hash, err)
			}
			write(config.File, "version: 1\nexplorer:\n  path_values:\n    - key: \""+route+"\"\n      value: /x/c\n      registration: "+hashes["route"]+"\n")
			for _, path := range []string{"/api/v0/openapi", explorerValuesPath} {
				if body := get(t, opt, http.MethodGet, path, nil).Body.String(); strings.Contains(body, hashes["route"]) {
					t.Errorf("%s holds the plain hash of a route", path)
				}
			}
		} else {
			t.Error("the fixture has no route in line 13")
		}
		// A change of the rest of the function is seen.
		write(config.File, secret.Text)
		write("src/app.js", strings.Replace(markedCode, "res.status(401).end()\n  next()\n}\nfunction plain", "res.status(403).end()\n  next()\n}\nfunction plain", 1))
		indexRoot(t, root, w)
		nodes, err = s.NodesByIdentity(context.Background(), "fixture", []string{mustID(t, "function", "src/app.js", "checkLogin")})
		if err != nil || len(nodes) != 1 {
			t.Fatalf("%d nodes, error %v", len(nodes), err)
		}
		hashes["checkLogin"] = nodes[0].ContentHash
		if !changed("checkLogin") {
			t.Error("a changed function is not seen")
		}
	})
}

func mustID(t *testing.T, kind, file, name string) string {
	t.Helper()
	id, err := contract.Identity(kind, file, name)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
