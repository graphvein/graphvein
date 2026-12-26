package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

// The routes of testdata/fixtures/route-services used below.
var (
	cartHealth    = "route:cart/server.js#GET%20%2Fhealth"
	cartDelete    = "route:cart/server.js#DELETE%20%2Fcart%2F%3Aid"
	userHealth    = "route:user/server.js#GET%20%2Fhealth"
	userLogin     = "route:user/server.js#POST%20%2Flogin"
	payHealth     = "route:apps/pay/server.js#GET%20%2Fhealth"
	reportsHealth = "route:reports/server.js#GET%20%2Fhealth"
	toolsHealth   = "route:tools/server.js#GET%20%2Fhealth"
)

// indexServices copies and indexes the route-services fixture.
func indexServices(t *testing.T, s store.Store) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/route-services")); err != nil {
		t.Fatal(err)
	}
	indexRoot(t, root, s)
	return root
}

func servicesConfig(environments string) string {
	return "version: 1\ntryit:\n  environments:\n" + environments
}

// TestServicesViews checks the services list, the API rows, the documents
// per service, the archive and the file filters on both backends.
func TestServicesViews(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := indexServices(t, write)
		opt := testOptions(root, read)
		body := func(path string, status int) []byte {
			t.Helper()
			rec := get(t, opt, http.MethodGet, path, nil)
			if rec.Code != status {
				t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
			}
			return rec.Body.Bytes()
		}
		var services map[string]any
		if err := json.Unmarshal(body(servicesPath+"?operations=true", 200), &services); err != nil {
			t.Fatal(err)
		}
		delete(services, "index")
		golden.Check(t, filepath.Join("testdata", "services.golden.json"), services)

		var endpoints struct {
			Services []struct {
				Key    string
				Routes int
			}
			Transports []struct {
				Endpoints []struct{ File, Service string }
			}
		}
		if err := json.Unmarshal(body("/api/v0/api/endpoints", 200), &endpoints); err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprint(endpoints.Services); got != "[{cart 3} {jobs 1} {pay 2} {user 2} {folder:legacy 4} {folder:reports 2} {folder:tools 1}]" {
			t.Errorf("services of the API list: %s", got)
		}
		for _, r := range endpoints.Transports[0].Endpoints {
			want := map[string]string{"cart/server.js": "cart", "user/server.js": "user", "apps/pay/server.js": "pay", "apps/jobs/server.js": "jobs", "reports/server.js": "folder:reports",
				"legacy/server.js": "folder:legacy", "legacy/admin/server.js": "folder:legacy", "tools/server.js": "folder:tools"}[r.File]
			if r.Service != want {
				t.Errorf("%s: service %q, want %q", r.File, r.Service, want)
			}
		}

		// Rows OG-53, OG-54: every production route is in exactly one
		// document, as an operation or in a conflict that names its place.
		z, err := zip.NewReader(bytes.NewReader(body(openapiPath+"?bundle=zip", 200)), int64(len(body(openapiPath+"?bundle=zip", 200))))
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		operations, inConflict := 0, 0
		for _, f := range z.File {
			names = append(names, f.Name)
			r, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			var doc struct {
				X struct {
					Group  string
					Counts struct {
						Operations int
						Production int `json:"production_routes"`
					}
					Conflicts []struct {
						Places []struct {
							File string
							Line int
						}
					}
				} `json:"x-graphvein"`
			}
			if err := json.NewDecoder(r).Decode(&doc); err != nil {
				t.Fatal(err)
			}
			operations += doc.X.Counts.Operations
			for _, c := range doc.X.Conflicts {
				inConflict += len(c.Places)
			}
			if (doc.X.Group == "folder") != strings.Contains(f.Name, ".folder.") {
				t.Errorf("%s has group %s", f.Name, doc.X.Group)
			}
		}
		if got := strings.Join(names, " "); got != "cart.json jobs.json pay.json user.json legacy.folder.json reports.folder.json tools.folder.json" {
			t.Errorf("archive: %s", got)
		}
		if operations != 13 || inConflict != 2 {
			t.Errorf("%d operations and %d routes in conflicts, want 13 and 2 (15 routes)", operations, inConflict)
		}
		// The documents of two services and a folder, which the web tests
		// read too.
		documents := map[string]any{}
		for _, key := range []string{"cart", "user", "folder:legacy"} {
			var doc map[string]any
			if err := json.Unmarshal(body(openapiPath+"?service="+key, 200), &doc); err != nil {
				t.Fatal(err)
			}
			doc["x-graphvein"].(map[string]any)["index"] = nil
			documents[key] = doc
		}
		golden.Check(t, filepath.Join("testdata", "service-documents.golden.json"), documents)
		one := body(openapiPath+"?service=cart&format=yaml", 200)
		if !bytes.Contains(one, []byte("title: fixture cart routes extracted by Graphvein")) && !bytes.Contains(one, []byte(" cart routes extracted by Graphvein")) {
			t.Errorf("cart's document: %.200s", one)
		}
		for path, code := range map[string]string{
			openapiPath + "?service=nope":     "unknown_service",
			openapiPath + "?service=folder:*": "bad_request",
			openapiPath + "?bundle=tar":       "bad_request",
			"/api/v0/unread?service=nope":     "unknown_service",
		} {
			if got := body(path, 400); !bytes.Contains(got, []byte(code)) {
				t.Errorf("%s: %s", path, got)
			}
		}
		// The endpoint detail names its service with the evidence.
		if got := body("/api/v0/api/endpoint?id="+url.QueryEscape(payHealth), 200); !bytes.Contains(got, []byte(`"service":{"key":"pay","id":"compose:pay@apps/pay","label":"pay","name":"pay","known":true,"folder":"apps/pay","rule":"dockerfile"`)) || !bytes.Contains(got, []byte(`"SI-V7"`)) {
			t.Errorf("pay's detail: %.600s", got)
		}
		// Couldn't read keeps only the service's files.
		var unread struct {
			Service string
			Shapes  struct{ Routes int }
			Files   struct {
				WithoutFacts struct {
					Files struct{ Items []struct{ File string } }
				} `json:"without_facts"`
			}
		}
		if err := json.Unmarshal(body("/api/v0/unread?service=cart", 200), &unread); err != nil {
			t.Fatal(err)
		}
		if unread.Service != "cart" || unread.Shapes.Routes != 3 {
			t.Errorf("unread of cart: %+v", unread)
		}
		for _, f := range unread.Files.WithoutFacts.Files.Items {
			if !strings.HasPrefix(f.File, "cart/") {
				t.Errorf("unread of cart lists %s", f.File)
			}
		}
	})
}

