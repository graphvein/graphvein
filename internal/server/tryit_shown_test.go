package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/projectlink"
	"github.com/graphvein/graphvein/internal/store"
)

// shopApp is an application with a GET and a DELETE /thing.
const shopApp = "const express = require('express');\nconst app = express();\napp.get('/thing', (req, res) => { res.json({}); });\napp.delete('/thing', (req, res) => { res.json({}); });\napp.listen(8080);\n"

const shopCompose = "services:\n  cart: {build: ./cart}\n  user: {build: ./user}\n"

// shop is a repository of applications a test changes and indexes again.
type shop struct {
	t           *testing.T
	root        string
	write, read store.Store
	f           *tryFixture
}

func newShop(t *testing.T, write, read store.Store, files ...string) *shop {
	t.Helper()
	s := &shop{t: t, root: t.TempDir(), write: write, read: read}
	s.put(files...)
	indexRoot(t, s.root, write)
	s.f = serveTryFixture(t, s.root, read, "")
	return s
}

// put writes files (name, text); an empty text removes the file.
func (s *shop) put(files ...string) {
	s.t.Helper()
	for i := 0; i < len(files); i += 2 {
		path := filepath.Join(s.root, files[i])
		if files[i+1] == "" {
			_ = os.Remove(path)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			s.t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(files[i+1]), 0o644); err != nil {
			s.t.Fatal(err)
		}
	}
}

func thing(dir, method string) tryRequest {
	return tryRequest{Environment: "repository:dev", Route: "route:" + dir + "/app.js#" + method + "%20%2Fthing", Path: "/thing", Method: method}
}

// addresses is a graphvein.yaml with one environment dev: identity, URL,
// each with the login X-Key from the variable SHOP_KEY.
func addresses(kv ...string) string {
	urls, auths := "", ""
	for i := 0; i < len(kv); i += 2 {
		urls += fmt.Sprintf("        %q: %s\n", kv[i], kv[i+1])
		auths += fmt.Sprintf("        %q: {header: X-Key, env: SHOP_KEY}\n", kv[i])
	}
	return "version: 1\ntryit:\n  environments:\n    - name: dev\n      label: local\n      base_urls:\n" + urls + "      auths:\n" + auths
}

