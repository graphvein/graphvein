package identity_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/golden"
)

const fixture = "../../../testdata/fixtures/outbound-identity"

// LocalEnv is the local, uncommitted env file the fixture's tests create
// (ignored by the fixture's restored .gitignore): it is read at indexing
// and never stored. Its values are synthetic.
const LocalEnv = "payment/payment.local.env"

const localEnvContent = "GEO_URL=http://geo:8080\nLOCAL_API_KEY=planted-local-key-9931\n"

// Planted are the fixture's planted secret and non-host values: none may
// appear in any output of the identity pass or the resolver.
var Planted = []string{"planted-env-key-5521", "planted-payment-token-0000000000", "Planted-Pass-4417", "planted-template-secret-7781",
	"planted-local-key-9931", "planted-auth-pw-4410", "planted-configmap-secret-3310", "planted-k8s-secret-6620", "fast lane", "GEO_MODE"}

// restoredName maps the fixture's inert names to the real ones: a
// leading `_` (and a trailing one) is dropped, and `_env*` and
// `_gitignore` become dot files.
func restoredName(name string) string {
	if !strings.HasPrefix(name, "_") {
		return name
	}
	name = strings.TrimSuffix(name[1:], "_")
	if strings.HasPrefix(name, "env") || name == "gitignore" {
		return "." + name
	}
	return name
}

// restoreFixture copies the fixture to a temporary directory with the
// real names and creates the local env file.
func restoreFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	err := filepath.WalkDir(fixture, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(fixture, p)
		if d.IsDir() || rel == "README.md" {
			return nil
		}
		dir, base := filepath.Split(rel)
		target := filepath.Join(root, dir, restoredName(base))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(LocalEnv)), []byte(localEnvContent), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// readRepo returns the restored fixture's committed sources (the local
// file left out, as the scan leaves an ignored file out) and a reader of
// the local file.
func readRepo(t *testing.T, root string) (map[string][]byte, func(string) ([]byte, bool)) {
	t.Helper()
	sources := map[string][]byte{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if rel == LocalEnv {
			return nil
		}
		data, err := os.ReadFile(p)
		sources[rel] = data
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	local := func(p string) ([]byte, bool) {
		if _, committed := sources[p]; committed {
			return nil, false
		}
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)))
		return data, err == nil
	}
	return sources, local
}

// Case is one resolver question of the fixture with the row and reason
// (or status) it must give.
type Case struct {
	Name   string
	Query  identity.Query
	Row    string
	Reason string
	// Service is the service a placed or gateway answer names.
	Service string
}