// TestServicesNotSplit: with fewer than two known services nothing names a
// service, and a filter is refused rather than ignored.
func TestServicesNotSplit(t *testing.T) {
	f := newTryFixture(t, "")
	if rec := f.do(http.MethodGet, servicesPath, nil); !strings.Contains(rec.Body.String(), `"several":false,"services":[],"without_routes":[]`) {
		t.Errorf("services: %s", rec.Body)
	}
	if rec := f.do(http.MethodGet, "/api/v0/api/endpoints", nil); strings.Contains(rec.Body.String(), `"service`) {
		t.Error("the API list names a service")
	}
	wantError(t, f.do(http.MethodGet, openapiPath+"?service=x", nil), 400, "unknown_service")
	wantError(t, f.do(http.MethodGet, openapiPath+"?bundle=zip", nil), 400, "unknown_service")
	wantError(t, f.do(http.MethodGet, tryItEnvironmentsPath+"?service=x", nil), 400, "unknown_service")
}

// TestTryItServiceAddress: for every pair of services, a request for a
// route of one is sent only to that service's address with only that
// service's auth, whatever the page asks (rows TI-49, TI-50, TI-52).
func TestTryItServiceAddress(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		cart, user, tools := newUpstream(t), newUpstream(t), newUpstream(t)
		t.Setenv("CART_KEY", "cart-secret")
		root := indexServices(t, write)
		f := serveTryFixture(t, root, read, servicesConfig(fmt.Sprintf(`    - name: compose
      label: local
      base_urls:
        compose:cart@cart: %s/c
        compose:user@user: %s
        "folder:tools@tools": %s
      auths:
        compose:cart@cart: {header: X-Key, env: CART_KEY}
`, cart.URL, user.URL, tools.URL)))
		f.selectEnv("repository:compose", false)
		if rec := f.do(http.MethodPost, tryItAuthPath, authRequest{Environment: "repository:compose", Value: "x"}); rec.Code != 400 || !strings.Contains(rec.Body.String(), "service_required") {
			t.Fatalf("a typed value without a service: %d %s", rec.Code, rec.Body)
		}
		if rec := f.do(http.MethodPost, tryItAuthPath, authRequest{Environment: "repository:compose", Service: "user", Header: "X-User", Value: "user-secret"}); rec.Code != 200 {
			t.Fatalf("typed value: %s", rec.Body)
		}
		get := func(route string) tryRequest {
			return tryRequest{Environment: "repository:compose", Route: route, Path: "/health", Method: "GET"}
		}
		type sent struct {
			route, service string
			up             *upstream
			uri            string
			key, user      string
		}
		for _, s := range []sent{
			{cartHealth, "cart", cart, "/c/health", "cart-secret", ""},
			{userHealth, "user", user, "/health", "", "user-secret"},
			{toolsHealth, "folder:tools", tools, "/health", "", ""},
		} {
			before := map[*upstream]int{cart: len(cart.requests()), user: len(user.requests()), tools: len(tools.requests())}
			if p := f.prepare(get(s.route)); p.Service != s.service || p.URL != s.up.URL+s.uri || p.SharedAddress {
				t.Fatalf("prepare %s: %+v", s.route, p)
			}
			if out := f.send(get(s.route)); out.Service != s.service {
				t.Fatalf("send %s: %+v", s.route, out)
			}
			for u, n := range before {
				want := n
				if u == s.up {
					want++
				}
				if len(u.requests()) != want {
					t.Fatalf("%s: a request reached another service's address", s.route)
				}
			}
			r := s.up.requests()[len(s.up.requests())-1]
			if r.uri != s.uri || r.header.Get("X-Key") != s.key || r.header.Get("X-User") != s.user {
				t.Errorf("%s got %s X-Key %q X-User %q", s.service, r.uri, r.header.Get("X-Key"), r.header.Get("X-User"))
			}
			// A free-form path starts from the route, so it stays with the
			// route's service.
			free := get(s.route)
			free.Path, free.FreeForm = "/else", true
			if p := f.prepare(free); p.Service != s.service || !strings.HasPrefix(p.URL, s.up.URL) {
				t.Errorf("free form of %s: %+v", s.route, p)
			}
		}
		// A service without an address is refused, before any network use.
		for _, route := range []string{payHealth, reportsHealth} {
			for _, path := range []string{tryItPreparePath, tryItSendPath} {
				wantError(t, f.do(http.MethodPost, path, get(route)), 400, "no_service_address")
			}
		}
		// The page cannot name a service.
		wantError(t, f.do(http.MethodPost, tryItPreparePath, `{"environment":"repository:compose","route":"`+cartHealth+`","path":"/health","method":"GET","service":"user"}`), 400, "bad_request")

		// A grant and a confirmation belong to one service.
		del := tryRequest{Environment: "repository:compose", Route: cartDelete, Path: "/cart/{id}", Method: "DELETE", PathValues: map[string]string{"id": "1"}}
		login := tryRequest{Environment: "repository:compose", Route: userLogin, Path: "/login", Method: "POST"}
		p := f.prepare(del)
		wrong := login
		wrong.Confirmation = *p.Confirmation
		wantError(t, f.do(http.MethodPost, tryItSendPath, wrong), 409, "confirmation_required")
		p = f.prepare(del)
		del.Confirmation, del.Remember = *p.Confirmation, true
		if out := f.send(del); !out.Remembered {
			t.Fatal("the grant was not kept")
		}
		del.Confirmation, del.Remember = "", false
		if p := f.prepare(del); p.ConfirmationRequired {
			t.Error("cart asks again after its grant")
		}
		if p := f.prepare(login); !p.ConfirmationRequired {
			t.Error("cart's grant applies to user")
		}
		wantError(t, f.do(http.MethodPost, tryItSendPath, login), 409, "confirmation_required")

		// The listing of one service shows that service's address and auth.
		var list environmentsResponse
		decodeStrict(t, f.do(http.MethodGet, tryItEnvironmentsPath+"?service=cart", nil), 200, &list)
		if e := list.Environments[0]; e.BaseURL != cart.URL+"/c" || e.Auth.SessionValue || !e.Remembered || !e.Selected || len(e.Addresses) != 3 || e.AddressMissing {
			t.Errorf("cart's environment: %+v", e)
		}
		decodeStrict(t, f.do(http.MethodGet, tryItEnvironmentsPath+"?service=pay", nil), 200, &list)
		if e := list.Environments[0]; e.BaseURL != "" || e.Origin != "" || !e.AddressMissing {
			t.Errorf("pay's environment: %+v", e)
		}
		if got := f.logs.String(); strings.Contains(got, "secret") || strings.Contains(got, "127.0.0.1") {
			t.Error("the log holds a secret or an address")
		}
	})
}