// TestTryItShown: the server sends exactly what the page showed, or
// nothing (row TI-57): whatever changed since, and although the
// environment was selected again elsewhere, a request that carries the old
// destination is refused, for GET too, and the refusal names the new one.
func TestTryItShown(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		t.Setenv("SHOP_KEY", "of-the-first")
		t.Setenv("OTHER_KEY", "of-the-second")
		up, other := newUpstream(t), newUpstream(t)
		file := addresses("compose:cart@cart", up.URL, "compose:user@user", other.URL)
		s := newShop(t, write, read, "cart/app.js", shopApp, "user/app.js", shopApp, "compose.yaml", shopCompose, "graphvein.yaml", file, "ca.pem", "any text\n")
		f := s.f
		for _, tc := range []struct{ name, from, to, what string }{
			{"address", up.URL + "\n", other.URL + "\n", "the address"},
			{"label", "label: local", "label: staging", "its label"},
			{"variable", "env: SHOP_KEY", "env: OTHER_KEY", "the login"},
			{"header", "header: X-Key", "header: X-Other", "the login"},
			{"prefix", "env: SHOP_KEY}", "env: SHOP_KEY, prefix: 'Bearer '}", "the login"},
			{"proxy", "      auths:\n", "      use_system_proxy: true\n      auths:\n", "the proxy setting"},
			{"pin", "      auths:\n", "      tls: {pinned_sha256: [{origin: \"" + up.URL + "\", sha256: " + strings.Repeat("ab", 32) + "}]}\n      auths:\n", "the trusted certificates"},
			{"CA file", "      auths:\n", "      tls: {ca_file: ca.pem}\n      auths:\n", "the trusted certificates"},
			{"login removed", "        \"compose:cart@cart\": {header: X-Key, env: SHOP_KEY}\n", "", "the login"},
		} {
			s.put("graphvein.yaml", file)
			f.selectEnv("repository:dev", false)
			req := thing("cart", "GET")
			req.Shown = f.shownNow(req)
			f.send(req)
			n, m := len(up.requests()), len(other.requests())
			s.put("graphvein.yaml", strings.Replace(file, tc.from, tc.to, 1))
			f.selectEnv("repository:dev", false)
			for _, path := range []string{tryItPreparePath, tryItSendPath} {
				rec := f.do(http.MethodPost, path, req)
				wantError(t, rec, 409, "destination_changed")
				if !strings.Contains(rec.Body.String(), "nothing was sent: "+tc.what+" changed") || !strings.Contains(rec.Body.String(), `"details":{"environment":"repository:dev"`) {
					t.Errorf("%s: %s", tc.name, rec.Body)
				}
			}
			if len(up.requests()) != n || len(other.requests()) != m {
				t.Fatalf("%s: a request was sent", tc.name)
			}
		}
		// Another service's pin and a limit change nothing for this one.
		s.put("graphvein.yaml", file)
		req := thing("cart", "GET")
		req.Shown = f.shownNow(req)
		s.put("graphvein.yaml", strings.Replace(file, "      auths:\n", "      limits: {timeout_seconds: 5}\n      tls: {pinned_sha256: [{origin: \""+other.URL+"\", sha256: "+strings.Repeat("ab", 32)+"}]}\n      auths:\n", 1))
		f.selectEnv("repository:dev", false)
		f.send(req)
		s.put("graphvein.yaml", file)
		f.selectEnv("repository:dev", false)
		// What the page shows of another service or environment is no
		// destination of this route.
		req.Shown = f.shownNow(thing("user", "GET"))
		wantError(t, f.do(http.MethodPost, tryItSendPath, req), 409, "destination_changed")
		// A value typed in another tab is another login.
		req.Shown = f.shownNow(req)
		f.do(http.MethodPost, tryItAuthPath, authRequest{Environment: "repository:dev", Service: "cart", Header: "X-Key", Value: "typed"})
		wantError(t, f.do(http.MethodPost, tryItSendPath, req), 409, "destination_changed")
		// Without what was shown nothing is prepared or sent, and it is the
		// listing's.
		for _, path := range []string{tryItPreparePath, tryItSendPath} {
			wantError(t, f.do(http.MethodPost, path, `{"environment":"repository:dev","route":"`+req.Route+`","path":"/thing","method":"GET"}`), 400, "bad_request")
		}
		var list environmentsResponse
		decodeStrict(t, f.do(http.MethodGet, tryItEnvironmentsPath+"?service=cart", nil), 200, &list)
		req.Shown = nil
		if d := list.Environments[0].Destination; d == nil || *d != *f.shownNow(req) || d.AuthSource != "session" {
			t.Errorf("listed %+v", d)
		}
		if d := f.list("").Environments[0].Destination; d != nil {
			t.Errorf("an environment with an address per service has the destination %+v", d)
		}
	})
}

// TestTryItShownWhole is TI-57 where the routes are not split by service
// and for a member of a project.
func TestTryItShownWhole(t *testing.T) {
	up, other := newUpstream(t), newUpstream(t)
	f := newTryFixture(t, envConfig(envEntry("local", "local", up.URL)))
	f.selectEnv("repository:local", false)
	req := getUser("repository:local", "1")
	req.Shown = f.shownNow(req)
	f.send(req)
	if err := os.WriteFile(filepath.Join(f.root, "graphvein.yaml"), []byte(envConfig(envEntry("local", "local", other.URL))), 0o644); err != nil {
		t.Fatal(err)
	}
	wantError(t, f.do(http.MethodPost, tryItSendPath, req), 409, "destination_changed")
	f.selectEnv("repository:local", false)
	wantError(t, f.do(http.MethodPost, tryItSendPath, req), 409, "destination_changed")
	if len(up.requests()) != 1 || len(other.requests()) != 0 {
		t.Fatal("sent")
	}
	// A restarted server knows neither the selection nor a typed value, and
	// says the first.
	req.Shown = nil
	f.h = NewHandler(f.opt, testHosts)
	f.token = f.list("").Token
	wantError(t, f.do(http.MethodPost, tryItSendPath, req), 409, "environment_not_selected")
}

