package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/routeservice"
	"github.com/graphvein/graphvein/internal/store"
)

// TestTryItServiceIdentity: an address, its auth, a grant and a typed value
// given for one service are never used for another, whatever changes which
// service has the name or the folder, and whichever routes join it (row
// TI-55). Each case gives everything there is to give, changes the
// repository, and then sends the DELETE of a route.
func TestTryItServiceIdentity(t *testing.T) {
	const app = "const express = require('express');\nconst app = express();\napp.get('/thing', (req, res) => { res.json({}); });\napp.delete('/thing', (req, res) => { res.json({}); });\napp.listen(8080);\n"
	del := func(dir string) tryRequest {
		return tryRequest{Environment: "repository:dev", Route: "route:" + strings.NewReplacer("@", "%40", ",", "%2C", "!", "%21", "#", "%23").Replace(dir) + "/things.js#DELETE%20%2Fthing", Path: "/thing", Method: "DELETE"}
	}
	declare := func(kv ...string) string {
		if len(kv) == 0 {
			return ""
		}
		out := "services:\n  folders:\n"
		for i := 0; i < len(kv); i += 2 {
			out += fmt.Sprintf("    - {folder: %q, service: %q}\n", kv[i], kv[i+1])
		}
		return out
	}
	const compose = "services:\n  cart: {build: ./cart}\n  user: {build: ./user}\n"
	// add are folders that get an application, with a manifest when it ends
	// in "+".
	type side struct {
		declared, compose string
		add               []string
	}
	for _, tc := range []struct {
		name string
		// from is where everything is given: the service key and route.
		before      side
		id, key     string
		given       string // folder whose route is sent and granted first
		after       side
		send        string // folder whose route is sent after the change
		wantKey     string
		wantAddress bool     // the address still belongs to that service
		offered     []string // services the unused address is offered for
	}{
		{"a Compose service takes the name", side{declare("legacy", "billing"), compose, nil}, "billing@legacy", "billing", "legacy",
			side{declare("legacy", "billing"), compose + "  billing: {build: ./tools}\n", nil}, "tools", "billing@tools", false, nil},
		{"the declared service keeps its own address then", side{declare("legacy", "billing"), compose, nil}, "billing@legacy", "billing", "legacy",
			side{declare("legacy", "billing"), compose + "  billing: {build: ./tools}\n", nil}, "legacy", "billing@legacy", true, nil},
		{"a declared service takes the Compose service's name", side{"", compose, nil}, "compose:cart@cart", "cart", "cart",
			side{declare("legacy", "cart"), compose, nil}, "legacy", "cart@legacy", false, nil},
		{"the declaration goes and Compose takes the name", side{declare("legacy", "billing"), compose, nil}, "billing@legacy", "billing", "legacy",
			side{"", compose + "  billing: {build: ./tools}\n", nil}, "tools", "billing", false, []string{"billing", "folder:legacy"}},
		{"the declared service is renamed", side{declare("legacy", "billing"), compose, nil}, "billing@legacy", "billing", "legacy",
			side{declare("legacy", "ledger"), compose, nil}, "legacy", "ledger", false, []string{"ledger"}},
		{"the Compose service is renamed", side{"", compose, nil}, "compose:cart@cart", "cart", "cart",
			side{"", strings.Replace(compose, "cart:", "basket:", 1), nil}, "cart", "basket", false, []string{"basket"}},
		{"the declaration moves", side{declare("legacy", "billing"), compose, nil}, "billing@legacy", "billing", "legacy",
			side{declare("tools", "billing"), compose, nil}, "tools", "billing", false, []string{"billing", "folder:legacy"}},
		{"the reference changes, not the name", side{declare("legacy", "billing"), compose, nil}, "billing@legacy", "billing", "legacy",
			side{declare("legacy", "kubernetes:prod/billing"), compose, nil}, "legacy", "billing", false, []string{"billing"}},
		{"a folder joins the service", side{"", compose, nil}, "compose:cart@cart", "cart", "cart",
			side{declare("legacy", "compose:cart"), compose, nil}, "legacy", "cart", false, []string{"cart"}},
		{"the service gains a folder", side{"", compose, nil}, "compose:cart@cart", "cart", "cart",
			side{declare("legacy", "compose:cart"), compose, nil}, "cart", "cart", false, []string{"cart"}},
		{"an unknown folder is named", side{"", compose, nil}, "folder:legacy@legacy,legacy/admin", "folder:legacy", "legacy",
			side{declare("legacy", "billing"), compose, nil}, "legacy", "billing", false, []string{"billing"}},
		{"a folder below joins an unknown folder", side{"", compose, []string{"legacy/admin+"}}, "folder:legacy@legacy", "folder:legacy", "legacy",
			side{"", compose, nil}, "legacy/admin", "folder:legacy", false, []string{"folder:legacy"}},
		{"a service below goes, its routes join", side{"", compose + "  sub: {build: ./cart/sub}\n", nil}, "compose:cart@cart!cart/sub", "cart", "cart",
			side{"", compose, nil}, "cart/sub", "cart", false, []string{"cart"}},
		{"a service leaves Compose for an unknown folder", side{"", compose + "  pay: {build: ./tools/pay}\n", nil}, "folder:tools@tools", "folder:tools", "tools",
			side{"", compose, nil}, "tools/pay", "folder:tools", false, []string{"folder:tools"}},
		{"a second service builds a folder of an unknown one", side{"", compose + "  pay: {build: ./tools/pay}\n", nil}, "folder:tools@tools", "folder:tools", "tools",
			side{"", compose + "  pay: {build: ./tools/pay}\n  worker: {build: ./tools/pay}\n", nil}, "tools/pay", "folder:tools", false, []string{"folder:tools"}},
		{"a second service builds a folder of a known one", side{"", compose + "  sub: {build: ./cart/sub}\n", nil}, "compose:cart@cart!cart/sub", "cart", "cart",
			side{"", compose + "  sub: {build: ./cart/sub}\n  sub2: {build: ./cart/sub}\n", nil}, "cart/sub", "folder:cart", false, nil},
		{"a new folder joins an unknown one", side{"", compose, nil}, "folder:tools@tools,tools/pay", "folder:tools", "tools",
			side{"", compose, []string{"tools/new"}}, "tools/new", "folder:tools", false, []string{"folder:tools"}},
		{"separators in the folder", side{declare("o@d,x!y#z", "billing"), compose, []string{"o@d,x!y#z"}}, "billing@o%40d%2Cx%21y%23z", "billing", "o@d,x!y#z",
			side{declare("o@d,x!y#z", "ledger"), compose, []string{"o@d,x!y#z"}}, "o@d,x!y#z", "ledger", false, []string{"ledger"}},
		{"separators in an unknown folder", side{"", compose, []string{"o@d,x!y#z"}}, "folder:o%40d%2Cx%21y%23z@o%40d%2Cx%21y%23z", "folder:o@d,x!y#z", "o@d,x!y#z",
			side{declare("o@d,x!y#z", "ledger"), compose, []string{"o@d,x!y#z"}}, "o@d,x!y#z", "ledger", false, []string{"ledger"}},
		{"another service extends it", side{"", compose, nil}, "compose:cart@cart", "cart", "cart",
			side{"", compose + "  cart2: {extends: {service: cart}}\n", nil}, "cart", "folder:cart", false, []string{"folder:cart"}},
		{"an unrelated service appears", side{"", compose, nil}, "compose:cart@cart", "cart", "cart",
			side{"", compose + "  other: {build: ./tools}\n", nil}, "cart", "cart", true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			backends(t, func(t *testing.T, write, read store.Store) {
				up := newUpstream(t)
				t.Setenv("GIVEN_KEY", "configured-secret")
				root := t.TempDir()
				if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/route-services")); err != nil {
					t.Fatal(err)
				}
				put := func(file, text string) {
					t.Helper()
					path := filepath.Join(root, file)
					if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				for _, dir := range []string{"cart", "cart/sub", "legacy", "legacy/admin", "tools", "tools/pay"} {
					put(dir+"/things.js", app)
				}
				tryit := fmt.Sprintf("tryit:\n  environments:\n    - name: dev\n      label: local\n      base_urls:\n        %q: %s\n      auths:\n        %q: {header: X-Key, env: GIVEN_KEY}\n", tc.id, up.URL, tc.id)
				apply := func(s side) {
					put("graphvein.yaml", "version: 1\n"+s.declared+tryit)
					put("compose.yaml", s.compose)
					_ = os.Remove(filepath.Join(root, "legacy/admin/package.json"))
					for _, dir := range s.add {
						dir, manifest := strings.CutSuffix(dir, "+")
						put(dir+"/things.js", app)
						if manifest {
							put(dir+"/package.json", "{}\n")
						}
					}
					indexRoot(t, root, write)
				}
				apply(tc.before)
				f := serveTryFixture(t, root, read, "")

				// Everything is given: selection, a grant, a typed value.
				f.selectEnv("repository:dev", false)
				first := del(tc.given)
				p := f.prepare(first)
				if p.Service != tc.key {
					t.Fatalf("before: service %s, want %s", p.Service, tc.key)
				}
				first.Confirmation, first.Remember = *p.Confirmation, true
				if unknown := strings.HasPrefix(tc.key, "folder:"); unknown {
					// Row TI-59: no grant where the service is not known.
					wantError(t, f.do(http.MethodPost, tryItSendPath, first), 400, "bad_request")
					first.Confirmation, first.Remember = *f.prepare(del(tc.given)).Confirmation, false
					f.send(first)
				} else if out := f.send(first); !out.Remembered {
					t.Fatal("no grant")
				}
				if h := up.requests()[0].header.Get("X-Key"); h != "configured-secret" {
					t.Fatalf("X-Key %q", h)
				}
				if rec := f.do(http.MethodPost, tryItAuthPath, authRequest{Environment: "repository:dev", Service: tc.key, Header: "X-Typed", Value: "typed-secret"}); rec.Code != 200 {
					t.Fatal(rec.Body)
				}
				if p := f.prepare(del(tc.given)); p.ConfirmationRequired != strings.HasPrefix(tc.key, "folder:") {
					t.Fatalf("before the change: %+v", p)
				}
				old := f.shownNow(del(tc.given))
				if old.Service != tc.id || old.BaseURL != up.URL || old.AuthSource != "session" {
					t.Fatalf("shown before the change: %+v", old)
				}

				apply(tc.after)
				sent := len(up.requests())
				req := del(tc.send)
				req.Shown = old // as the page still open would send it
				if rec := f.do(http.MethodPost, tryItSendPath, req); rec.Code == 200 {
					t.Fatalf("sent without selecting again: %s", rec.Body)
				}
				var list environmentsResponse
				decodeStrict(t, f.do(http.MethodGet, tryItEnvironmentsPath, nil), 200, &list)
				e := list.Environments[0]
				if list.Selected != nil || e.Selected {
					t.Error("the environment is still selected")
				}
				if a := e.Addresses[0]; strings.Join(a.For, " ") != strings.Join(tc.offered, " ") || tc.wantAddress && a.Service != tc.wantKey || a.ID != tc.id || a.Auth == nil || len(tc.offered) > 0 && a.Service != "" {
					t.Errorf("listed address: %+v", a)
				}
				f.selectEnv("repository:dev", false) // in another tab
				for _, method := range []string{"GET", "DELETE"} {
					for _, path := range []string{tryItPreparePath, tryItSendPath} {
						stale := req
						stale.Method, stale.Route = method, strings.Replace(req.Route, "DELETE", method, 1)
						if rec := f.do(http.MethodPost, path, stale); rec.Code == 200 {
							t.Fatalf("%s %s with what the page showed before: %s", path, method, rec.Body)
						}
					}
				}
				req.Shown = nil
				if !tc.wantAddress {
					wantError(t, f.do(http.MethodPost, tryItSendPath, req), 400, "no_service_address")
					wantError(t, f.do(http.MethodPost, tryItAuthPath, authRequest{Environment: "repository:dev", Service: tc.wantKey, Value: "x"}), 400, "no_service_address")
				} else {
					p := f.prepare(req)
					if p.Service != tc.wantKey || !p.ConfirmationRequired || p.AuthSource == nil || *p.AuthSource != "env" {
						t.Errorf("after: %+v", p)
					}
					wantError(t, f.do(http.MethodPost, tryItSendPath, req), 409, "confirmation_required")
				}
				if n := len(up.requests()); n != sent {
					t.Errorf("%d requests were sent after the change", n-sent)
				}
				// The document of the service lists no address it does not have.
				rec := f.do(http.MethodGet, openapiPath+"?service="+tc.wantKey, nil)
				if rec.Code != 200 || strings.Contains(rec.Body.String(), up.URL) != tc.wantAddress {
					t.Errorf("document: %d, address listed %t", rec.Code, !tc.wantAddress)
				}
				if len(tc.offered) == 0 {
					return
				}
				// Confirming it for one service rewrites the entry, without the
				// auth header unless that is confirmed too.
				edit := envEditRequest{Target: "repository", BaseHash: f.list("").Files[0].Hash, Environment: envEditDoc{Name: "dev", BaseURL: up.URL, Service: tc.offered[0], From: tc.id}}
				var out envEditResponse
				decodeStrict(t, f.do(http.MethodPost, tryItEnvironmentsPath, edit), 200, &out)
				if !strings.HasPrefix(out.Change, "uses the address given for "+routeservice.IdentityName(tc.id)+", "+up.URL+", for ") || !strings.HasSuffix(out.Change, ", and removes its login (X-Key from GIVEN_KEY)") {
					t.Errorf("change: %s", out.Change)
				}
				edit.Apply, edit.ResultHash = true, out.ResultHash
				decodeStrict(t, f.do(http.MethodPost, tryItEnvironmentsPath, edit), 200, &out)
				decodeStrict(t, f.do(http.MethodGet, tryItEnvironmentsPath, nil), 200, &list)
				if a := list.Environments[0].Addresses; len(a) != 1 || a[0].Service != tc.offered[0] || a[0].Auth != nil || a[0].BaseURL != up.URL {
					t.Errorf("confirmed: %+v", a)
				}
			})
		})
	}
}

