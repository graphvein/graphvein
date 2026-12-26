package server

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/projectlink"
	"github.com/graphvein/graphvein/internal/store"
)

func indexAddresses(t *testing.T, s store.Store, cfg string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/service-addresses")); err != nil {
		t.Fatal(err)
	}
	for from, to := range map[string]string{"_compose.yml": "compose.yml", "web/_Dockerfile": "web/Dockerfile"} {
		if err := os.Rename(filepath.Join(root, from), filepath.Join(root, to)); err != nil {
			t.Fatal(err)
		}
	}
	if cfg != "" {
		if err := os.WriteFile(filepath.Join(root, config.File), []byte(cfg), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	indexRoot(t, root, s)
	return root
}

// linksPage is what the "Name this service" panel does.
type linksPage struct {
	t *testing.T
	f *tryFixture
}

func (p linksPage) options(folder string) nameResponse {
	p.t.Helper()
	var out nameResponse
	decodeStrict(p.t, p.f.do(http.MethodGet, serviceNamePath+"?folder="+folder, nil), 200, &out)
	return out
}

func (p linksPage) check(folder, service, address string) addressCheck {
	p.t.Helper()
	var out addressCheck
	decodeStrict(p.t, p.f.do(http.MethodPost, serviceAddressPath, addressRequest{folder, service, address}), 200, &out)
	return out
}

func (p linksPage) preview(folder, service string, addresses ...string) namePreview {
	p.t.Helper()
	var out namePreview
	req := nameRequest{Folder: folder, Service: service, Addresses: &addresses}
	if service == "" {
		req = nameRequest{Folder: folder, Action: "remove"}
	}
	decodeStrict(p.t, p.f.do(http.MethodPost, serviceNamePath, req), 200, &out)
	return out
}

func (p linksPage) save(n namePreview) configEditResponse {
	p.t.Helper()
	if n.Text == nil {
		p.t.Fatalf("refused: %s", *n.Refused)
	}
	var cfg struct{ Token string }
	if err := json.Unmarshal(p.f.do(http.MethodGet, configPath, nil).Body.Bytes(), &cfg); err != nil {
		p.t.Fatal(err)
	}
	auth := func(r *http.Request) { r.Header.Set(tokenHeader, cfg.Token) }
	var step configEditResponse
	decodeStrict(p.t, p.f.do(http.MethodPost, configPath, configEditRequest{BaseHash: n.BaseHash, Text: n.Text}, auth), 200, &step)
	decodeStrict(p.t, p.f.do(http.MethodPost, configPath, configEditRequest{BaseHash: n.BaseHash, Text: n.Text, Apply: true, ResultHash: step.ResultHash}, auth), 200, &step)
	return step
}

func callsText(list []callAt) string {
	var out []string
	for _, c := range list {
		out = append(out, fmt.Sprintf("%s %s:%d", c.Name, c.File, c.Line))
	}
	return strings.Join(out, "\n")
}

func presetsText(list []addressPreset) string {
	var out []string
	for _, a := range list {
		s := fmt.Sprintf("%s %d", a.Address, len(a.Calls))
		if a.File != nil {
			s += fmt.Sprintf(" %s:%d", *a.File, *a.Line)
		}
		out = append(out, s)
	}
	return strings.Join(out, ", ")
}

// TestServiceLinks names a service with its addresses, indexes, changes
// them and removes them, on both backends: what is offered (row RS-19), what
// each preview says and that the next index run does exactly that (row
// RS-20), and that the index is stale in between (row ST-52).
func TestServiceLinks(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := indexAddresses(t, write, "")
		p := linksPage{t, serveTryFixture(t, root, read, "")}
		links := func() []string {
			edges, err := read.EdgesOfKind(t.Context(), "fixture", "calls_route")
			if err != nil {
				t.Fatal(err)
			}
			var out []string
			for _, e := range edges {
				if e.Confidence > 0.6 {
					t.Errorf("a link above its band: %+v", e)
				}
				out = append(out, fmt.Sprintf("%s:%d", e.Evidence[0].File, e.Evidence[0].Span.StartLine)+" "+strings.SplitN(e.Target, "/", 2)[0])
			}
			slices.Sort(out)
			return out
		}
		stale := func(want string) {
			t.Helper()
			s := decodeStatus(t, get(t, p.f.opt, http.MethodGet, "/api/v0/status", nil)).Freshness
			if s.State != stateFresh || strings.Join(s.Settings.ChangedKeys, " ") != want {
				t.Errorf("freshness: %+v %+v, want changed %q", s, s.Settings, want)
			}
		}
		first := links()

		o := p.options("billing")
		// billing:8080 comes first: its calls match billing's routes. cart's
		// and the gateway's addresses, localhost and public hosts are not
		// offered.
		if got := presetsText(o.Addresses); got != "billing:8080 8, billing:9090 1, ledger.money:7000 1, ledger:7000 1, mail:8025 1" || len(o.Listed)+len(o.Answered) != 0 || o.Links != nil {
			t.Errorf("offered: %s %+v", got, o)
		}
		for _, n := range o.Presets {
			want := map[string]string{"compose:mail": "mail:8025 1 compose.yml:17", "kubernetes:money/ledger": "ledger:7000 1 k8s/ledger.yaml:1, ledger.money:7000 1 k8s/ledger.yaml:1"}[n.Value]
			if got := presetsText(n.Addresses); got != want {
				t.Errorf("%s states %q, want %q", n.Value, got, want)
			}
		}
		for typed, want := range map[string]string{
			"cart:8080":                 "cart:8080 already belongs to cart (compose.yml:14).",
			"web:80":                    "web:80 is the gateway web (compose.yml:20), which sends calls on to other services.",
			"localhost:80":              "localhost:80 already belongs to web (compose.yml:20).",
			"billing.example.com:443":   "billing.example.com:443 is an example address that no service has.",
			"mail:25":                   "The service mail listens on port 8025 (compose.yml:17), not 25.",
			"https://api.stripe.dev/v1": "api.stripe.dev:443 belongs to an outside system: no deployment file of this repository names api.stripe.dev.",
			"billing":                   "Add the port, for example billing:8080.",
			"a b":                       "Enter a host and a port, for example billing:8080.",
		} {
			c := p.check("billing", "billing", typed)
			if c.Refused == nil || *c.Refused != want {
				t.Errorf("%s: %+v", typed, c)
			}
			if n := p.preview("billing", "billing", typed); n.Refused == nil || *n.Refused != want || n.Text != nil {
				t.Errorf("preview of %s: %+v", typed, n)
			}
		}
		if c := p.check("billing", "billing", "https://pay.example-partner.dev/v2"); c.Refused != nil || c.Address != "pay.example-partner.dev:443" || len(c.Calls) != 1 || *c.Note != "Only pay.example-partner.dev:443 is kept. The path is left out. pay.example-partner.dev appears only as the value of PARTNER_URL (compose.yml:7). Keep this address only if billing answers there, not an outside system." {
			t.Errorf("a public host a deployment file names: %+v", c)
		}

		n := p.preview("billing", "billing", "billing:8080")
		if l := n.Links; l == nil || len(l.Added) != 6 || l.Confidence != 0.3 || l.Service != "billing" || callsText(l.Unlinked) != "GET / jobs/nightly.py:17\nGET /chargebacks shop/server.js:16" || len(l.Removed) != 0 {
			t.Fatalf("preview: %+v", n.Links)
		}
		if !strings.Contains(callsText(n.Links.Added), "GET /invoices/:id gate/main.go:7") && !strings.Contains(callsText(n.Links.Added), "GET /invoices/{id} gate/main.go:7") {
			t.Errorf("a call through the gateway: %s", callsText(n.Links.Added))
		}
		expect := func(n namePreview) []string {
			at := func(list []callAt) (out []string) {
				for _, c := range list {
					out = append(out, fmt.Sprintf("%s:%d ", c.File, c.Line))
				}
				return
			}
			gone := at(n.Links.Removed)
			var out []string
			for _, l := range links() {
				if !slices.ContainsFunc(gone, func(g string) bool { return strings.HasPrefix(l, g) }) {
					out = append(out, l)
				}
			}
			for _, a := range at(n.Links.Added) {
				out = append(out, a+"route:"+strings.SplitN(n.Folder, "/", 2)[0])
			}
			slices.Sort(out)
			return out
		}
		run := func(n namePreview) {
			t.Helper()
			want := expect(n)
			if !p.save(n).ReindexNeeded {
				t.Error("saving an address asks for no index run")
			}
			stale("services.folders")
			indexRoot(t, root, write)
			stale("")
			if got := links(); strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Errorf("the index run gives\n%s\nthe preview said\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		}
		stale("")
		p.save(n)
		if o := p.options("billing"); o.Links == nil || len(o.Links.Added) != 6 || strings.Join(o.Listed, " ") != "billing:8080" || presetsText(o.Addresses[:1]) != "billing:8080 8" {
			t.Errorf("before the index run: %+v", o)
		}
		if err := os.Remove(filepath.Join(root, config.File)); err != nil {
			t.Fatal(err)
		}
		n = p.preview("billing", "billing", "billing:8080")
		run(n)
		if o := p.options("billing"); o.Links != nil && len(o.Links.Added)+len(o.Links.Removed) != 0 || presetsText(o.Addresses[:1]) != "billing:8080 8" {
			t.Errorf("after the index run: %+v", o)
		}
		// "Change or remove" beside a link names the address only.
		var found nameResponse
		decodeStrict(t, p.f.do(http.MethodGet, serviceNamePath+"?address=billing:8080", nil), 200, &found)
		if found.Folder != "billing" || found.Current == nil {
			t.Errorf("by address: %+v", found)
		}
		wantError(t, p.f.do(http.MethodGet, serviceNamePath+"?address=other:1", nil), 404, "not_found")
		wantError(t, p.f.do(http.MethodGet, serviceNamePath+"?address=billing:8080&folder=billing", nil), 400, "bad_request")
		if n := p.preview("mail", "compose:mail", "billing:8080"); n.Refused == nil || *n.Refused != "billing:8080 already belongs to billing (graphvein.yaml:4)." {
			t.Errorf("an address of another entry: %+v", n)
		}
		run(p.preview("mail", "compose:mail", "mail:8025"))
		run(p.preview("ledger", "kubernetes:money/ledger", "ledger:7000", "ledger.money:7000"))
		run(p.preview("billing", "billing", "billing:8080", "pay.example-partner.dev:443"))
		// A folder of its own inside billing takes its route.
		n = p.preview("billing/admin", "admin")
		if n.Links == nil || callsText(n.Links.Removed) != "GET /admin/report jobs/nightly.py:10" {
			t.Errorf("a nested service: %+v", n.Links)
		}
		run(n)
		run(p.preview("billing/admin", ""))
		// Renaming keeps the addresses; another address loses the links.
		var kept namePreview
		decodeStrict(t, p.f.do(http.MethodPost, serviceNamePath, nameRequest{Folder: "billing", Service: "invoices"}), 200, &kept)
		if kept.Links != nil && len(kept.Links.Added)+len(kept.Links.Removed) != 0 || !strings.Contains(*kept.Text, "- billing:8080") {
			t.Errorf("renaming: %+v", kept)
		}
		n = p.preview("billing", "billing", "billing:9090")
		if len(n.Links.Removed) != 7 || len(n.Links.Added) != 1 {
			t.Errorf("another address: %+v", n.Links)
		}
		run(n)
		for _, folder := range []string{"billing", "mail", "ledger"} {
			run(p.preview(folder, ""))
		}
		if got := links(); strings.Join(got, "\n") != strings.Join(first, "\n") {
			t.Errorf("links left after removing all: %v, before %v", got, first)
		}
	})
}

// TestServiceLinksLocalhost: an address on localhost is offered with the
// calls it reaches, the preview says how many are left out and why, a call
// whose alternatives reach one route counts once, and the next index run
// does what the preview said.
func TestServiceLinksLocalhost(t *testing.T) {
	server := func(calls string) string {
		return "const express = require(\"express\"); const app = express();\napp.get(\"/list\", async (req, res) => {\n" + calls + "});\n"
	}
	local := "  await fetch(\"http://localhost:8080/users\");\n"
	root := t.TempDir()
	for name, text := range map[string]string{
		"compose.yml":         "services:\n  pay: {build: ./pay}\n  own: {build: ./own, network_mode: host, expose: [\"8080\"]}\n",
		"own/Dockerfile":      "FROM node:22\nEXPOSE 8080\n",
		"svc/user/Dockerfile": "FROM node:22\nEXPOSE 8080\n",
		"svc/user/server.js":  "const express = require(\"express\"); const app = express();\napp.get(\"/users\", (req, res) => res.json([]));\n",
		"shop/server.js": server(local + "  await fetch(req.query.x ? \"http://localhost:8080/users\" : \"http://127.0.0.1:8080/users\");\n" +
			"  await fetch(\"http://127.0.0.1:8080/none\");\n"),
		"pay/server.js": server(local),
		"own/server.js": server(local),
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := openTempStore(t)
	indexRoot(t, root, s)
	p := linksPage{t, serveTryFixture(t, root, s, "")}
	if got := presetsText(p.options("svc/user").Addresses); got != "localhost:8080 3" {
		t.Errorf("offered: %s", got)
	}
	if c := p.check("svc/user", "user", "http://127.0.0.1:8080"); c.Refused != nil || c.Address != "localhost:8080" || len(c.Calls) != 3 || *c.Note != "localhost:8080 covers 127.0.0.1 too." {
		t.Errorf("check: %+v", c)
	}
	n := p.preview("svc/user", "user", "127.0.0.1:8080")
	if l := n.Links; l == nil || callsText(l.Added) != "GET /users shop/server.js:3\nGET /users shop/server.js:4" || callsText(l.Unlinked) != "GET /none shop/server.js:5" || len(l.LeftOut) != 2 ||
		l.LeftOut[0].Reason != "container" || callsText(l.LeftOut[0].Calls) != "GET /users pay/server.js:3" || l.LeftOut[1].Reason != "own_port" || callsText(l.LeftOut[1].Calls) != "GET /users own/server.js:3" {
		t.Fatalf("preview: %+v", n.Links)
	}
	p.save(n)
	indexRoot(t, root, s)
	if edges, err := s.EdgesOfKind(t.Context(), "fixture", "calls_route"); err != nil || len(edges) != 2 {
		t.Errorf("%v %+v", err, edges)
	}
	if n = p.preview("svc/user", ""); len(n.Links.Removed) != 2 {
		t.Errorf("removing: %+v", n.Links)
	}
	// A folder named as a Compose service runs in a container.
	if n = p.preview("shop", "compose:shop"); n.Links == nil || len(n.Links.Removed) != 2 {
		t.Errorf("naming the caller's folder: %+v", n.Links)
	}
	if n = p.preview("shop", "shop", "host.docker.internal:8080"); n.Refused == nil || *n.Refused != "host.docker.internal:8080 already belongs to user (graphvein.yaml:4)." {
		t.Errorf("the same port by another name: %+v", n)
	}
}

// TestServiceLinksAnswered: an answer in "Help Graphvein read more" for a
// call's base wins over an address, and the preview and the panel say so.
func TestServiceLinksAnswered(t *testing.T) {
	s := openTempStore(t)
	root := indexAddresses(t, s, "version: 1\nclients:\n  external_bases: [BILLING_URL]\n")
	p := linksPage{t, serveTryFixture(t, root, s, "")}
	want := answeredBase{"BILLING_URL", "billing:8080", 1}
	if o := p.options("billing"); len(o.Answered) != 1 || o.Answered[0] != want || presetsText(o.Addresses[:1]) != "billing:8080 7" {
		t.Errorf("options: %+v", o)
	}
	n := p.preview("billing", "billing", "billing:8080")
	if len(n.Links.Answered) != 1 || n.Links.Answered[0] != want || len(n.Links.Added) != 5 {
		t.Errorf("preview: %+v", n.Links)
	}

	// A value that names the address itself leaves the service open: the
	// address decides, as the index run then does.
	s = openTempStore(t)
	value := "version: 1\nclients:\n  env_bases:\n    - expression: process.env.BILLING_URL\n      environments: {production: \"http://billing:8080\"}\n      use: production\n"
	root = indexAddresses(t, s, value)
	p = linksPage{t, serveTryFixture(t, root, s, "")}
	n = p.preview("billing", "billing", "billing:8080")
	if len(n.Links.Answered) != 0 || len(n.Links.Added) != 6 {
		t.Errorf("a value naming the address: %+v", n.Links)
	}
	p.save(n)
	indexRoot(t, root, s)
	if n = p.preview("billing", ""); len(n.Links.Removed) != 6 {
		t.Errorf("removing it: %+v", n.Links)
	}
}

// TestServiceLinksSecrets: a user name, a password and a token typed or
// pasted as an address are in no answer, log line, file or stored record,
// whichever way they are sent.
func TestServiceLinksSecrets(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := indexAddresses(t, write, "")
		f := serveTryFixture(t, root, read, "")
		p := linksPage{t, f}
		var answers strings.Builder
		say := func(method, path string, body any) {
			rec := f.do(method, path, body)
			answers.WriteString(rec.Body.String())
			answers.WriteString(fmt.Sprint(rec.Header()))
		}
		for _, typed := range []string{
			"http://shopuser:s3cr3tpw@billing:8080/s3cr3tpath?token=s3cr3tpw#s3cr3tpw", "shopuser:s3cr3tpw@billing:8080", "s3cr3tpw@billing", "http://shopuser:12/s3cr3tpw@billing:8080",
			"shopuser:s3cr3tpw", "https://shopuser:s3cr3tpw@cart:8080", "https://shopuser:s3cr3tpw@api.stripe.dev",
		} {
			say(http.MethodPost, serviceAddressPath, addressRequest{"billing", "billing", typed})
			say(http.MethodPost, serviceNamePath, nameRequest{Folder: "billing", Service: "billing", Addresses: &[]string{typed}})
			say(http.MethodPost, serviceAddressPath, `{"folder":"billing","address":"`+typed+`","address":"`+typed+`"}`)
			say(http.MethodPost, serviceNamePath, `{"folder":"billing","service":"billing","addresses":"`+typed+`"}`)
			say(http.MethodPost, serviceNamePath, `{"folder":"billing","service":"billing","`+typed+`":1}`)
			// Written into the file by hand: it does not load, and says so
			// without the text.
			if err := os.WriteFile(filepath.Join(root, config.File), []byte("version: 1\nservices:\n  folders:\n    - {folder: billing, service: billing, addresses: [\""+typed+"\"]}\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := config.Load(root); err == nil || strings.Contains(err.Error(), "s3cr3tpw") || strings.Contains(err.Error(), "shopuser") {
				t.Errorf("%v", err)
			}
			say(http.MethodGet, serviceNamePath+"?folder=billing", nil)
			say(http.MethodGet, "/api/v0/status", nil)
			say(http.MethodGet, servicesPath, nil)
			if err := os.Remove(filepath.Join(root, config.File)); err != nil {
				t.Fatal(err)
			}
		}
		n := p.preview("billing", "billing", "http://shopuser:s3cr3tpw@billing:8080/s3cr3tpath")
		if strings.Join(n.Notices, "|") != "Only billing:8080 is kept. The user name, password and path are left out.|The lists show and filter services once two of them own routes. Until then the name is shown here only." && !strings.HasPrefix(strings.Join(n.Notices, "|"), "Only billing:8080 is kept. The user name, password and path are left out.") {
			t.Errorf("notices: %q", n.Notices)
		}
		p.save(n)
		indexRoot(t, root, write)
		say(http.MethodGet, configPath, nil)
		dump, err := write.Dump(t.Context(), "fixture")
		if err != nil {
			t.Fatal(err)
		}
		stored, _ := json.Marshal(dump)
		runs, _ := write.Runs(t.Context(), "fixture")
		record, _ := json.Marshal(runs)
		texts := map[string]string{"an answer": answers.String(), "the log": f.logs.String(), "the store": string(stored) + string(record)}
		err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				data, _ := os.ReadFile(path)
				texts[path] = string(data)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		for where, text := range texts {
			for _, secret := range []string{"s3cr3tpw", "s3cr3tpath", "shopuser"} {
				if i := strings.Index(text, secret); i >= 0 {
					t.Errorf("%s holds %s: %s", where, secret, text[max(0, i-120):min(len(text), i+40)])
				}
			}
		}
	})
}

// TestTryItIgnoresLinkAddresses: an address that links calls to a service is
// never where a request goes (row TI-61). An address that answers is listed
// for user; nothing reaches it, and no answer of try-it differs from the one
// without it.
func TestTryItIgnoresLinkAddresses(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		decoy, cart := newUpstream(t), newUpstream(t)
		root := indexServices(t, write)
		environments := fmt.Sprintf("tryit:\n  environments:\n    - name: compose\n      label: local\n      base_urls:\n        compose:cart@cart: %s\n", cart.URL)
		address := strings.Replace(strings.TrimPrefix(decoy.URL, "http://"), "127.0.0.1", "decoy.lan", 1)
		services := func(more string) string {
			return "version: 1\nservices:\n  folders:\n    - folder: user\n      service: compose:user\n" + more
		}
		listed := "      addresses: [\"" + address + "\", \"user:8080\"]\n"
		answers := func(cfg string) string {
			f := serveTryFixture(t, root, read, cfg)
			var out strings.Builder
			for _, service := range []string{"", "?service=user", "?service=cart"} {
				var list map[string]any
				if err := json.Unmarshal(f.do(http.MethodGet, tryItEnvironmentsPath+service, nil).Body.Bytes(), &list); err != nil {
					t.Fatal(err)
				}
				delete(list, "token")
				delete(list, "files") // the hash of graphvein.yaml
				data, _ := json.Marshal(list)
				out.Write(data)
			}
			f.selectEnv("repository:compose", false)
			for _, r := range []tryRequest{
				{Environment: "repository:compose", Route: userHealth, Path: "/health", Method: "GET"},
				{Environment: "repository:compose", Route: userLogin, Path: "/login", Method: "POST"},
				{Environment: "repository:compose", Route: cartHealth, Path: "/health", Method: "GET"},
			} {
				for _, path := range []string{tryItPreparePath, tryItSendPath} {
					rec := f.do(http.MethodPost, path, r)
					fmt.Fprintf(&out, "%s %s %d ", path, r.Route, rec.Code)
					if rec.Code != 200 {
						out.WriteString(rec.Body.String())
					}
				}
			}
			out.WriteString(f.do(http.MethodGet, tryItSuggestionsPath, nil).Body.String())
			return out.String()
		}
		without, with := answers(services("      # no address\n")+environments), answers(services(listed)+environments)
		if with != without {
			t.Errorf("try-it changes with an address for calls:\n%s\n%s", without, with)
		}
		if !strings.Contains(with, "no_service_address") || strings.Contains(with, "decoy.lan") || strings.Contains(with, "user:8080") {
			t.Errorf("an address for calls is offered as a destination: %s", with)
		}
		if n := len(decoy.requests()); n != 0 {
			t.Errorf("%d requests reached the address", n)
		}
		if n := len(cart.requests()); n != 2 {
			t.Errorf("cart got %d requests, want one per configuration", n)
		}
	})
}