// TestTryItProjectMembers: two members with equal service names never
// share an address, and a member's request carries what was shown for it.
func TestTryItProjectMembers(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		t.Setenv("SHOP_KEY", "of-a")
		ua, ub := newUpstream(t), newUpstream(t)
		root := t.TempDir()
		put := func(member string, files ...string) {
			(&shop{t: t, root: filepath.Join(root, member)}).put(files...)
		}
		for _, m := range []string{"a", "b"} {
			put(m, "cart/app.js", shopApp, "user/app.js", shopApp, "compose.yaml", shopCompose)
		}
		put("a", "graphvein.yaml", addresses("compose:cart@cart", ua.URL))
		put("", config.ProjectFile, "version: 1\nname: p\nmembers:\n  - {repository: a, path: a}\n  - {repository: b, path: b}\ntryit:\n  environments:\n    - name: shared\n      label: local\n      base_urls: {b: \""+ub.URL+"\"}\n")
		indexRepository(t, filepath.Join(root, "a"), write, "a")
		indexRepository(t, filepath.Join(root, "b"), write, "b")
		p, err := config.LoadProject(root)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := projectlink.Run(t.Context(), write, p, projectlink.ManifestHash(p)); err != nil {
			t.Fatal(err)
		}
		f := &tryFixture{t: t, root: root, now: fixedNow()}
		f.opt = projectOptions(p, read)
		f.h = NewHandler(f.opt, testHosts)
		f.token = f.list("a").Token
		of := func(member, env, method string) tryRequest {
			r := thing("cart", method)
			r.Repository, r.Environment = member, env
			return r
		}
		pick := func(member, env string) {
			decodeStrict(t, f.do(http.MethodPost, tryItSelectPath, selectRequest{Repository: member, Environment: env}), 200, new(selectResponse))
		}
		pick("a", "repository:dev")
		a := of("a", "repository:dev", "GET")
		a.Shown = f.shownNow(a)
		f.send(a)
		wantError(t, f.do(http.MethodPost, tryItSendPath, of("b", "repository:dev", "GET")), 400, "unknown_environment")
		// What was shown for a is no destination of b.
		pick("b", "project:shared")
		b := of("b", "project:shared", "GET")
		b.Shown = a.Shown
		wantError(t, f.do(http.MethodPost, tryItSendPath, b), 409, "destination_changed")
		// The shared address asks each time, also after a declaration.
		for range 2 {
			d := of("b", "project:shared", "DELETE")
			pr := f.prepare(d)
			if !pr.SharedAddress || strings.Join(pr.ConfirmationReasons, " ") != "method shared_address" {
				t.Errorf("%+v", pr)
			}
			d.Confirmation, d.Remember = *pr.Confirmation, true
			wantError(t, f.do(http.MethodPost, tryItSendPath, d), 400, "bad_request")
			put("b", "graphvein.yaml", "version: 1\nservices:\n  folders:\n    - {folder: other, service: x}\n")
			pick("b", "project:shared")
		}
		put("b", "graphvein.yaml", "version: 1\nbogus: 1\n")
		// A member file that does not load refuses every request.
		wantError(t, f.do(http.MethodPost, tryItSendPath, of("b", "project:shared", "GET")), 409, "invalid_manifest")
		wantError(t, f.do(http.MethodPost, tryItSendPath, a), 409, "invalid_manifest")
		if len(ua.requests()) != 1 || len(ub.requests()) != 0 {
			t.Errorf("a received %d, b %d", len(ua.requests()), len(ub.requests()))
		}
	})
}

// TestTryItGrantRoutes: "don't ask again" is for the operations that
// existed; one added later to the service (or to a repository that is not
// split) asks once (row TI-60). An owner whose service is not known has no
// grant (row TI-59).
func TestTryItGrantRoutes(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		t.Setenv("SHOP_KEY", "k")
		up := newUpstream(t)
		s := newShop(t, write, read, "cart/app.js", shopApp, "user/app.js", shopApp, "lib/app.js", shopApp, "compose.yaml", shopCompose, "graphvein.yaml", addresses("compose:cart@cart", up.URL, "folder:lib@lib", up.URL))
		f := s.f
		f.selectEnv("repository:dev", false)
		lib := thing("lib", "DELETE")
		if p := f.prepare(lib); strings.Join(p.ConfirmationReasons, " ") != "method unknown_service" {
			t.Errorf("unknown service: %v", p.ConfirmationReasons)
		}
		grant := func(r tryRequest) {
			t.Helper()
			r.Confirmation, r.Remember = *f.prepare(r).Confirmation, true
			if !f.send(r).Remembered {
				t.Fatal("no grant")
			}
		}
		asks := func(r tryRequest, want string) {
			t.Helper()
			if p := f.prepare(r); strings.Join(p.ConfirmationReasons, " ") != want || p.ConfirmationRequired != (want != "") {
				t.Errorf("%s asks for %q, want %q", r.Route, strings.Join(p.ConfirmationReasons, " "), want)
			}
			if want != "" {
				wantError(t, f.do(http.MethodPost, tryItSendPath, r), 409, "confirmation_required")
			}
		}
		old, added := thing("cart", "DELETE"), thing("cart/v2", "DELETE")
		grant(old)
		asks(old, "")
		s.put("cart/v2/app.js", shopApp)
		indexRoot(t, s.root, write)
		asks(old, "")
		asks(added, "method new_route")
		// Its GET changes no data: sent as before.
		f.send(thing("cart/v2", "GET"))
		// Confirmed without a new grant it asks the next time too; with one
		// the grant covers it.
		once := added
		once.Confirmation = *f.prepare(added).Confirmation
		f.send(once)
		asks(added, "method new_route")
		grant(added)
		asks(added, "")
		asks(old, "")
	})
	up := newUpstream(t)
	s0 := openTempStore(t)
	s := newShop(t, s0, s0, "app.js", shopApp, "graphvein.yaml", envConfig(envEntry("dev", "local", up.URL)))
	s.f.selectEnv("repository:dev", false)
	r := tryRequest{Environment: "repository:dev", Route: "route:app.js#DELETE%20%2Fthing", Path: "/thing", Method: "DELETE"}
	r.Confirmation, r.Remember = *s.f.prepare(r).Confirmation, true
	s.f.send(r)
	s.put("later.js", shopApp)
	indexRoot(t, s.root, s0)
	r.Route, r.Confirmation, r.Remember = "route:later.js#DELETE%20%2Fthing", "", false
	if p := s.f.prepare(r); strings.Join(p.ConfirmationReasons, " ") != "method new_route" {
		t.Errorf("a later route of a repository that is not split: %+v", p.ConfirmationReasons)
	}
}