// TestTryItServiceNameByHand: a bare service name in base_urls names no
// identity, so it is offered and not used (row TI-55); an entry a service
// uses cannot be taken from it.
func TestTryItServiceNameByHand(t *testing.T) {
	f := servicesFixture(t, servicesConfig("    - name: dev\n      label: local\n      base_urls:\n        cart: http://127.0.0.1:1\n        \"compose:user@user\": http://127.0.0.1:2\n"))
	a := f.list("").Environments[0].Addresses
	if a[0].Service != "" || strings.Join(a[0].For, " ") != "cart" || a[1].Service != "user" || !a[1].Listed {
		t.Errorf("%+v", a)
	}
	f.selectEnv("repository:dev", false)
	wantError(t, f.do(http.MethodPost, tryItPreparePath, tryRequest{Environment: "repository:dev", Route: cartHealth, Path: "/health", Method: "GET"}), 400, "no_service_address")
	post := func(e envEditDoc, status int, code string) {
		t.Helper()
		e.Name = "dev"
		wantError(t, f.do(http.MethodPost, tryItEnvironmentsPath, envEditRequest{Target: "repository", BaseHash: f.list("").Files[0].Hash, Environment: e}), status, code)
	}
	post(envEditDoc{Service: "cart", BaseURL: "http://127.0.0.1:2", From: "compose:user@user"}, 409, "address_in_use")
	post(envEditDoc{Service: "cart", BaseURL: "http://127.0.0.1:9", From: "cart"}, 400, "bad_request")
	post(envEditDoc{BaseURL: "http://127.0.0.1:1", From: "cart"}, 400, "bad_request")
	post(envEditDoc{Service: "user", BaseURL: "http://127.0.0.1:1", From: "cart"}, 400, "edit_refused")
}

