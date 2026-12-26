package identity

import (
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/outbound"
)

func addressSources() map[string][]byte {
	out := map[string][]byte{}
	for p, text := range map[string]string{
		"compose.yml": `services:
  a:
    build: ./a
    environment:
      COMPOSE_URL: http://billing:8080/v1
      DOTENV_URL: ${BILLING}
      LOOSE: billing
    env_file: [a/a.env, a/local.env]
  c:
    build: ./c
    env_file: [c/c.env]
  b:
    build: ./b
    image: example/b
  edge:
    build: ./cart
`,
		".env":                 "BILLING=http://billing:8080\n",
		"a/a.env":              "FILE_URL=http://billing:8080\nPASS_URL=http://shop:pa55word@billing:8080\n",
		"a/Dockerfile":         "FROM node\nENV IMAGE_URL=http://billing:8080\n",
		"b/Dockerfile":         "FROM node\n",
		"c/Dockerfile":         "FROM node\n",
		"c/c.env.example":      "TEMPLATE_URL=http://billing:8080\n",
		"cart/Dockerfile":      "FROM node\n",
		"billing/package.json": "{}",
		"k8s.yaml": `apiVersion: v1
kind: Service
metadata: {name: ledger, namespace: money}
spec: {selector: {app: ledger}, ports: [{port: 7000}]}
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: b, namespace: money}
spec:
  template:
    metadata: {labels: {app: b}}
    spec:
      containers:
        - {name: b, image: example/b, env: [{name: LEDGER_URL, value: "http://ledger:7000"}, {name: NOBODY_URL, value: "http://billing:8080"}]}
`,
	} {
		out[p] = []byte(text)
	}
	return out
}

func addressModel(t *testing.T) *Model {
	t.Helper()
	nodes, _ := Link(Input{Sources: addressSources(), Local: func(p string) ([]byte, bool) {
		return []byte("LOCAL_URL=http://billing:8080\n"), p == "a/local.env"
	}})
	return NewModel(nodes).Declare(outbound.Declarations{Named: []outbound.NamedService{
		{Name: "billing", Reference: "billing", Folders: []string{"billing", "invoices"}, Exclude: []string{"billing/admin"}, Addresses: []string{"billing:8080", "billing.lan:8080"}},
		{Name: "ledger", Reference: "kubernetes:money/ledger", Folders: []string{"ledger"}, Addresses: []string{"ledger:7000"}},
	}})
}

// TestDeclaredAddress: row SI-D5 names, beside the address, the assumption
// of every reading that gave the host, each at the evidence band of its set.
func TestDeclaredAddress(t *testing.T) {
	m := addressModel(t)
	for _, tc := range []struct {
		name string
		q    Query
		sets string
	}{
		{"a literal", Query{File: "x/y.go", Host: "billing", Port: "8080"}, ""},
		{"a .lan name", Query{File: "a/y.go", Host: "billing.lan", Port: "8080"}, ""},
		{"Compose", Query{File: "a/y.go", Env: "COMPOSE_URL"}, "SI-V4"},
		{".env", Query{File: "a/y.go", Env: "DOTENV_URL"}, "SI-V4 SI-V8"},
		{"env file", Query{File: "a/y.go", Env: "FILE_URL"}, "SI-V11"},
		{"local env file", Query{File: "a/y.go", Env: "LOCAL_URL"}, "SI-V10"},
		{"Dockerfile", Query{File: "a/y.go", Env: "IMAGE_URL"}, "SI-V14"},
		{"template", Query{File: "c/y.go", Env: "TEMPLATE_URL"}, "SI-V13"},
		{"default in a service", Query{File: "a/y.go", Env: "NONE", Default: "http://billing:8080", HasDefault: true}, "SI-V3"},
		{"default outside", Query{File: "x/y.go", Env: "NONE", HostOnly: true, Default: "billing", HasDefault: true, Port: "8080", Scheme: "http"}, "SI-V3"},
		{"default, .lan", Query{File: "x/y.go", Env: "NONE", Default: "http://billing.lan:8080", HasDefault: true}, "SI-V3"},
		{"Kubernetes", Query{File: "b/y.go", Env: "LEDGER_URL"}, "SI-V5 SI-V15"},
		{"Kubernetes service host", Query{File: "b/y.go", Env: "LEDGER_SERVICE_HOST", HostOnly: true, Port: "7000", Scheme: "http"}, "SI-V5 SI-V16"},
		{"Kubernetes literal", Query{File: "b/y.go", Host: "ledger", Port: "7000"}, ""},
	} {
		p := m.Resolve(tc.q)
		var ids []string
		for _, a := range p.Assumptions {
			ids = append(ids, a.ID)
			if strings.Contains(a.Text, "<") {
				t.Errorf("%s: %q", tc.name, a.Text)
			}
		}
		want := strings.TrimSpace(outbound.AssumeDeclaredAddress + " " + tc.sets)
		if p.Status != StatusPlaced || p.Row != outbound.RowDeclaredAddress || strings.Join(ids, " ") != want || p.Confidence != map[bool]float64{true: 0.6, false: 0.3}[tc.sets == ""] {
			t.Errorf("%s: %+v, want %s", tc.name, p, want)
			continue
		}
		tc.q.Answered = true
		if p := m.Resolve(tc.q); p.Status == StatusPlaced {
			t.Errorf("%s: placed against an answer: %+v", tc.name, p)
		}
	}
	p := m.Resolve(Query{File: "a/y.go", Env: "COMPOSE_URL"})
	if p.BasePath != "/v1" || !p.Covers("invoices/x.js") || !p.Covers("billing/x.js") || p.Covers("billing/admin/x.js") || p.Covers("a/x.js") {
		t.Errorf("folders: %+v", p)
	}
}