// racingStore runs hook before its at-th read.
type racingStore struct {
	store.Store
	mu    sync.Mutex
	reads int
	at    int
	hook  func()
}

func (r *racingStore) step() {
	r.mu.Lock()
	r.reads++
	now := r.reads == r.at
	r.mu.Unlock()
	if now {
		r.hook()
	}
}

func (r *racingStore) Runs(ctx context.Context, repo string) ([]store.Run, error) {
	r.step()
	return r.Store.Runs(ctx, repo)
}

func (r *racingStore) Nodes(ctx context.Context, repo string, q store.Query) ([]contract.Node, error) {
	r.step()
	return r.Store.Nodes(ctx, repo, q)
}

func (r *racingStore) FileHashes(ctx context.Context, repo string) (map[string]string, error) {
	r.step()
	return r.Store.FileHashes(ctx, repo)
}

func (r *racingStore) NodesByIdentity(ctx context.Context, repo string, ids []string) ([]contract.Node, error) {
	r.step()
	return r.Store.NodesByIdentity(ctx, repo, ids)
}

// TestTryItIndexDuringSend: an index run that commits at any point of a
// send never gives a request another destination than the one shown.
func TestTryItIndexDuringSend(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		t.Setenv("SHOP_KEY", "k")
		cart, sub := newUpstream(t), newUpstream(t)
		with := shopCompose + "  sub: {build: ./cart/sub}\n"
		race := &racingStore{Store: read}
		s := newShop(t, write, race, "cart/app.js", shopApp, "user/app.js", shopApp, "cart/sub/app.js", shopApp, "compose.yaml", with,
			"graphvein.yaml", addresses("compose:cart@cart", cart.URL, "compose:cart@cart!cart/sub", cart.URL, "compose:sub@cart/sub", sub.URL))
		sent := 0
		for at := 1; at <= 9; at++ {
			s.put("compose.yaml", with)
			indexRoot(t, s.root, write)
			s.f.selectEnv("repository:dev", false)
			req := thing("cart/sub", "GET")
			req.Shown = s.f.shownNow(req)
			if req.Shown.BaseURL != sub.URL {
				t.Fatalf("shown %+v", req.Shown)
			}
			fired := false
			race.mu.Lock()
			race.reads, race.at, race.hook = 0, at, func() {
				fired = true
				// sub leaves Compose: its routes are cart's now.
				s.put("compose.yaml", shopCompose)
				indexRoot(t, s.root, write)
			}
			race.mu.Unlock()
			rec := s.f.do(http.MethodPost, tryItSendPath, req)
			race.mu.Lock()
			race.at = 0
			race.mu.Unlock()
			if rec.Code == 200 {
				sent++
			} else if rec.Code != 409 && rec.Code != 400 {
				t.Errorf("read %d: %d %s", at, rec.Code, rec.Body)
			}
			if len(sub.requests()) != sent || len(cart.requests()) != 0 {
				t.Fatalf("read %d (index run %t): %d answers, sub received %d, cart %d", at, fired, sent, len(sub.requests()), len(cart.requests()))
			}
			if at == 1 && !fired {
				t.Fatal("the hook never ran")
			}
		}
	})
}