// TestTryItServiceAuthChange: a changed address does not take the auth
// header with it unless that is confirmed, and the change line says which
// (row TI-56).
func TestTryItServiceAuthChange(t *testing.T) {
	const url, other = "http://127.0.0.1:1", "http://127.0.0.1:2"
	for _, tc := range []struct {
		name string
		edit envEditDoc
		want string
		auth *addressAuthDoc
	}{
		{"changed", envEditDoc{BaseURL: other}, ", and removes its login (X-Key from CART_KEY)", nil},
		{"changed and kept", envEditDoc{BaseURL: other, KeepAuth: true}, ", and keeps its login (X-Key from CART_KEY)", &addressAuthDoc{"X-Key", "CART_KEY"}},
		{"changed with another", envEditDoc{BaseURL: other, Auth: &authEditDoc{Header: "X-New", Env: "NEW"}}, ", with the login (X-New from NEW) instead of (X-Key from CART_KEY)", &addressAuthDoc{"X-New", "NEW"}},
		{"the same address", envEditDoc{BaseURL: url}, ", and keeps its login (X-Key from CART_KEY)", &addressAuthDoc{"X-Key", "CART_KEY"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := servicesFixture(t, servicesConfig("    - name: dev\n      label: local\n      base_urls:\n        \"compose:cart@cart\": "+url+"\n      auths:\n        \"compose:cart@cart\": {header: X-Key, env: CART_KEY}\n"))
			tc.edit.Name, tc.edit.Service = "dev", "cart"
			req := envEditRequest{Target: "repository", BaseHash: f.list("").Files[0].Hash, Environment: tc.edit}
			var out envEditResponse
			decodeStrict(t, f.do(http.MethodPost, tryItEnvironmentsPath, req), 200, &out)
			if out.Change != "sets the address of cart in environment dev (label local) to "+tc.edit.BaseURL+tc.want {
				t.Errorf("change: %s", out.Change)
			}
			req.Apply, req.ResultHash = true, out.ResultHash
			decodeStrict(t, f.do(http.MethodPost, tryItEnvironmentsPath, req), 200, &out)
			got := f.list("").Environments[0].Addresses[0].Auth
			if (got == nil) != (tc.auth == nil) || got != nil && *got != *tc.auth {
				t.Errorf("auth %+v, want %+v", got, tc.auth)
			}
		})
	}
	f := servicesFixture(t, "")
	for _, e := range []envEditDoc{{Name: "a", Label: "l", BaseURL: url, KeepAuth: true}, {Name: "a", Label: "l", BaseURL: url, Service: "cart", KeepAuth: true, Auth: &authEditDoc{Header: "X", Env: "Y"}}} {
		wantError(t, f.do(http.MethodPost, tryItEnvironmentsPath, envEditRequest{Target: "repository", BaseHash: "absent", Environment: e}), 400, "bad_request")
	}
}

