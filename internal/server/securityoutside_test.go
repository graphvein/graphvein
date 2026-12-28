package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

// outsideRoot copies the security-outside fixture under its real names.
func outsideRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/security-outside")); err != nil {
		t.Fatal(err)
	}
	for from, to := range map[string]string{"_compose.yml": "compose.yml", "svc/_Dockerfile": "svc/Dockerfile"} {
		if err := os.Rename(filepath.Join(root, filepath.FromSlash(from)), filepath.Join(root, filepath.FromSlash(to))); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func securityAnswer(t *testing.T, opt Options, query string) map[string]any {
	t.Helper()
	rec := get(t, opt, http.MethodGet, securityPath+query, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	for _, planted := range []string{"planted-query", "planted-password"} {
		if strings.Contains(rec.Body.String(), planted) {
			t.Errorf("the answer holds %s", planted)
		}
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func kindOf(t *testing.T, body map[string]any, name string) map[string]any {
	t.Helper()
	for _, k := range objects(body["kinds"]) {
		if k["kind"] == name {
			return k
		}
	}
	t.Fatalf("no kind %s", name)
	return nil
}

// TestSecurityOutside checks rows SO-9 to SO-11, SO-26, SO-27 and SV-11 on the
// fixture, on both backends: the answer against its golden, and its numbers
// against the rows they stand for.
func TestSecurityOutside(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := outsideRoot(t)
		opt := testOptions(root, read)
		indexRoot(t, root, write)
		body := securityAnswer(t, opt, "")
		withoutLinks(t, body)
		sharedNotes(t, body)
		k := kindOf(t, body, outsideKind)
		var entry map[string]any
		for _, e := range objects(body["first"]) {
			if e["step"] == float64(stepNotEncrypted) {
				entry = e
			}
		}
		golden.Check(t, filepath.Join("testdata", "security-outside.golden.json"), map[string]any{"kind": k, "first": entry})
		var hosts, open []string
		for _, r := range objects(k["rows"]) {
			hosts = append(hosts, fmt.Sprint(r["host"], " ", r["encryption"]))
			if intOf(r["not_encrypted_calls"]) > 0 {
				open = append(open, r["key"].(string))
			}
		}
		if want := []string{"ads.planted-banner.com not_encrypted", "pay.planted-billing.com not_encrypted", "weather.planted-sky.com not_encrypted", "status.planted-page.com mixed", "chat.planted-relay.com encrypted", "mail.planted-post.com encrypted", "discover.planted-films.com encrypted", "library.planted-films.com encrypted", "maps.planted-tiles.com encrypted"}; !reflect.DeepEqual(hosts, want) {
			t.Errorf("systems %q", hosts)
		}
		if intOf(k["count"]) != len(hosts) || intOf(k["not_known"]) != len(objects(k["calls_not_known"])) {
			t.Errorf("%v systems and %v calls, listed are %d and %d", k["count"], k["not_known"], len(hosts), len(objects(k["calls_not_known"])))
		}
		keys, _ := entry["keys"].([]any)
		if len(keys) != len(open) || !slices.ContainsFunc(keys, func(x any) bool { return x == open[0] }) {
			t.Errorf("the first list names %v, not encrypted are %v", keys, open)
		}
		// Row SO-28: what stays on the program's own server or machine is in no
		// list; the forms beside it are.
		var stay []string
		for _, c := range objects(k["calls_not_known"]) {
			if file, _ := c["file"].(string); strings.HasPrefix(file, "src/own/") {
				stay = append(stay, fmt.Sprintf("%s:%v", strings.TrimPrefix(file, "src/own/"), c["line"]))
			}
		}
		if want := []string{"page.ts:24", "page.ts:26", "page.ts:27", "page.ts:28", "self.ts:16", "self.ts:21", "self.ts:40"}; !reflect.DeepEqual(stay, want) {
			t.Errorf("not known in src/own: %q", stay)
		}
		paths := map[string]string{}
		for _, r := range objects(k["rows"]) {
			for _, p := range objects(r["places"]) {
				if method, path := p["method"], p["path"]; path != nil {
					paths[fmt.Sprintf("%s:%v", p["file"], p["line"])] = fmt.Sprintf("%v %v %v", r["host"], method, path)
				}
			}
		}
		for place, want := range map[string]string{
			"src/chat.ts:10":        "chat.planted-relay.com POST /bot{token}/sendMessage",
			"src/chat.ts:14":        "chat.planted-relay.com POST /translate",
			"src/chat.ts:20":        "chat.planted-relay.com <nil> /forward/{token}",
			"src/api/library.ts:10": "discover.planted-films.com GET /library/all",
			"src/api/library.ts:11": "discover.planted-films.com GET /library/{first}",
		} {
			if paths[place] != want {
				t.Errorf("%s: %q, want %q", place, paths[place], want)
			}
		}
		for _, r := range objects(kindOf(t, body, uncalledKind)["rows"]) {
			if r["file"] == "src/server.ts" && r["method"] == "POST" && r["path"] != "/mail" && r["path"] != "…/logout" {
				t.Errorf("a route without a caller: %v", r["path"])
			}
		}
		tests := kindOf(t, securityAnswer(t, opt, "?tests=true"), outsideKind)
		listed := 0
		for _, r := range objects(tests["rows"]) {
			if r["group"] == "test" {
				listed++
			}
		}
		if groups, _ := tests["groups"].(map[string]any); listed != 1 || intOf(groups["test"]) != listed {
			t.Errorf("%d systems of tests, groups %v", listed, tests["groups"])
		}
	})
}

// TestSecurityOutsideRoutes checks rows SV-12, SO-15 and SV-13: the routes that
// lead to a system, on its row and on the route's page, and the verdicts of ADR
// 0114 as the API view gives them.
func TestSecurityOutsideRoutes(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := t.TempDir()
		writeFiles(t, root, map[string]string{
			"package.json": `{"dependencies": {"express": "4.21.2"}}`,
			"src/server.ts": `import express from "express";
import { rates, health } from "./handlers";
const app = express();
app.get("/rates", rates);
app.get("/health", health);
app.listen(3000);
`,
			"src/handlers.ts": `import { load } from "./load";
export async function rates(req: any, res: any) {
  res.json(await load());
}
export function health(req: any, res: any) {
  res.json({ ok: true });
}
`,
			"src/load.ts": `export async function load() {
  return fetch("http://rates.planted-money.com/daily");
}
`,
			"web/page.ts": `export const check = () => fetch("/health");
`,
		})
		indexRoot(t, root, write)
		opt := testOptions(root, read)
		body := securityAnswer(t, opt, "")
		k := kindOf(t, body, outsideKind)
		rows := objects(k["rows"])
		if len(rows) != 1 || rows[0]["routes_known"] != true {
			t.Fatalf("systems %v", rows)
		}
		routes := objects(rows[0]["routes"])
		if len(routes) != 1 || routes[0]["path"] != "/rates" {
			t.Errorf("routes %v", routes)
		}
		u := kindOf(t, body, uncalledKind)
		known, unknown := map[string]bool{}, 0
		for _, r := range objects(u["rows"]) {
			if r["known"] == true {
				known[r["path"].(string)] = true
			} else {
				unknown++
			}
		}
		verdicts := map[string]bool{}
		for _, r := range apiRoutes(t, opt) {
			if r.Uncalled != nil && r.Uncalled.Verdict == "no_caller" {
				verdicts[textOf(r.Path)] = true
			}
		}
		if !reflect.DeepEqual(known, verdicts) || !known["/rates"] || known["/health"] || intOf(u["count"]) != len(known) || intOf(u["not_known"]) != unknown {
			t.Errorf("without a caller %v, the API view says %v; %v", known, verdicts, u)
		}
		for path, want := range map[string]int{"/rates": 1, "/health": 0} {
			i := slices.IndexFunc(apiRoutes(t, opt), func(r routeRow) bool { return textOf(r.Path) == path })
			rec := get(t, opt, http.MethodGet, "/api/v0/api/endpoint?transport=http&id="+url.QueryEscape(apiRoutes(t, opt)[i].ID), nil)
			var page struct {
				Outside []routeOutside `json:"outside_systems"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || rec.Code != http.StatusOK || len(page.Outside) != want {
				t.Errorf("the page of %s: %d %v %v", path, rec.Code, err, page.Outside)
			}
		}
	})
}

// TestSecurityOutsideRows keeps the rows of the claim contract and the tests of
// this file in step.
func TestSecurityOutsideRows(t *testing.T) {
	data, err := os.ReadFile("../../docs/contract/claims/security-overview.md")
	if err != nil {
		t.Fatal(err)
	}
	_, text, _ := strings.Cut(string(data), "## Outside systems")
	text, _, _ = strings.Cut(text, "## The answer")
	var rows []string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "| SO-") {
			rows = append(rows, strings.TrimSpace(strings.Split(line, "|")[1]))
		}
	}
	if want := []string{"SO-9", "SO-10", "SO-11", "SO-26", "SO-27", "SO-28", "SO-15"}; !reflect.DeepEqual(rows, want) {
		t.Errorf("rows %v, tested are %v", rows, want)
	}
}

// TestOutsideAddress checks single addresses for rows SO-9 and SO-10.
func TestOutsideAddress(t *testing.T) {
	for _, c := range []struct{ origin, status, host, encryption string }{
		{"https://api.planted-a.com", "unmatched", "api.planted-a.com", encrypted},
		{"wss://api.planted-a.com:8443", "unmatched", "api.planted-a.com", encrypted},
		{"ws://api.planted-a.com", "dynamic", "api.planted-a.com", notEncrypted},
		{"HTTP://API.planted-a.com", "external", "api.planted-a.com", notEncrypted},
		{"http://user:planted@api.planted-a.com", "external", "api.planted-a.com", notEncrypted},
		{"https://api.planted-a.com", "linked", "", ""},
		{"http://localhost:3000", "unmatched", "", ""},
		{"http://192.168.1.4", "unmatched", "", ""},
		{"http://backend:8000", "unplaced", "", ""},
		{"https://example.com", "unmatched", "", ""},
	} {
		host, origin, encryption, known := outsideHost(outsideAddress{Origin: c.origin, Status: c.status})
		if host != c.host || encryption != c.encryption || !known || strings.Contains(origin, "planted@") || strings.Contains(origin, "user") {
			t.Errorf("%v: %q %q %q %v", c, host, origin, encryption, known)
		}
	}
	if _, _, _, known := outsideHost(outsideAddress{Status: "dynamic"}); known {
		t.Error("an address without a host is known")
	}
}