// TestTryItServiceRedirect: a redirect of one service to another's address
// is not followed and not offered in the first one's environment.
func TestTryItServiceRedirect(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		t.Setenv("SHOP_KEY", "k")
		cart, user := newUpstream(t), newUpstream(t)
		cart.reply = func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, user.URL+"/thing", http.StatusFound) }
		s := newShop(t, write, read, "cart/app.js", shopApp, "user/app.js", shopApp, "compose.yaml", shopCompose, "graphvein.yaml", addresses("compose:cart@cart", cart.URL, "compose:user@user", user.URL))
		s.f.selectEnv("repository:dev", false)
		out := s.f.send(thing("cart", "GET"))
		if out.RedirectFollow == nil || out.RedirectFollow.Environment != nil || out.RedirectFollow.SuggestedEnvironment == nil || len(user.requests()) != 0 {
			t.Errorf("%+v, user received %d", out.RedirectFollow, len(user.requests()))
		}
	})
}

// TestTryItComposeProfiles: a service in a profile is the same service, and
// a profile change moves no request.
func TestTryItComposeProfiles(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		t.Setenv("SHOP_KEY", "k")
		cart, user := newUpstream(t), newUpstream(t)
		s := newShop(t, write, read, "cart/app.js", shopApp, "user/app.js", shopApp, "compose.yaml", shopCompose, "graphvein.yaml", addresses("compose:cart@cart", cart.URL, "compose:user@user", user.URL))
		s.f.selectEnv("repository:dev", false)
		req := thing("cart", "GET")
		req.Shown = s.f.shownNow(req)
		s.f.send(req)
		// Two services of one folder, each in a profile: no single service.
		s.put("compose.yaml", "services:\n  cart: {build: ./cart, profiles: [a]}\n  user: {build: ./user}\n")
		indexRoot(t, s.root, write)
		s.f.send(req)
		s.put("compose.yaml", "services:\n  cart: {build: ./cart, profiles: [a]}\n  cart-b: {build: ./cart, profiles: [b]}\n  user: {build: ./user}\n  tools: {build: ./tools}\n")
		indexRoot(t, s.root, write)
		s.f.selectEnv("repository:dev", false)
		if rec := s.f.do(http.MethodPost, tryItSendPath, req); rec.Code == 200 {
			t.Errorf("sent for a folder of two services: %s", rec.Body)
		}
		if len(cart.requests()) != 2 || len(user.requests()) != 0 {
			t.Errorf("cart received %d, user %d", len(cart.requests()), len(user.requests()))
		}
	})
}

// TestTryItMovedLogin: a login moved with a confirmed address is sent with
// that service's requests only.
func TestTryItMovedLogin(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		t.Setenv("SHOP_KEY", "secret")
		cart, user := newUpstream(t), newUpstream(t)
		s := newShop(t, write, read, "cart/app.js", shopApp, "user/app.js", shopApp, "compose.yaml", shopCompose,
			"graphvein.yaml", strings.Replace(addresses("compose:basket@cart", cart.URL, "compose:user@user", user.URL), "        \"compose:user@user\": {header: X-Key, env: SHOP_KEY}\n", "", 1))
		edit := envEditRequest{Target: "repository", BaseHash: s.f.list("").Files[0].Hash, Environment: envEditDoc{Name: "dev", Service: "cart", BaseURL: cart.URL, From: "compose:basket@cart", KeepAuth: true}}
		var out envEditResponse
		decodeStrict(t, s.f.do(http.MethodPost, tryItEnvironmentsPath, edit), 200, &out)
		if out.Change != "uses the address given for basket, "+cart.URL+", for cart in environment dev (label local), and moves its login (X-Key from SHOP_KEY) to cart" {
			t.Errorf("change: %s", out.Change)
		}
		edit.Apply, edit.ResultHash = true, out.ResultHash
		decodeStrict(t, s.f.do(http.MethodPost, tryItEnvironmentsPath, edit), 200, &out)
		s.f.selectEnv("repository:dev", false)
		s.f.send(thing("cart", "GET"))
		s.f.send(thing("user", "GET"))
		if a, b := cart.requests(), user.requests(); len(a) != 1 || len(b) != 1 || a[0].header.Get("X-Key") != "secret" || b[0].header.Get("X-Key") != "" {
			t.Errorf("cart %+v, user %+v", a, b)
		}
	})
}