// TestServiceNamingFreshness: naming a service changes no stored fact, so
// it does not make the index stale; any other change of graphvein.yaml
// does (row ST-51).
func TestServiceNamingFreshness(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := indexServices(t, write)
		opt := testOptions(root, read)
		state := func(file string) freshnessStatus {
			t.Helper()
			if err := os.WriteFile(filepath.Join(root, "graphvein.yaml"), []byte(file), 0o644); err != nil {
				t.Fatal(err)
			}
			return decodeStatus(t, get(t, opt, http.MethodGet, "/api/v0/status", nil)).Freshness
		}
		const named = "services:\n  folders:\n    - folder: legacy\n      service: billing\n"
		if s := state("version: 1\n" + named); s.State != stateFresh || *s.ChangedCount != 0 {
			t.Errorf("a first name: %+v", s)
		}
		if s := state("version: 1\n" + named + "tests:\n  include: ['x/**']\n"); s.State != stateStale || strings.Join(s.ChangedFiles, " ") != "graphvein.yaml" {
			t.Errorf("another key: %+v", s)
		}
		indexRoot(t, root, write)
		if s := state("version: 1\ntests:\n  include: ['x/**']\n"); s.State != stateFresh {
			t.Errorf("the name removed: %+v", s)
		}
		if s := state("version: 1\n"); s.State != stateStale {
			t.Errorf("a pattern removed: %+v", s)
		}
	})
}

