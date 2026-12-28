package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/helpkind"
	"github.com/graphvein/graphvein/internal/store"
)

// envSidesRoot copies the help-env-sides fixture, restoring its inert
// names, with graphvein.yaml holding cfg (none when empty).
func envSidesRoot(t *testing.T, cfg string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/help-env-sides")); err != nil {
		t.Fatal(err)
	}
	for from, to := range map[string]string{"_compose.yml": "compose.yml", "posts/_env.example": "posts/.env.example", "moderation/_env.example": "moderation/.env.example"} {
		if err := os.Rename(filepath.Join(root, from), filepath.Join(root, to)); err != nil {
			t.Fatal(err)
		}
	}
	writeSidesConfig(t, root, cfg)
	return root
}

func writeSidesConfig(t *testing.T, root, cfg string) {
	t.Helper()
	if cfg == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(root, "graphvein.yaml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
}

// storedCalls reads the HTTP calls of the latest index by file and base
// expression.
func storedCalls(t *testing.T, hs *helpServer) map[string]map[string]any {
	t.Helper()
	rec := hs.do(http.MethodGet, "/api/v0/api/calls?transport=http&status=linked,ambiguous,unplaced,unmatched,external&scope=all", "", nil)
	var out struct {
		Calls []struct {
			Node struct {
				File       string         `json:"file"`
				Attributes map[string]any `json:"attributes"`
			} `json:"node"`
		} `json:"calls"`
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
		t.Fatalf("calls: %d %s", rec.Code, rec.Body)
	}
	calls := map[string]map[string]any{}
	for _, c := range out.Calls {
		e, _ := c.Node.Attributes["base_expression"].(string)
		calls[c.Node.File+" "+e] = c.Node.Attributes
	}
	return calls
}

const sidesDeclared = "version: 1\nclients:\n  env_bases:\n" +
	"    - expression: process.env.AUDIT_API\n      environments:\n        development: http://localhost:4005\n      use: development\n" +
	"    - expression: process.env.PAY_API\n      environments:\n        production: https://api.paysvc.net\n      use: production\n"

// TestQuestionsEnvBaseSides: the review's reproduction of rows HR-5,
// HR-41, HR-42, HR-45 and HR-46 on server-side, browser and mixed calls
// (testdata/fixtures/help-env-sides). Each value preset's gain is its
// preview's change count (a call made external counts as the external
// preset counts it), mixed questions included; the question's gain is its
// best preset's; the answer text and the preview note state each side's
// rule; changing or removing an applied declaration previews every link
// and external system the next index run removes, and that run agrees.
func TestQuestionsEnvBaseSides(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := envSidesRoot(t, "")
		indexRoot(t, root, write)
		hs := &helpServer{explorerServer: &explorerServer{t: t, h: NewHandler(testOptions(root, read), testHosts)}, root: root, write: write}
		questions := map[string]helpkind.Question{}
		for _, q := range hs.questions("?limit=50").Questions.Items {
			if q.Kind == helpkind.EnvBase {
				questions[q.Key] = q
			}
		}
		for _, key := range []string{"process.env.EVENTS_API", "process.env.AUDIT_API", "process.env.PAY_API"} {
			q, ok := questions[key]
			if !ok {
				t.Fatalf("no question %s in %v", key, questions)
			}
			best, values := -1, 0
			for _, p := range q.Presets {
				if p.Gain == nil {
					t.Errorf("%s %s: no gain", key, p.ID)
					continue
				}
				if *p.Gain > best {
					best = *p.Gain
				}
				if p.Source != "env_file" {
					continue
				}
				values++
				code, prev, body := hs.preview(`{"kind":"env_base","key":"` + key + `","preset":"` + p.ID + `"}`)
				if code != 200 {
					t.Fatalf("%s %s: %d %s", key, p.ID, code, body)
				}
				if got := prev.Summary["links_added"] + prev.Summary["links_changed"]; got != *p.Gain || got == 0 {
					t.Errorf("%s %s: gain %d, preview %v", key, p.ID, *p.Gain, prev.Summary)
				}
			}
			if values == 0 || q.Gain.Total != best {
				t.Errorf("%s: %d value presets, question gain %d, best preset %d", key, values, q.Gain.Total, best)
			}
		}
		// Row HR-41 (F3): the answer states the rule of the calls' sides.
		if more := questions["process.env.PAY_API"].Answer.More; !strings.HasPrefix(more, "This call runs on a server: a server address (http:// or https://) places them by its host and port") || strings.Contains(more, "path it holds after the host") {
			t.Errorf("server-side answer: %q", more)
		}
		if more := questions["process.env.EVENTS_API"].Answer.More; !strings.Contains(more, "2 calls run on a server: a server address") || !strings.Contains(more, "1 call runs in the browser: a path starting with /") {
			t.Errorf("mixed answer: %q", more)
		}
		_, mixed, _ := hs.preview(`{"kind":"env_base","key":"process.env.EVENTS_API","value":"http://localhost:4005"}`)
		if mixed.Note == nil || !strings.Contains(*mixed.Note, "2 server-side calls: calls made on a server link only to routes of the service at this host and port") || !strings.Contains(*mixed.Note, "1 browser call: links use the path") {
			t.Errorf("mixed note: %v", mixed.Note)
		}
		// The external outcome is a change in the preview and the gain.
		_, pay, _ := hs.preview(`{"kind":"env_base","key":"process.env.PAY_API","value":"https://api.paysvc.net"}`)
		if pay.Summary["links_changed"] != 1 || pay.Items.Total != 1 || pay.Items.Items[0].After.Status != "external" {
			t.Errorf("external value: %+v", pay)
		}

		// Row HR-45, HR-46 (F8): the declarations applied, then changed
		// or removed.
		writeSidesConfig(t, root, sidesDeclared)
		indexRoot(t, root, write)
		calls := storedCalls(t, hs)
		if a := calls["moderation/index.js process.env.AUDIT_API"]; a["status"] != "linked" {
			t.Fatalf("AUDIT_API applied: %v", a)
		}
		if a := calls["moderation/index.js process.env.PAY_API"]; a["status"] != "external" {
			t.Fatalf("PAY_API applied: %v", a)
		}
		removes := func(body, before, after string) {
			t.Helper()
			code, p, raw := hs.preview(body)
			if code != 200 || p.Summary["links_removed"] != 1 || p.Items.Total != 1 {
				t.Fatalf("%s: %d %s", body, code, raw)
			}
			it := p.Items.Items[0]
			if it.Change != "removed" || it.Before == nil || it.Before.Status != before || it.After == nil || it.After.Status != after {
				t.Errorf("%s: item %+v before %+v after %+v", body, it, it.Before, it.After)
			}
			if before == "linked" && (it.Before.Target == nil || !strings.Contains(*it.Before.Target, "eventbus/main.py#POST")) {
				t.Errorf("%s: the removed link is not named: %+v", body, it.Before)
			}
		}
		removes(`{"kind":"env_base","key":"process.env.AUDIT_API","value":"http://localhost:4999","environment":"development"}`, "linked", "unplaced")
		removes(`{"kind":"env_base","key":"process.env.AUDIT_API","value":"/api","environment":"development"}`, "linked", "unplaced")
		removes(`{"kind":"env_base","key":"process.env.PAY_API","value":"http://localhost:4005","environment":"production"}`, "external", "unmatched")
		removes(`{"kind":"env_base","key":"process.env.AUDIT_API","action":"remove"}`, "linked", "unplaced")
		removes(`{"kind":"env_base","key":"process.env.PAY_API","action":"remove"}`, "external", "unplaced")

		// The next index run agrees with the previews of the changes.
		writeSidesConfig(t, root, strings.NewReplacer("development: http://localhost:4005", "development: http://localhost:4999", "production: https://api.paysvc.net", "production: http://localhost:4005").Replace(sidesDeclared))
		indexRoot(t, root, write)
		calls = storedCalls(t, hs)
		if a := calls["moderation/index.js process.env.AUDIT_API"]; a["status"] != "unplaced" {
			t.Errorf("AUDIT_API changed: %v", a["status"])
		}
		if a := calls["moderation/index.js process.env.PAY_API"]; a["status"] != "unmatched" {
			t.Errorf("PAY_API changed: %v", a["status"])
		}
	})
}