// TestTryItPinnedAddressChange: a changed address takes the old origin's
// certificate pins out of the file and says so; a pin another service still
// needs stays (row TI-56).
func TestTryItPinnedAddressChange(t *testing.T) {
	pin := strings.Repeat("ab", 32)
	file := "version: 1\ntryit:\n  environments:\n    - name: dev\n      label: local\n      base_urls:\n        compose:cart@cart: https://127.0.0.1:1\n        compose:user@user: https://127.0.0.1:2\n      tls:\n        pinned_sha256:\n          - {origin: \"https://127.0.0.1:1\", sha256: " + pin + "}\n          - {origin: \"https://127.0.0.1:2\", sha256: " + pin + "}\n"
	f := servicesFixture(t, file)
	change := func(service, url string) envEditResponse {
		t.Helper()
		req := envEditRequest{Target: "repository", BaseHash: f.list("").Files[0].Hash, Environment: envEditDoc{Name: "dev", Service: service, BaseURL: url}}
		var out envEditResponse
		decodeStrict(t, f.do(http.MethodPost, tryItEnvironmentsPath, req), 200, &out)
		if !out.Valid {
			t.Fatalf("invalid: %v", out.Problems)
		}
		req.Apply, req.ResultHash = true, out.ResultHash
		decodeStrict(t, f.do(http.MethodPost, tryItEnvironmentsPath, req), 200, &out)
		return out
	}
	if c := change("cart", "https://127.0.0.1:3").Change; !strings.HasSuffix(c, "to https://127.0.0.1:3, and removes the pinned certificate of https://127.0.0.1:1") {
		t.Errorf("change: %s", c)
	}
	if p := f.list("").Environments[0].Options.TLS.Pins; len(p) != 1 || *p[0].Origin != "https://127.0.0.1:2" {
		t.Errorf("pins %+v", p)
	}
	change("user", "https://127.0.0.1:3")
	if f.list("").Environments[0].Options.TLS != nil {
		t.Error("an empty tls section stays")
	}
}

// TestSymlinkedConfig: a graphvein.yaml that is a symbolic link is read, and
// every edit of it is refused with the reason; the link and its target stay
// (row TI-30).
func TestSymlinkedConfig(t *testing.T) {
	f := servicesFixture(t, "")
	outside, link := filepath.Join(t.TempDir(), "shared.yaml"), filepath.Join(f.root, "graphvein.yaml")
	if err := os.WriteFile(outside, []byte("version: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Skip("no symbolic links here:", err)
	}
	hash := f.list("").Files[0].Hash
	text := "version: 1\nide: zed\n"
	var cfg struct{ Token string }
	if err := json.Unmarshal(f.do(http.MethodGet, configPath, nil).Body.Bytes(), &cfg); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path string
		body any
	}{
		{tryItEnvironmentsPath, envEditRequest{Target: "repository", BaseHash: hash, Environment: envEditDoc{Name: "x", Label: "l", BaseURL: "http://127.0.0.1:1"}}},
		{tryItEnvironmentsPath, envEditRequest{Target: "repository", BaseHash: hash, Options: &optionsEditDoc{Name: "x"}}},
		{configPath, configEditRequest{BaseHash: hash, Text: &text}},
	} {
		rec := f.do(http.MethodPost, tc.path, tc.body, func(r *http.Request) {
			if tc.path == configPath {
				r.Header.Set(tokenHeader, cfg.Token)
			}
		})
		wantError(t, rec, 409, "symlinked_file")
		if !strings.Contains(rec.Body.String(), "graphvein.yaml is a link to another file. Edit that file directly, or replace the link with a real file.") {
			t.Error(rec.Body)
		}
	}
	var p namePreview
	decodeStrict(t, f.do(http.MethodPost, serviceNamePath, nameRequest{Folder: "legacy", Service: "billing"}), 200, &p)
	if p.Refused == nil || !strings.Contains(*p.Refused, "is a link to another file") {
		t.Errorf("naming: %+v", p)
	}
	fi, err := os.Lstat(link)
	data, rerr := os.ReadFile(outside)
	if err != nil || rerr != nil || fi.Mode()&os.ModeSymlink == 0 || string(data) != "version: 1\n" {
		t.Errorf("the link or its target changed: %v %q", fi.Mode(), data)
	}
}