// TestServiceDocumentsAtOnce: bundle=json holds what each service= answers
// (row OG-56), and an empty service is refused everywhere.
func TestServiceDocumentsAtOnce(t *testing.T) {
	f := servicesFixture(t, "")
	var all struct {
		Documents []struct {
			Service  string
			Document json.RawMessage
		}
	}
	if err := json.Unmarshal(f.do(http.MethodGet, openapiPath+"?bundle=json", nil).Body.Bytes(), &all); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, d := range all.Documents {
		keys = append(keys, d.Service)
		var a, b any
		if json.Unmarshal(d.Document, &a) != nil || json.Unmarshal(f.do(http.MethodGet, openapiPath+"?service="+d.Service, nil).Body.Bytes(), &b) != nil || fmt.Sprint(a) != fmt.Sprint(b) {
			t.Errorf("%s differs from its own document", d.Service)
		}
	}
	if got := strings.Join(keys, " "); got != "cart jobs pay user folder:legacy folder:reports folder:tools" {
		t.Errorf("documents: %s", got)
	}
	wantError(t, f.do(http.MethodGet, openapiPath+"?bundle=json&format=yaml", nil), 400, "bad_request")
	for _, path := range []string{openapiPath, unreadPath, tryItEnvironmentsPath, tryItSuggestionsPath} {
		wantError(t, f.do(http.MethodGet, path+"?service=", nil), 400, "bad_request")
	}
	for _, key := range []string{"gone", "folder:typo", "folder:cart"} {
		wantError(t, f.do(http.MethodGet, unreadPath+"?service="+key, nil), 400, "unknown_service")
	}
}