// TestDeclaredAddressStays: what an address never places.
func TestDeclaredAddressStays(t *testing.T) {
	m := addressModel(t)
	for _, tc := range []struct {
		name, address string
		q             Query
	}{
		{"another port", "billing:80", Query{File: "a/y.go", Host: "billing"}},
		{"https is 443", "billing:443", Query{File: "a/y.go", Host: "billing", Scheme: "https"}},
		{"another host", "billing2:8080", Query{File: "a/y.go", Host: "billing2", Port: "8080"}},
		{"localhost", "localhost:8080", Query{File: "x/y.go", Host: "127.0.0.1", Port: "8080"}},
		{"localhost in a container", "localhost:8080", Query{File: "a/y.go", Host: "localhost", Port: "8080"}},
		{"a value with a password", "", Query{File: "a/y.go", Env: "PASS_URL"}},
		{"a word under a key that names no address", "", Query{File: "a/y.go", Env: "LOOSE", HostOnly: true, Port: "8080"}},
		{"a Kubernetes value naming no Service", "", Query{File: "b/y.go", Env: "NOBODY_URL"}},
		{"an unknown variable", "", Query{File: "a/y.go", Env: "NOPE"}},
	} {
		if p := m.Resolve(tc.q); p.Status != StatusUnplaced || p.Address != tc.address {
			t.Errorf("%s: %+v", tc.name, p)
		}
	}
	// A service with a build folder keeps its placement, whatever is
	// declared for its address.
	m.Declare(outbound.Declarations{Named: []outbound.NamedService{{Name: "x", Reference: "x", Folders: []string{"x"}, Addresses: []string{"edge:80"}}}})
	if p := m.Resolve(Query{File: "a/y.go", Host: "edge"}); p.Endpoint != "cart" {
		t.Errorf("edge: %+v", p)
	}
	if s, _ := m.AddressService("edge:80", Requester{File: "x/y.go"}); s != nil {
		t.Error("an address of another service is used")
	}
	// One built from the repository root does not say which code it runs.
	nodes, _ := Link(Input{Sources: map[string][]byte{"compose.yml": []byte("services:\n  whole:\n    build: .\n"), "Dockerfile": []byte("FROM node\n")}})
	if p := NewModel(nodes).AddressProblem("whole:80", outbound.NamedService{Name: "x", Reference: "x", Folders: []string{"x"}}); p != nil {
		t.Errorf("whole: %+v", p)
	}
}

// TestDeclaredFolder: row SI-D3 on a service only services.folders gives a
// folder.
func TestDeclaredFolder(t *testing.T) {
	m := addressModel(t)
	for value, folder := range map[string]string{"named:billing": "billing", "kubernetes:money/ledger": "ledger", "compose:edge": "cart"} {
		p := m.DeclaredService("KEY", value)
		if p.Status != StatusPlaced || p.Endpoint != folder {
			t.Errorf("%s: %+v", value, p)
		}
		if named := folder != "cart"; named != (len(p.Assumptions) == 2 && p.Assumptions[1].ID == outbound.AssumeDeclaredFolder && p.Confidence == 0.3) {
			t.Errorf("%s: %+v", value, p)
		}
	}
	for _, value := range []string{"named:nobody", "compose:nobody", "kubernetes:money/nobody"} {
		if p := m.DeclaredService("KEY", value); p.Status != StatusUnplaced {
			t.Errorf("%s: %+v", value, p)
		}
	}
	m.Declare(outbound.Declarations{Named: []outbound.NamedService{{Name: "x", Reference: "x", Folders: []string{"a"}}, {Name: "x", Reference: "x", Folders: []string{"b"}}}})
	if p := m.DeclaredService("KEY", "named:x"); p.Status != StatusUnplaced {
		t.Errorf("two services of one name: %+v", p)
	}
}