// TestTryItNamedService: a folder the user names is a known service, with
// its own address and "don't ask again" (rows TI-59, TI-60). Naming it,
// renaming it and removing the name each make another identity: the address
// is offered for confirmation, and the grant starts empty.
func TestTryItNamedService(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		t.Setenv("SHOP_KEY", "secret")
		up := newUpstream(t)
		s := newShop(t, write, read, "cart/app.js", shopApp, "user/app.js", shopApp, "lib/app.js", shopApp, "compose.yaml", shopCompose, "graphvein.yaml", addresses("folder:lib@lib", up.URL))
		f := s.f
		del := thing("lib", "DELETE")
		reasons := func(r tryRequest, want string) {
			t.Helper()
			if p := f.prepare(r); strings.Join(p.ConfirmationReasons, " ") != want || p.ConfirmationRequired != (want != "") {
				t.Errorf("%s asks for %q, want %q", r.Route, strings.Join(p.ConfirmationReasons, " "), want)
			}
		}
		remember := func(r tryRequest) tryRequest {
			t.Helper()
			r.Confirmation, r.Remember = *f.prepare(r).Confirmation, true
			return r
		}
		// name declares (or with "" removes) the service of lib through the
		// page's own edit, and checks what ends with it.
		name := func(service string) {
			t.Helper()
			old := del
			old.Shown = f.shownNow(del)
			sent := len(up.requests())
			q := nameRequest{Folder: "lib", Service: service}
			if service == "" {
				q.Action = "remove"
			}
			var p namePreview
			decodeStrict(t, f.do(http.MethodPost, serviceNamePath, q), 200, &p)
			if p.Text == nil || p.Moves == 0 || len(p.Notices) != 1 || !strings.HasPrefix(p.Notices[0], "Try it: the address of ") {
				t.Fatalf("preview: %+v", p)
			}
			var cfg struct{ Token string }
			if err := json.Unmarshal(f.do(http.MethodGet, configPath, nil).Body.Bytes(), &cfg); err != nil {
				t.Fatal(err)
			}
			auth := func(r *http.Request) { r.Header.Set(tokenHeader, cfg.Token) }
			var step configEditResponse
			decodeStrict(t, f.do(http.MethodPost, configPath, configEditRequest{BaseHash: p.BaseHash, Text: p.Text}, auth), 200, &step)
			decodeStrict(t, f.do(http.MethodPost, configPath, configEditRequest{BaseHash: p.BaseHash, Text: p.Text, Apply: true, ResultHash: step.ResultHash}, auth), 200, &step)
			if f.list("").Selected != nil {
				t.Error("the environment is still selected")
			}
			f.selectEnv("repository:dev", false)
			for _, r := range []tryRequest{old, del} {
				if rec := f.do(http.MethodPost, tryItSendPath, r); rec.Code == 200 {
					t.Errorf("sent before the address was confirmed: %s", rec.Body)
				}
			}
			if len(up.requests()) != sent {
				t.Fatal("a request was sent")
			}
		}
		// confirm gives the offered address to the service, with its login.
		confirm := func(key, id string) {
			t.Helper()
			a := f.list("").Environments[0].Addresses
			if len(a) != 1 || a[0].Service != "" || strings.Join(a[0].For, " ") != key {
				t.Fatalf("offered: %+v, want for %s", a, key)
			}
			req := envEditRequest{Target: "repository", BaseHash: f.list("").Files[0].Hash, Environment: envEditDoc{Name: "dev", Service: key, BaseURL: up.URL, From: a[0].ID, KeepAuth: true}}
			var out envEditResponse
			decodeStrict(t, f.do(http.MethodPost, tryItEnvironmentsPath, req), 200, &out)
			req.Apply, req.ResultHash = true, out.ResultHash
			decodeStrict(t, f.do(http.MethodPost, tryItEnvironmentsPath, req), 200, &out)
			if a := f.list("").Environments[0].Addresses[0]; a.ID != id || a.Service != key {
				t.Fatalf("confirmed: %+v, want %s", a, id)
			}
			f.selectEnv("repository:dev", false)
		}

		f.selectEnv("repository:dev", false)
		reasons(del, "method unknown_service")
		wantError(t, f.do(http.MethodPost, tryItSendPath, remember(del)), 400, "bad_request")

		name("library")
		confirm("library", "library@lib")
		reasons(del, "method")
		if !f.send(remember(del)).Remembered {
			t.Fatal("no grant for a named service")
		}
		reasons(del, "")
		s.put("lib/later.js", shopApp)
		indexRoot(t, s.root, write)
		reasons(del, "")
		later := del
		later.Route = "route:lib/later.js#DELETE%20%2Fthing"
		reasons(later, "method new_route")

		name("books")
		confirm("books", "books@lib")
		reasons(del, "method")
		f.send(remember(del))
		reasons(del, "")
		reasons(later, "")

		name("")
		confirm("folder:lib", "folder:lib@lib")
		reasons(del, "method unknown_service")
		wantError(t, f.do(http.MethodPost, tryItSendPath, remember(del)), 400, "bad_request")
		if h := up.requests(); len(h) != 2 || h[0].header.Get("X-Key") != "secret" {
			t.Errorf("received %+v", h)
		}
	})
}