// Cases are the fixture's questions, one per row and refusal at least.
var Cases = []Case{
	{"SI-1 literal host", identity.Query{File: "payment/payment.py", Host: "user", Port: "8080", Scheme: "http"}, outbound.RowComposeHost, "", "user"},
	{"SI-1 shared context (SI-V7)", identity.Query{File: "payment/payment.py", Host: "jobs-a", Port: "8000", Scheme: "http"}, outbound.RowComposeHost, "", "jobs-a"},
	{"SI-1 nested folder excluded", identity.Query{File: "payment/payment.py", Host: "api", Scheme: "http"}, outbound.RowComposeHost, "", "api"},
	{"SI-2 environment literal", identity.Query{File: "payment/payment.py", Env: "CART_URL"}, outbound.RowComposeEnv, "", "cart"},
	{"SI-2 host-only variable", identity.Query{File: "payment/payment.py", Env: "CART_HOST", HostOnly: true, Port: "8080", Scheme: "http"}, outbound.RowComposeEnv, "", "cart"},
	{"SI-8 bare key from .env", identity.Query{File: "payment/payment.py", Env: "DISPATCH_URL"}, outbound.RowComposeDotenv, "", "dispatch"},
	{"SI-8 interpolated from .env", identity.Query{File: "payment/payment.py", Env: "SHIP_URL"}, outbound.RowComposeDotenv, "", "shipping"},
	{"SI-9 committed env_file", identity.Query{File: "payment/payment.py", Env: "RATINGS_URL"}, outbound.RowEnvFile, "", "ratings"},
	{"SI-9 env_file interpolated (SI-V8)", identity.Query{File: "payment/payment.py", Env: "INTERP_URL"}, outbound.RowEnvFile, "", "shipping"},
	{"SI-9 double quotes and export", identity.Query{File: "payment/payment.py", Env: "DOUBLE_URL"}, outbound.RowEnvFile, "", "dispatch"},
	{"SI-10 local env_file", identity.Query{File: "payment/payment.py", Env: "GEO_URL"}, outbound.RowEnvLocal, "", "geo"},
	{"SI-13 Dockerfile ENV", identity.Query{File: "payment/payment.py", Env: "SHIPPING_URL"}, outbound.RowDockerfileEnv, "", "shipping"},
	{"SI-13 legacy ENV form", identity.Query{File: "payment/payment.py", Env: "LEGACY_HOST", HostOnly: true, Port: "8080", Scheme: "http"}, outbound.RowDockerfileEnv, "", "user"},
	{"SI-12 template for an absent env_file", identity.Query{File: "ratings/app.py", Env: "CATALOGUE_URL"}, outbound.RowEnvExample, "", "catalogue"},
	{"SI-3 default", identity.Query{File: "payment/payment.py", Env: "USER_HOST", HostOnly: true, Default: "user", HasDefault: true, Port: "8080", Scheme: "http"}, outbound.RowEnvDefault, "", "user"},
	{"SI-5 bare Service name", identity.Query{File: "payment/payment.py", Env: "USER_SVC_URL"}, outbound.RowKubernetes, "", "user"},
	{"SI-5 Service DNS name", identity.Query{File: "payment/payment.py", Env: "USER_FQDN_URL"}, outbound.RowKubernetes, "", "user"},
	{"SI-5 configMapKeyRef", identity.Query{File: "payment/payment.py", Env: "CATALOGUE_REF"}, outbound.RowKubernetes, "", "catalogue"},
	{"SI-5 envFrom ConfigMap", identity.Query{File: "payment/payment.py", Env: "CATALOGUE_ADDR"}, outbound.RowKubernetes, "", "catalogue"},
	{"SI-5 dependent variable", identity.Query{File: "payment/payment.py", Env: "DERIVED_URL"}, outbound.RowKubernetes, "", "user"},
	{"SI-5 service host variable", identity.Query{File: "payment/payment.py", Env: "RATINGS_SERVICE_HOST", HostOnly: true, Port: "80", Scheme: "http"}, outbound.RowKubernetes, "", "ratings"},
	{"SI-G4 gateway", identity.Query{File: "payment/payment.py", Env: "GATEWAY_URL"}, outbound.RowGatewayNotRead, outbound.ReasonGatewayNotRead, "web"},
	{"SI-E1 literal public host", identity.Query{File: "payment/payment.py", Host: "api.openai.com", Scheme: "https"}, outbound.RowExternalLiteral, "", ""},
	{"SI-16 literal Kubernetes Service name", identity.Query{File: "payment/payment.py", Host: "ratings.shop.svc", Port: "80", Scheme: "http"}, outbound.RowKubernetesHost, "", "ratings"},
	{"SI-16 port not a Service port", identity.Query{File: "payment/payment.py", Host: "ratings.shop.svc", Port: "9999", Scheme: "http"}, outbound.RowNotPlaced, outbound.ReasonPortMismatch, ""},
	{"SI-E2 environment value", identity.Query{File: "payment/payment.py", Env: "PAYPAL_URL"}, outbound.RowExternalResolved, "", ""},
	{"webhook URL with a token path, masked (SEC-4)", identity.Query{File: "payment/payment.py", Env: "NOTIFY_URL"}, outbound.RowExternalResolved, "", ""},
	{"key text rule withholds (SEC-6)", identity.Query{File: "payment/payment.py", Env: "AUTH_URL"}, outbound.RowNotPlaced, outbound.ReasonValueWithheld, ""},
	{"service address under a key the key text rule matches (SEC-7)", identity.Query{File: "payment/payment.py", Env: "AUTH_SERVICE_URL"}, outbound.RowComposeEnv, "", "user"},
	{"SI-E2 default", identity.Query{File: "jobs/common.py", Env: "MODELS_URL", Default: "https://api.openai.com/v1", HasDefault: true}, outbound.RowExternalResolved, "", ""},
	{"SI-11 Helm only", identity.Query{File: "payment/payment.py", Env: "HELM_ONLY_URL"}, outbound.RowHelm, outbound.ReasonHelmNotEvaluable, ""},
	{"template and default disagree", identity.Query{File: "ratings/app.py", Env: "CATALOGUE_URL", Default: "http://user:8080", HasDefault: true}, outbound.RowNotPlaced, outbound.ReasonIdentityAmbiguous, ""},
	{"ambiguous across Compose projects", identity.Query{File: "payment/payment.py", Env: "ORDERS_URL"}, outbound.RowNotPlaced, outbound.ReasonIdentityAmbiguous, ""},
	{"ambiguous Kubernetes variants", identity.Query{File: "payment/payment.py", Env: "VARIANT_URL"}, outbound.RowNotPlaced, outbound.ReasonIdentityAmbiguous, ""},
	{"host names no service", identity.Query{File: "payment/payment.py", Env: "GHOST_URL"}, outbound.RowNotPlaced, outbound.ReasonHostNotAService, ""},
	{"loopback value", identity.Query{File: "payment/payment.py", Env: "LOOP_URL"}, outbound.RowNotPlaced, outbound.ReasonLoopbackHost, ""},
	{"SI-14 loopback default on the container's own port", identity.Query{File: "payment/payment.py", Env: "UNSET_URL", Default: "http://localhost:8080", HasDefault: true}, outbound.RowLocalSelf, "", "payment"},
	{"SI-14 literal localhost, own port", identity.Query{File: "payment/payment.py", Host: "localhost", Port: "8080", Scheme: "http"}, outbound.RowLocalSelf, "", "payment"},
	{"localhost inside a container, another port", identity.Query{File: "payment/payment.py", Host: "127.0.0.1", Port: "9999", Scheme: "http"}, outbound.RowNotPlaced, outbound.ReasonLocalhostInContainer, ""},
	{"SI-15 host.docker.internal to a published port", identity.Query{File: "payment/payment.py", Host: "host.docker.internal", Port: "8080", Scheme: "http"}, outbound.RowLocalListener, "", "web"},
	{"local port no one listens on", identity.Query{File: "jobs/common.py", Host: "localhost", Port: "7777", Scheme: "http"}, outbound.RowNotPlaced, outbound.ReasonLocalPortNotUnique, ""},
	{"placeholder host", identity.Query{File: "payment/payment.py", Host: "api.example.com", Scheme: "https"}, outbound.RowNotPlaced, outbound.ReasonPlaceholderHost, ""},
	{"SI-16 literal host naming a Kubernetes Service", identity.Query{File: "payment/payment.py", Host: "user.shop.svc.cluster.local", Port: "8080", Scheme: "http"}, outbound.RowKubernetesHost, "", "user"},
	{"port not declared", identity.Query{File: "payment/payment.py", Env: "BAD_PORT_URL"}, outbound.RowNotPlaced, outbound.ReasonPortMismatch, ""},
	{"Kubernetes Service port", identity.Query{File: "payment/payment.py", Env: "PORT_URL"}, outbound.RowNotPlaced, outbound.ReasonPortMismatch, ""},
	{"service without a folder", identity.Query{File: "payment/payment.py", Env: "REDIS_URL"}, outbound.RowNotPlaced, outbound.ReasonServiceFolderUnknown, ""},
	{"Service without a selector", identity.Query{File: "payment/payment.py", Env: "LEGACY_URL"}, outbound.RowNotPlaced, outbound.ReasonServiceFolderUnknown, ""},
	{"bare key .env does not define", identity.Query{File: "payment/payment.py", Env: "MISSING_URL"}, outbound.RowNotPlaced, outbound.ReasonDotenvKeyUndefined, ""},
	{"interpolation default needs the shell", identity.Query{File: "payment/payment.py", Env: "USER_ADDR"}, outbound.RowNotPlaced, outbound.ReasonDotenvKeyUndefined, ""},
	{"secret-looking key", identity.Query{File: "payment/payment.py", Env: "PAYMENT_API_KEY"}, outbound.RowNotPlaced, outbound.ReasonValueWithheld, ""},
	{"token value", identity.Query{File: "payment/payment.py", Env: "PAYMENT_TOKEN"}, outbound.RowNotPlaced, outbound.ReasonValueWithheld, ""},
	{"single-quoted literal", identity.Query{File: "payment/payment.py", Env: "QUOTED_URL"}, outbound.RowNotPlaced, outbound.ReasonValueWithheld, ""},
	{"not a URL", identity.Query{File: "payment/payment.py", Env: "NOT_A_URL"}, outbound.RowNotPlaced, outbound.ReasonValueWithheld, ""},
	{"Kubernetes Secret", identity.Query{File: "payment/payment.py", Env: "DB_PASSWORD"}, outbound.RowNotPlaced, outbound.ReasonValueWithheld, ""},
	{"Dockerfile substitution", identity.Query{File: "payment/payment.py", Env: "SUBST_URL"}, outbound.RowNotPlaced, outbound.ReasonValueWithheld, ""},
	{"template file, key missing", identity.Query{File: "ratings/app.py", Env: "UNSET_IN_TEMPLATE", Default: "http://user:8080", HasDefault: true}, outbound.RowNotPlaced, outbound.ReasonEnvValueNotFound, ""},
	{"caller in no service folder", identity.Query{File: "jobs/common.py", Host: "cart", Scheme: "http", Port: "8080"}, outbound.RowNotPlaced, outbound.ReasonCallerNotInOneService, ""},
	{"caller in two service folders", identity.Query{File: "api/admin/main.py", Host: "cart", Scheme: "http", Port: "8080"}, outbound.RowNotPlaced, outbound.ReasonCallerNotInOneService, ""},
	{"variable set nowhere", identity.Query{File: "payment/payment.py", Env: "NOWHERE_URL"}, outbound.RowNotPlaced, outbound.ReasonEnvValueNotFound, ""},
	{"configuration object", identity.Query{File: "payment/payment.py"}, outbound.RowNotPlaced, outbound.ReasonBaseNotRead, ""},
	{"KS-19 skaffold artifact builds the image (any tag)", identity.Query{File: "payment/payment.py", Host: "reviews.store.svc", Port: "7000", Scheme: "http"}, outbound.RowKubernetesHost, "", "reviews"},
	{"KS-20 build script after cd, docker.io normalised", identity.Query{File: "payment/payment.py", Host: "inventory.store.svc", Port: "7100", Scheme: "http"}, outbound.RowKubernetesHost, "", "inventory"},
	{"KS-21 tag the build script does not build", identity.Query{File: "payment/payment.py", Host: "inventory-old.store.svc", Port: "7100", Scheme: "http"}, outbound.RowNotPlaced, outbound.ReasonServiceFolderUnknown, ""},
	{"KS-20 buildx with a registry port, latest implied", identity.Query{File: "payment/payment.py", Host: "billing.store.svc", Port: "7200", Scheme: "http"}, outbound.RowKubernetesHost, "", "billing"},
	{"KS-19 builder other than docker refused", identity.Query{File: "payment/payment.py", Host: "mailer.store.svc", Port: "7300", Scheme: "http"}, outbound.RowNotPlaced, outbound.ReasonServiceFolderUnknown, ""},
	{"KS-22 build from the repository root joins no folder", identity.Query{File: "payment/payment.py", Host: "toolbox.store.svc", Port: "7400", Scheme: "http"}, outbound.RowNotPlaced, outbound.ReasonServiceFolderUnknown, ""},
	{"SI-5 caller and target joined by a build script and skaffold", identity.Query{File: "billing/app.py", Env: "REVIEWS_URL"}, outbound.RowKubernetes, "", "reviews"},
}

