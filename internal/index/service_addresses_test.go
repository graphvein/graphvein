package index_test

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/golden"
)

// addressesConfig names the services of the service-addresses fixture with
// their addresses.
const addressesConfig = `version: 1
services:
  folders:
    - folder: billing
      service: billing
      addresses: ["billing:8080", "pay.example-partner.dev:443"]
    - folder: ledger
      service: kubernetes:money/ledger
      addresses: ["ledger:7000", "ledger.money:7000"]
    - folder: mail
      service: compose:mail
      addresses: ["mail:8025"]
`

func addressesFixture(t *testing.T, yaml string) string {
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
	if yaml != "" {
		if err := os.WriteFile(filepath.Join(root, config.File), []byte(yaml), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// addressCall is what an address decides of one call.
type addressCall struct {
	Call, Status, Row, Reason, Address string `json:",omitempty"`
	AddressPath                        string `json:",omitempty"`
	Assumptions                        []string
	Route                              string  `json:",omitempty"`
	Confidence                         float64 `json:",omitempty"`
}

func addressCalls(t *testing.T, root string) ([]addressCall, []contract.Diagnostic) {
	t.Helper()
	s := open(t)
	opt := options(t)
	data, _, _ := emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	links := map[string]contract.Edge{}
	for _, e := range snapshot.Edges {
		if e.Kind == "calls_route" {
			links[e.Source] = e
		}
	}
	var out []addressCall
	for _, n := range snapshot.Nodes {
		if n.Kind != "client_call" {
			continue
		}
		text := func(m map[string]any, k string) string { v, _ := m[k].(string); return v }
		si, _ := n.Attributes["service_identity"].(map[string]any)
		c := addressCall{Call: n.File + " " + n.Name, Status: text(n.Attributes, "status"), Row: text(si, "row"), Reason: text(si, "reason"), Address: text(si, "address"),
			AddressPath: text(si, "address_path"), Route: links[n.Identity].Target, Confidence: links[n.Identity].Confidence}
		texts, _ := si["assumption_texts"].([]any)
		for _, v := range texts {
			c.Assumptions = append(c.Assumptions, v.(string))
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Call < out[j].Call })
	if again, _, writes := emit(t, root, s, opt); string(again) != string(data) || writes.Nodes+writes.Edges+writes.Deleted != 0 {
		t.Error("a second run differs")
	}
	var diagnostics []contract.Diagnostic
	for _, d := range snapshot.Diagnostics {
		if d.Code == identity.AddressNotUsedCode {
			diagnostics = append(diagnostics, d)
		}
	}
	return out, diagnostics
}

// TestServiceAddresses indexes the service-addresses fixture without and
// with addresses (row SI-D5): calls of every language, of a Compose value, a
// default, a gateway's upstream and a public host a deployment file names
// link by host and port, each naming the address; another port, another
// host, localhost, a service with a build folder and a public host nothing
// names stay as they were.
func TestServiceAddresses(t *testing.T) {
	before, none := addressCalls(t, addressesFixture(t, ""))
	named, _ := addressCalls(t, addressesFixture(t, strings.Join(slices.DeleteFunc(strings.Split(addressesConfig, "\n"), func(l string) bool { return strings.Contains(l, "addresses:") }), "\n")))
	after, problems := addressCalls(t, addressesFixture(t, addressesConfig))
	golden.Check(t, "../../testdata/fixtures/service-addresses.golden.json", map[string]any{"without": before, "with": after})
	if len(none)+len(problems) != 0 {
		t.Errorf("diagnostics: %+v %+v", none, problems)
	}
	for i, c := range before {
		if n := named[i]; n.Status != c.Status || n.Route != c.Route {
			t.Errorf("a name without an address changes %s: %+v", c.Call, n)
		}
		a := after[i]
		if a.Address != "" && c.Address != "" && a.Address != c.Address {
			t.Errorf("%s: the address changes from %s to %s", c.Call, c.Address, a.Address)
		}
		if c.Route != "" && a.Route != c.Route {
			t.Errorf("%s: a link the files prove changes: %s, %s", c.Call, c.Route, a.Route)
		}
		if a.Route != "" && a.Route != c.Route && (a.Confidence != map[bool]float64{true: 0.6, false: 0.3}[len(a.Assumptions) == 1] || !strings.Contains(strings.Join(a.Assumptions, "\n"), a.Address+" is the address of ")) {
			t.Errorf("%s: %+v", c.Call, a)
		}
	}
}

// TestServiceAddressesRefused: an address that can't stand for the service
// links nothing and is reported on its line; so is every address of a
// folder whose name contradicts Compose.
func TestServiceAddressesRefused(t *testing.T) {
	before, _ := addressCalls(t, addressesFixture(t, ""))
	after, problems := addressCalls(t, addressesFixture(t, `version: 1
services:
  folders:
    - folder: billing
      service: billing
      addresses: ["cart:8080", "ledger:7000", "web:80", "localhost:8080", "api.outside-pay.dev:443", "billing.example.com:443", "host.docker.internal:8080"]
    - folder: ledger
      service: kubernetes:money/ledger
    - folder: cart
      service: basket
      addresses: ["mail:8025"]
    - folder: gone
      service: gone
      addresses: ["billing:8080"]
`))
	var got []string
	for _, d := range problems {
		got = append(got, d.File+" "+d.Severity+" "+d.Message)
	}
	want := []string{
		"line 4: the address cart:8080 of billing links no call: cart:8080 already belongs to cart (compose.yml:14).",
		"line 4: the address ledger:7000 of billing links no call: ledger:7000 already belongs to ledger (graphvein.yaml).",
		"line 4: the address web:80 of billing links no call: web:80 is the gateway web (compose.yml:20), which sends calls on to other services.",
		"line 4: the address localhost:8080 of billing links no call: the calls to it run in a container, where localhost is the container itself.",
		"line 4: the address host.docker.internal:8080 of billing links no call: no call goes to it.",
		"line 4: the address api.outside-pay.dev:443 of billing links no call: api.outside-pay.dev:443 belongs to an outside system: no deployment file of this repository names api.outside-pay.dev.",
		"line 4: the address billing.example.com:443 of billing links no call: billing.example.com:443 is an example address that no service has.",
		"line 9: the address mail:8025 of basket links no call: the service of cart is not known: Compose gives this folder another name than basket.",
		"line 12: the address billing:8080 of gone links no call: no indexed file is in gone.",
	}
	for i := range want {
		want[i] = "graphvein.yaml warning " + want[i]
	}
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("diagnostics:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for i, c := range before {
		if after[i].Route != c.Route || after[i].Status != c.Status {
			t.Errorf("%s: %+v, was %+v", c.Call, after[i], c)
		}
	}
}

// TestServiceAddressesNested: a folder inside the service that another
// declaration names is not the service's; an answer about a call's own base
// wins over an address.
func TestServiceAddressesNested(t *testing.T) {
	link := func(yaml, call string) addressCall {
		t.Helper()
		calls, _ := addressCalls(t, addressesFixture(t, yaml))
		for _, c := range calls {
			if strings.Contains(c.Call, call) {
				return c
			}
		}
		t.Fatalf("no call %s", call)
		return addressCall{}
	}
	report := "http://billing:8080/admin/report"
	if c := link(addressesConfig, report); !strings.HasPrefix(c.Route, "route:billing/admin/server.js") {
		t.Errorf("before: %+v", c)
	}
	if c := link(addressesConfig+"    - folder: billing/admin\n      service: admin\n", report); c.Route != "" || c.Status != "unmatched" {
		t.Errorf("a route of another service: %+v", c)
	}
	c := link(addressesConfig+"clients:\n  service_bases:\n    - {base: BILLING_URL, service: \"named:ledger\"}\n", "BILLING_URL")
	if c.Status != outbound.CallStatusUnplaced || c.Address != "billing:8080" {
		t.Errorf("an answer about the base does not win: %+v", c)
	}
	c = link(addressesConfig+"clients:\n  service_bases:\n    - {base: BILLING_URL, service: \"named:billing\"}\n", "BILLING_URL")
	if !strings.HasPrefix(c.Route, "route:billing/server.js") || c.Row != outbound.RowDeclaredService || c.Confidence != 0.3 || !strings.Contains(strings.Join(c.Assumptions, "|"), "the code in billing/ runs as the service billing, as you declared in graphvein.yaml") {
		t.Errorf("a named service as an answer: %+v", c)
	}
}

// TestServiceAddressesPage: a page's requests through its nginx gateway link
// the same without the upstream in Compose, once its address is listed: the
// six links of robot-shop on our own fixture.
func TestServiceAddressesPage(t *testing.T) {
	routes := func(change map[string]string) map[string]string {
		calls, problems := addressCalls(t, angularFixture(t, change))
		if len(problems) > 0 {
			t.Errorf("diagnostics: %+v", problems)
		}
		out := map[string]string{}
		for _, c := range calls {
			if strings.HasPrefix(c.Route, "route:users/") {
				out[c.Call] = c.Route
			}
		}
		return out
	}
	without := map[string]string{"compose.yml": "  users:\n    build: users\n=>"}
	whole, gone := routes(nil), routes(without)
	if len(whole) == 0 || len(gone) != 0 {
		t.Fatalf("links to users: %v, without it in Compose %v", whole, gone)
	}
	without[config.File] = "version: 1\nservices:\n  folders:\n    - {folder: users, service: users, addresses: [\"users:3000\"]}\n"
	if listed := routes(without); !maps.Equal(listed, whole) {
		t.Errorf("with its address %v, want %v", listed, whole)
	}
}