// TestTryItGrantDuringIndex: an index run that adds an operation while a
// grant is given never gets it covered: no grant is given and nothing is
// sent, or the grant is for the operations before the run (row TI-60).
func TestTryItGrantDuringIndex(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		t.Setenv("SHOP_KEY", "k")
		up := newUpstream(t)
		race := &racingStore{Store: read}
		s := newShop(t, write, race, "cart/app.js", shopApp, "user/app.js", shopApp, "compose.yaml", shopCompose, "graphvein.yaml", addresses("compose:cart@cart", up.URL))
		refused := 0
		for at := 1; at <= 10; at++ {
			later := fmt.Sprintf("cart/v%d", at)
			s.f.selectEnv("", false)
			s.f.selectEnv("repository:dev", false)
			req := thing("cart", "DELETE")
			req.Shown = s.f.shownNow(req)
			req.Confirmation, req.Remember = *s.f.prepare(req).Confirmation, true
			before := len(up.requests())
			race.mu.Lock()
			race.reads, race.at, race.hook = 0, at, func() {
				s.put(later+"/app.js", shopApp)
				indexRoot(t, s.root, write)
			}
			race.mu.Unlock()
			rec := s.f.do(http.MethodPost, tryItSendPath, req)
			race.mu.Lock()
			fired := race.reads >= at
			race.at = 0
			race.mu.Unlock()
			if rec.Code != 200 {
				refused++
				wantError(t, rec, 409, "index_changed")
				if len(up.requests()) != before {
					t.Fatalf("read %d: refused and sent", at)
				}
			}
			if !fired {
				continue
			}
			// Before the first read the whole request is of the new run.
			if p := s.f.prepare(thing(later, "DELETE")); !p.ConfirmationRequired && at > 1 {
				t.Errorf("read %d (answer %d): the new operation is covered by the grant", at, rec.Code)
			}
		}
		if refused == 0 {
			t.Error("no run was noticed")
		}
	})
}

// TestTryItAcknowledgedAddresses: a production acknowledgement covers the
// addresses the warning showed and no other (row TI-54).
func TestTryItAcknowledgedAddresses(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		live := func(cart, user string) string {
			return strings.Replace(addresses("compose:cart@cart", cart, "compose:user@user", user), "label: local", "label: production", 1)
		}
		s := newShop(t, write, read, "cart/app.js", shopApp, "user/app.js", shopApp, "compose.yaml", shopCompose, "graphvein.yaml", live("http://127.0.0.1:1", "http://127.0.0.1:2"))
		shown := s.f.listed("", "repository:dev")
		req := selectRequest{Environment: "repository:dev", AcknowledgeProduction: true}
		wantError(t, s.f.do(http.MethodPost, tryItSelectPath, req), 400, "bad_request")
		s.put("graphvein.yaml", live("http://127.0.0.1:1", "http://127.0.0.1:3"))
		req.Listed = shown
		wantError(t, s.f.do(http.MethodPost, tryItSelectPath, req), 409, "destination_changed")
		if e := s.f.list("").Environments[0]; e.Selected || e.Acknowledged {
			t.Errorf("selected %t, acknowledged %t", e.Selected, e.Acknowledged)
		}
		if out := s.f.selectEnv("repository:dev", true); !out.Acknowledged {
			t.Error("the addresses shown now are not acknowledged")
		}
	})
}

// TestReadOnlyConfig: a graphvein.yaml its owner may not write is refused
// and keeps its mode (row TI-30).
func TestReadOnlyConfig(t *testing.T) {
	f := servicesFixture(t, "version: 1\n")
	path := filepath.Join(f.root, "graphvein.yaml")
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
	rec := f.do(http.MethodPost, tryItEnvironmentsPath, envEditRequest{Target: "repository", BaseHash: f.list("").Files[0].Hash, Environment: envEditDoc{Name: "x", Label: "l", BaseURL: "http://127.0.0.1:1"}})
	wantError(t, rec, 409, "read_only_file")
	if !strings.Contains(rec.Body.String(), "graphvein.yaml is read-only. Make it writable, then save again.") {
		t.Error(rec.Body)
	}
	fi, err := os.Stat(path)
	if data, rerr := os.ReadFile(path); err != nil || rerr != nil || fi.Mode().Perm()&0o222 != 0 || string(data) != "version: 1\n" {
		t.Errorf("the file changed: %v %q", fi.Mode(), data)
	}
}