// TestQuestionsNamedService: a service only services.folders names is an
// answer in "Help Graphvein read more" (row HR-47).
func TestQuestionsNamedService(t *testing.T) {
	s := openTempStore(t)
	root := indexAddresses(t, s, "version: 1\nservices:\n  folders:\n    - {folder: billing, service: billing}\n    - {folder: ledger, service: \"kubernetes:money/ledger\"}\n    - {folder: a, service: twice}\n    - {folder: b, service: twice}\n")
	f := serveTryFixture(t, root, s, "")
	text := f.do(http.MethodGet, "/api/v0/questions", nil).Body.String()
	for _, want := range []string{`"named:billing"`, "Our service billing (code in billing/, named by you)", `"kubernetes:money/ledger"`} {
		if !strings.Contains(text, want) {
			t.Errorf("the questions hold no %s: %.3000s", want, text)
		}
	}
	next, err := config.SetServiceBase(nil, config.ServiceBase{Base: "BILLING_URL", Service: "named:billing"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := config.Parse(config.File, next); err != nil {
		t.Error(err)
	}
}

// TestServiceLinksProject: in a project each member has its own services
// and addresses: the panel reads and edits the chosen member only, and an
// address of one links no call of another.
func TestServiceLinksProject(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		dir := t.TempDir()
		listed := "version: 1\nservices:\n  folders:\n    - {folder: billing, service: billing, addresses: [\"billing:8080\"]}\n"
		project := config.Project{Name: "shops", Dir: dir}
		for name, cfg := range map[string]string{"first": listed, "second": ""} {
			root := filepath.Join(dir, name)
			if err := os.CopyFS(root, os.DirFS(indexAddresses(t, write, cfg))); err != nil {
				t.Fatal(err)
			}
			indexRepository(t, root, write, name)
			project.Members = append(project.Members, config.Member{Repository: name, Path: root, Checkout: true})
		}
		slices.SortFunc(project.Members, func(a, b config.Member) int { return strings.Compare(a.Repository, b.Repository) })
		if _, _, err := projectlink.Run(t.Context(), write, project, projectlink.ManifestHash(project)); err != nil {
			t.Fatal(err)
		}
		opt := projectOptions(project, read)
		options := func(name string) (out nameResponse) {
			decodeStrict(t, get(t, opt, http.MethodGet, serviceNamePath+"?repository="+name+"&folder=billing", nil), 200, &out)
			return
		}
		one, two := options("first"), options("second")
		if one.Repository != "first" || strings.Join(one.Listed, " ") != "billing:8080" || two.Repository != "second" || len(two.Listed) != 0 || two.Current != nil {
			t.Errorf("first: %+v\nsecond: %+v", one, two)
		}
		for name, want := range map[string]int{"first": 7, "second": 1} {
			edges, err := read.EdgesOfKind(t.Context(), name, "calls_route")
			if err != nil || len(edges) != want {
				t.Errorf("%s: %d links, want %d (%v)", name, len(edges), want, err)
			}
		}
		if rec := get(t, opt, http.MethodGet, serviceNamePath+"?folder=billing", nil); rec.Code != 400 {
			t.Errorf("without a member: %d %s", rec.Code, rec.Body)
		}
	})
}