// TestTryItSharedAddress: an environment with one base_url in a repository
// of several services is usable, and every request that can change data
// asks each time (row TI-51).
func TestTryItSharedAddress(t *testing.T) {
	up := newUpstream(t)
	f := servicesFixture(t, envConfig(envEntry("dev", "local", up.URL)))
	f.selectEnv("repository:dev", false)
	if e := f.list("").Environments[0]; !e.SharedAddress || e.BaseURL != up.URL {
		t.Fatalf("listing: %+v", e)
	}
	health := tryRequest{Environment: "repository:dev", Route: cartHealth, Path: "/health", Method: "GET"}
	if p := f.prepare(health); p.ConfirmationRequired || !p.SharedAddress || p.Service != "cart" {
		t.Errorf("GET: %+v", p)
	}
	f.send(health)
	for range 2 {
		login := tryRequest{Environment: "repository:dev", Route: userLogin, Path: "/login", Method: "POST"}
		p := f.prepare(login)
		if !p.ConfirmationRequired || strings.Join(p.ConfirmationReasons, " ") != "method shared_address" {
			t.Fatalf("POST: %+v", p)
		}
		login.Confirmation, login.Remember = *p.Confirmation, true
		wantError(t, f.do(http.MethodPost, tryItSendPath, login), 400, "bad_request")
		login.Remember = false
		p = f.prepare(tryRequest{Environment: "repository:dev", Route: userLogin, Path: "/login", Method: "POST"})
		login.Confirmation = *p.Confirmation
		if out := f.send(login); out.Remembered {
			t.Error("a grant was given")
		}
	}
	// A typed value stays with its service at the shared address too.
	if rec := f.do(http.MethodPost, tryItAuthPath, authRequest{Environment: "repository:dev", Service: "cart", Value: "t"}); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	f.send(health)
	other := health
	other.Route = userHealth
	f.send(other)
	reqs := up.requests()
	if a, b := reqs[len(reqs)-2], reqs[len(reqs)-1]; a.header.Get("Authorization") != "t" || b.header.Get("Authorization") != "" {
		t.Error("cart's typed value was sent for user")
	}
}