// TestNameableService: with fewer than two known services only a route's
// details name its owner, and only where the routes lie in several
// application folders (row RS-17).
func TestNameableService(t *testing.T) {
	detail := func(remove ...string) endpointResponse {
		s := openTempStore(t)
		root := indexServices(t, s)
		for _, p := range append(remove, "compose.yaml", "compose.dev.yaml") {
			if err := os.RemoveAll(filepath.Join(root, p)); err != nil {
				t.Fatal(err)
			}
		}
		indexRoot(t, root, s)
		opt := testOptions(root, s)
		if rec := get(t, opt, http.MethodGet, "/api/v0/api/endpoints", nil); strings.Contains(rec.Body.String(), `"service`) {
			t.Error("the list names services")
		}
		var out endpointResponse
		if err := json.Unmarshal(get(t, opt, http.MethodGet, "/api/v0/api/endpoint?id="+"route%3Acart%2Fserver.js%23GET%2520%252Fhealth", nil).Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if d := detail(); d.Service != nil || d.NameableService == nil || d.NameableService.Key != "folder:cart" {
		t.Errorf("several folders: %+v", d.NameableService)
	}
	if d := detail("user", "apps", "legacy", "reports", "tools"); d.Service != nil || d.NameableService != nil {
		t.Errorf("one folder: %+v", d.NameableService)
	}
}
