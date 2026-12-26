package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/helpkind"
	"github.com/graphvein/graphvein/internal/store"
)

// TestQuestionsBasePath asks about the values in front of the routes of the
// base-path-setting fixture (T150): once for a value, never for a secret or a
// name with several values, for the whole path where more is unread above, and
// with an answer given before the known path was read offered without it.
func TestQuestionsBasePath(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/base-path-setting")); err != nil {
			t.Fatal(err)
		}
		const (
			route  = "mount:api/api.go#Chi%20r.Route%28path.Join%28cfg.BaseURL%2Cversion%29%29"
			handle = "mount:shop/shop.go#Outer%20m.Handle%28cfg.BaseURL%2B%22%2Finner%2F%22%29"
			twice  = "mount:cases/cases.go#Twice%20m.Handle%28cfg.BaseURL%2B%22%2Fx%2F%22%29"
			odd    = "mount:shop/shop.go#Below%20r.PathPrefix%28cfg.BaseURL%2B%22%2Fv1%22%29"
		)
		yaml := "version: 1\nroutes:\n  prefixes:\n"
		for _, d := range [][2]string{{route, "/shop/v1"}, {handle, "/shop/inner"}, {odd, "/other"}, {twice, "/shop/x"}} {
			yaml += "    - hop: " + d[0] + "\n      value: " + d[1] + "\n      registration: sha256:" + strings.Repeat("0", 64) + "\n"
		}
		if err := os.WriteFile(filepath.Join(root, config.File), []byte(yaml), 0o600); err != nil {
			t.Fatal(err)
		}
		hs := newHelpServerAt(t, root, write, read)
		found := map[string]helpkind.Question{}
		for _, q := range hs.questions("?limit=200").Questions.Items {
			if q.Kind == helpkind.RoutePrefix {
				found[q.Question] = q
			}
		}
		if t.Failed() {
			return
		}
		preset := func(question, value, note string) {
			t.Helper()
			q, ok := found[question]
			if !ok {
				t.Errorf("no question %q", question)
				return
			}
			got, notes := "", strings.Join(q.Notes, "\n")
			for _, p := range q.Presets {
				got += p.Value + " (" + p.Source + ")"
			}
			if got != value || note != "" && !strings.Contains(notes, note) {
				t.Errorf("%s: presets %q, notes %q", question, got, notes)
			}
		}
		preset("What path does `cfg.BaseURL` hold? The code puts it in front of 5 routes (api/api.go:29).", "/shop (earlier)", "This question changed. Graphvein now reads `/files` and `/v1` and `/v2` itself and asks for `cfg.BaseURL` alone.")
		preset("What path does `cfg.BaseURL` hold? The code puts it in front of 1 route (shop/shop.go:44).", "/shop (calls)", "Graphvein now reads `/inner` itself")
		preset("What path does `cfg.BaseURL` hold? The code puts it in front of 2 routes (cases/cases.go:196).", "/shop (earlier)", "Graphvein now reads `/x` and `/v1` itself and asks for `cfg.BaseURL` alone.")
		preset("What path does `cfg.BaseURL` hold? The code puts it in front of 1 route (shop/shop.go:34).", "", "")
		preset("Which path stands in front of the 1 route below `cfg.Second` (cases/cases.go:68)?", "", "")
		q := found["What path does `cfg.BaseURL` hold? The code puts it in front of 5 routes (api/api.go:29)."]
		if code, p, body := hs.preview(`{"kind":"route_prefix","key":"` + q.Key + `","preset":"earlier:/shop"}`); code != 200 || p.Text == nil || !strings.Contains(*p.Text, "value: /shop\n") {
			t.Errorf("preview of the earlier answer: %d %s", code, body)
		}
		stale := 0
		for text, q := range found {
			if strings.HasPrefix(text, "This earlier answer is no longer used. Graphvein now reads `/") {
				stale++
			}
			for _, secret := range []string{"Token", "WebhookSecret"} {
				if strings.Contains(text+q.Key, secret) {
					t.Errorf("asks about a secret: %s", text)
				}
			}
		}
		if stale != 4 {
			t.Errorf("%d earlier answers named as unused, want 4", stale)
		}
		if t.Failed() {
			for text := range found {
				t.Log(text)
			}
		}
	})
}