func servicesFixture(t *testing.T, cfg string) *tryFixture {
	t.Helper()
	s := openTempStore(t)
	return serveTryFixture(t, indexServices(t, s), s, cfg)
}

// TestTryItServiceEdit: the guarded edit writes one service's address and
// auth and changes no other (row TI-53); the production acknowledgement
// covers the addresses listed when it was given (row TI-54).
func TestTryItServiceEdit(t *testing.T) {
	f := servicesFixture(t, "")
	edit := func(e envEditDoc) envEditResponse {
		t.Helper()
		base := f.list("").Files[0].Hash
		var out envEditResponse
		decodeStrict(t, f.do(http.MethodPost, tryItEnvironmentsPath, envEditRequest{Target: "repository", BaseHash: base, Environment: e}), 200, &out)
		if !out.Valid {
			t.Fatalf("%+v: %v", e, out.Problems)
		}
		decodeStrict(t, f.do(http.MethodPost, tryItEnvironmentsPath, envEditRequest{Target: "repository", BaseHash: base, Environment: e, Apply: true, ResultHash: out.ResultHash}), 200, &out)
		return out
	}
	refused := func(e envEditDoc, status int, code string) {
		t.Helper()
		wantError(t, f.do(http.MethodPost, tryItEnvironmentsPath, envEditRequest{Target: "repository", BaseHash: f.list("").Files[0].Hash, Environment: e}), status, code)
	}
	out := edit(envEditDoc{Name: "live", Label: "production", BaseURL: "http://127.0.0.1:8001", Service: "cart", Auth: &authEditDoc{Header: "X-Key", Env: "CART_KEY"}})
	if out.Change != "adds environment live (label production) with the address of cart, http://127.0.0.1:8001, to graphvein.yaml of fixture, with the login (X-Key from CART_KEY)" {
		t.Errorf("change: %s", out.Change)
	}
	if s := f.selectEnv("repository:live", true); !s.Acknowledged {
		t.Fatal("not acknowledged")
	}
	edit(envEditDoc{Name: "live", BaseURL: "http://127.0.0.1:8002", Service: "user"})
	if e := f.list("").Environments[0]; e.Selected || e.Acknowledged {
		t.Error("a new address kept the acknowledgement given without it")
	}
	edit(envEditDoc{Name: "live", BaseURL: "http://127.0.0.1:8009", Service: "folder:tools"})
	data, err := os.ReadFile(filepath.Join(f.root, "graphvein.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `version: 1
tryit:
  environments:
    - name: live
      label: production
      base_urls:
        compose:cart@cart: http://127.0.0.1:8001
        compose:user@user: http://127.0.0.1:8002
        folder:tools@tools: http://127.0.0.1:8009
      auths:
        compose:cart@cart:
          header: X-Key
          env: CART_KEY
` {
		t.Errorf("file:\n%s", data)
	}
	refused(envEditDoc{Name: "live", BaseURL: "http://127.0.0.1:1", Service: "nope"}, 400, "unknown_service")
	refused(envEditDoc{Name: "live", Label: "local", BaseURL: "http://127.0.0.1:1", Service: "cart"}, 409, "environment_exists")
	edit(envEditDoc{Name: "one", Label: "local", BaseURL: "http://127.0.0.1:9000"})
	refused(envEditDoc{Name: "one", BaseURL: "http://127.0.0.1:1", Service: "cart"}, 409, "environment_exists")

	// The document of cart lists its own address and the shared one.
	rec := f.do(http.MethodGet, openapiPath+"?service=cart", nil)
	var doc struct {
		Servers []struct{ URL, Description string }
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(doc.Servers); got != "[{http://127.0.0.1:8001 configured try-it environment live (production)} {http://127.0.0.1:9000 configured try-it environment one (local); one address for all services of the repository}]" {
		t.Errorf("servers: %s", got)
	}
	// Suggestions for a service are read from its own files only.
	var s suggestionsDoc
	decodeStrict(t, f.do(http.MethodGet, tryItSuggestionsPath+"?service=user", nil), 200, &s)
	for _, x := range s.Suggestions {
		if x.File != nil && *x.File != "compose.yaml" && !strings.HasPrefix(*x.File, "user/") || strings.Contains(x.URL, ":8001") {
			t.Errorf("user is offered %s from %v", x.URL, *x.File)
		}
	}
	if s.Suggestions[0].URL != "http://127.0.0.1:8002" {
		t.Errorf("first suggestion %+v", s.Suggestions[0])
	}
}

func openTempStore(t *testing.T) store.Store {
	t.Helper()
	s, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}