// identityKinds are the node kinds of the identity pass.
var identityKinds = map[string]bool{identity.KindCompose: true, identity.KindKubernetesService: true, identity.KindKubernetesWorkload: true, identity.KindHelmChart: true}

// Answer is one case's question and placement in the golden.
type Answer struct {
	Case      string
	Query     identity.Query
	Placement identity.Placement
}

// Answers resolves every case on a model.
func Answers(m *identity.Model) []Answer {
	var out []Answer
	for _, c := range Cases {
		out = append(out, Answer{Case: c.Name, Query: c.Query, Placement: m.Resolve(c.Query)})
	}
	return out
}

// CheckCases checks each answer's row, reason and service.
func CheckCases(t *testing.T, answers []Answer) {
	t.Helper()
	for i, c := range Cases {
		p := answers[i].Placement
		if p.Row != c.Row || p.Reason != c.Reason || (c.Service != "" && p.Service != c.Service) {
			t.Errorf("%s: %s %s %q, want %s %s %q", c.Name, p.Row, p.Reason, p.Service, c.Row, c.Reason, c.Service)
		}
	}
}

// CheckPrivacy fails when a planted value appears in data.
func CheckPrivacy(t *testing.T, what string, data []byte) {
	t.Helper()
	for _, s := range Planted {
		if strings.Contains(string(data), s) {
			t.Errorf("%s holds the planted value %q", what, s)
		}
	}
}

// TestIdentityFixture reads the restored fixture (with its local env file)
// and checks the identity nodes and every answer against the golden, the
// rows and reasons of the cases, the reading rows reached, and that no
// planted value appears in the nodes, the diagnostics or the answers.
func TestIdentityFixture(t *testing.T) {
	reached := map[string]bool{}
	identity.SetClaimTag(func(row string) { reached[row] = true })
	defer identity.SetClaimTag(nil)
	root := restoreFixture(t)
	sources, local := readRepo(t, root)
	nodes, diags := identity.Link(identity.Input{Sources: sources, Local: local})
	m := identity.NewModel(nodes)
	answers := Answers(m)
	CheckCases(t, answers)
	sort.Slice(diags, func(i, j int) bool { return diags[i].File < diags[j].File })
	projection := struct {
		Nodes       []contract.Node
		Diagnostics []contract.Diagnostic
		Answers     []Answer
	}{nodes, diags, answers}
	if projection.Diagnostics == nil {
		projection.Diagnostics = []contract.Diagnostic{}
	}
	data, err := json.Marshal(projection)
	if err != nil {
		t.Fatal(err)
	}
	CheckPrivacy(t, "the identity output", data)
	golden.Check(t, fixture+".golden.json", projection)

	// Every reading row a fixture can reach is reached.
	rows := map[string]bool{}
	for r := range reached {
		id, _, _ := strings.Cut(r, "/")
		rows[id] = true
	}
	known := map[string]bool{}
	for _, r := range identity.ReadRows {
		known[r.ID] = true
		if r.Fixture && !rows[r.ID] {
			t.Errorf("the fixture does not reach %s", r.ID)
		}
	}
	for _, r := range outbound.IdentityRows {
		known[r.ID] = true
	}
	for r := range rows {
		if !known[r] {
			t.Errorf("tag %s names no row", r)
		}
	}
	// Replaying through a cache gives the same nodes; a changed local
	// file is read again.
	c := &memCache{}
	first, _ := identity.Link(identity.Input{Sources: sources, Local: local, Cache: c, Version: "test"})
	again, _ := identity.Link(identity.Input{Sources: sources, Local: local, Cache: c, Version: "test"})
	if c.loads != 1 || !sameJSON(first, again) || !sameJSON(first, nodes) {
		t.Fatalf("cache replay: %d loads", c.loads)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(LocalEnv)), []byte("GEO_URL=http://shipping:8080\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, _ := identity.Link(identity.Input{Sources: sources, Local: local, Cache: c, Version: "test"})
	if p := identity.NewModel(changed).Resolve(identity.Query{File: "payment/payment.py", Env: "GEO_URL"}); p.Service != "shipping" {
		t.Fatalf("a changed local file was not read again: %+v", p)
	}
	if c.loads != 2 {
		t.Fatalf("loads %d", c.loads)
	}
}

// memCache is an in-memory entry.Cache.
type memCache struct {
	key   string
	data  []byte
	loads int
}

func (c *memCache) Load(pass, key string) ([]byte, bool) {
	if pass != identity.CachePass || key != c.key || c.data == nil {
		return nil, false
	}
	c.loads++
	return c.data, true
}

func (c *memCache) Save(pass, key string, data []byte) {
	c.key, c.data = key, data
}

func sameJSON(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// TestReadRows keeps the reading rows and the document 1:1.
func TestReadRows(t *testing.T) {
	data, err := os.ReadFile("../../../docs/extract/service-identity.md")
	if err != nil {
		t.Fatal(err)
	}
	var doc []string
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "| id ") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		id := strings.TrimSpace(cells[0])
		if strings.HasPrefix(id, "CE-") || strings.HasPrefix(id, "KS-") || strings.HasPrefix(id, "SI-") || strings.HasPrefix(id, "LP-") || strings.HasPrefix(id, "NG-S") || strings.HasPrefix(id, "EP-") {
			doc = append(doc, id)
		}
	}
	var code []string
	for _, r := range identity.ReadRows {
		code = append(code, r.ID)
	}
	if strings.Join(doc, ",") != strings.Join(code, ",") {
		t.Errorf("document rows %v, code %v", doc, code)
	}
}
