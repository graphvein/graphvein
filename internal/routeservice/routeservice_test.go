package routeservice

import (
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/extract/outbound"
)

func composeNode(name, file, context, folder, rule, dockerfile string) contract.Node {
	attrs := map[string]any{"service": name, "build_context": nil, "folder": nil, "folder_rule": nil, "build_dockerfile": nil}
	for k, v := range map[string]string{"build_context": context, "folder": folder, "folder_rule": rule, "build_dockerfile": dockerfile} {
		if v != "" {
			attrs[k] = v
		}
	}
	return contract.Node{Kind: "compose_identity", Name: name, File: file, Span: &contract.Span{StartLine: 3, EndLine: 5}, Attributes: attrs}
}

func ctx(name, folder string) contract.Node {
	return composeNode(name, "compose.yaml", folder, folder, RuleContext, folder+"/Dockerfile")
}

func TestOwner(t *testing.T) {
	base := []contract.Node{ctx("cart", "cart"), ctx("user", "services/user")}
	for _, tc := range []struct {
		name    string
		compose []contract.Node
		files   []string
		file    string
		key     string
		label   string
		assumed bool
	}{
		{"RS-1 build context", base, nil, "cart/src/server.js", "cart", "cart", false},
		{"RS-1 a folder that only starts with the name", base, nil, "cart2/server.js", "folder:cart2", "cart2/", false},
		{"RS-1 a file beside the folder", base, nil, "services/index.js", "folder:services", "services/", false},
		{"RS-1 the same service in two Compose files", append(base, composeNode("cart", "compose.prod.yaml", "cart", "cart", RuleContext, "")), nil, "cart/a.js", "cart", "cart", false},
		{"RS-2 Dockerfile folder", append(base, composeNode("pay", "compose.yaml", "apps", "apps/pay", RuleDockerfile, "apps/pay/Dockerfile")), nil, "apps/pay/main.py", "pay", "pay", true},
		{"RS-2 a build context in another file needs no assumption", append(base, composeNode("pay", "a.yaml", "apps", "apps/pay", RuleDockerfile, "apps/pay/Dockerfile"), ctx("pay", "apps/pay")), nil, "apps/pay/main.py", "pay", "pay", false},
		{"RS-3 deepest folder", append(base, ctx("shop", "services")), nil, "services/user/server.js", "user", "user", false},
		{"RS-3 the outer service keeps the rest", append(base, ctx("shop", "services")), nil, "services/index.js", "shop", "shop", false},
		{"RS-4 two names", append(base, ctx("cart-dev", "cart")), nil, "cart/server.js", "folder:cart", "cart/", false},
		{"RS-4 services sharing a build folder without one of their own", append(base, composeNode("api", "a.yaml", "cart", "", "", "cart/Dockerfile"), composeNode("worker", "a.yaml", "cart", "", "", "cart/Dockerfile")), nil, "cart/server.js", "folder:cart", "cart/", false},
		{"RS-4 an outer service does not take a folder with two names", append(base, ctx("shop", "services"), ctx("user-dev", "services/user")), nil, "services/user/server.js", "folder:services", "services/", false},
		{"RS-4 a name Compose refuses", append(base, ctx("a:b", "x")), nil, "x/a.js", "folder:x", "x/", false},
		{"RS-5 repository root", append(base, ctx("app", ".")), nil, "src/server.js", "folder:src", "src/", false},
		{"RS-6 one name, two folders", append(base, ctx("api", "a/api"), ctx("api", "b/api")), nil, "b/api/x.go", "api@b/api", "api (b/api/)", false},
		{"RS-7 nearest manifest", base, []string{"package.json", "apps/web/package.json"}, "apps/web/src/api/route.ts", "folder:apps/web", "apps/web/", false},
		{"RS-7 the root's manifest", base, []string{"package.json"}, "apps/web/route.ts", "folder:.", "./", false},
		{"RS-8 top folder", base, nil, "apps/web/route.ts", "folder:apps", "apps/", false},
		{"RS-8 a file at the root", base, nil, "server.js", "folder:.", "./", false},
		{"D a service without a build", append(base, composeNode("db", "compose.yaml", "", "", "", "")), nil, "db/seed.js", "folder:db", "db/", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := New(tc.compose, tc.files, nil).Of(tc.file)
			if o.Key != tc.key || o.Label != tc.label || (o.Assumption != nil) != tc.assumed || o.Known == (o.Rule == "") {
				t.Fatalf("got %+v", o)
			}
			if o.Assumption != nil && (o.Assumption.ID != "SI-V7" || o.Assumption.Text != "service pay is built from the folder of its Dockerfile apps/pay/Dockerfile (its build context apps is shared with other services)") {
				t.Fatalf("assumption %+v", o.Assumption)
			}
		})
	}
}

func TestSeveral(t *testing.T) {
	m := New([]contract.Node{ctx("cart", "cart"), ctx("user", "user"), ctx("web", "web")}, nil, nil)
	for _, tc := range []struct {
		files []string
		want  bool
	}{
		{nil, false},
		{[]string{"cart/a.js", "cart/b.js"}, false},
		{[]string{"cart/a.js", "lib/b.js"}, false},
		{[]string{"cart/a.js", "lib/b.js", "user/a.js"}, true},
	} {
		if got := m.Several(tc.files); got != tc.want {
			t.Errorf("%v: %v", tc.files, got)
		}
	}
	if New([]contract.Node{ctx("cart", "cart")}, nil, nil).Several([]string{"cart/a.js", "user/a.js"}) {
		t.Error("one service is never several")
	}
}

func TestSelect(t *testing.T) {
	m := New([]contract.Node{ctx("cart", "cart"), ctx("user", "user")}, nil, nil)
	files := []string{"user/a.js", "lib/a.js", "cart/a.js", "app/a.js", "cart/b.js"}
	var keys []string
	var routes []int
	for _, c := range m.Counts(files) {
		keys, routes = append(keys, c.Key), append(routes, c.Routes)
	}
	if !reflect.DeepEqual(keys, []string{"cart", "user", "folder:app", "folder:lib"}) || !reflect.DeepEqual(routes, []int{2, 1, 1, 1}) {
		t.Fatalf("counts %v %v", keys, routes)
	}
	for _, tc := range []struct {
		selector string
		want     []string
	}{
		{"cart", []string{"cart/a.js", "cart/b.js"}},
		{"folder:lib", []string{"lib/a.js"}},
		{NotKnown, []string{"lib/a.js", "app/a.js"}},
		{"lib", nil},
	} {
		var got []string
		for _, f := range files {
			if Selects(tc.selector, m.Of(f)) {
				got = append(got, f)
			}
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %v", tc.selector, got)
		}
	}
}

// TestDeclared checks the declarations of graphvein.yaml against each
// form Compose can say about a folder.
func TestDeclared(t *testing.T) {
	d := func(kv ...string) (out []config.ServiceFolder) {
		for i := 0; i < len(kv); i += 2 {
			out = append(out, config.ServiceFolder{Folder: kv[i], Service: kv[i+1], Line: 10 + i/2})
		}
		return out
	}
	base := []contract.Node{ctx("cart", "cart"), ctx("user", "user")}
	two := append(base, ctx("rep", "reports"), ctx("rep-dev", "reports"))
	for _, tc := range []struct {
		name       string
		compose    []contract.Node
		declared   []config.ServiceFolder
		file       string
		key, label string
		ref        string
		conflict   string
	}{
		{"RS-11 a free name", base, d("legacy", "billing"), "legacy/a/b.js", "billing", "billing", "billing", ""},
		{"RS-11 several folders, one service", base, d("a", "billing", "b", "billing"), "b/x.js", "billing", "billing", "billing", ""},
		{"RS-11 the deepest folder wins inside a Compose service", base, d("cart/jobs", "jobs"), "cart/jobs/x.js", "jobs", "jobs", "jobs", ""},
		{"RS-11 the Compose folder wins inside a declared one", append(base, ctx("pay", "apps/pay")), d("apps", "suite"), "apps/pay/x.js", "pay", "pay", "compose:pay", ""},
		{"RS-11 the repository root", base, d(".", "app"), "src/x.js", "app", "app", "app", ""},
		{"RS-11 a Kubernetes reference", base, d("legacy", "kubernetes:prod/billing"), "legacy/x.js", "billing", "billing", "kubernetes:prod/billing", ""},
		{"RS-11 one more folder of a Compose service", base, d("cart-worker", "compose:cart"), "cart-worker/x.js", "cart", "cart", "compose:cart", ""},
		{"RS-12 the same name as Compose", base, d("cart", "cart"), "cart/x.js", "cart", "cart", "compose:cart", ""},
		{"RS-12 one of several names", two, d("reports", "compose:rep"), "reports/x.js", "rep", "rep", "compose:rep", ""},
		{"RS-13 another name than Compose's", base, d("cart", "basket"), "cart/x.js", "folder:cart", "cart/", "", "cart"},
		{"RS-13 none of several names", two, d("reports", "billing"), "reports/x.js", "folder:reports", "reports/", "", "rep,rep-dev"},
		{"RS-14 a free name Compose uses elsewhere", base, d("legacy", "cart"), "legacy/x.js", "cart@legacy", "cart (legacy/)", "cart", ""},
		{"RS-14 the Compose service of the name too", base, d("legacy", "cart"), "cart/x.js", "cart@cart", "cart (cart/)", "compose:cart", ""},
		{"RS-14 two references with one name", base, d("a", "kubernetes:x/api", "b", "kubernetes:y/api"), "b/x.js", "api@b", "api (b/)", "kubernetes:y/api", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := New(tc.compose, nil, tc.declared)
			o := m.Of(tc.file)
			var conflict []string
			for _, c := range o.Conflict {
				conflict = append(conflict, c.Name)
			}
			if o.Key != tc.key || o.Label != tc.label || o.Service != tc.ref || strings.Join(conflict, ",") != tc.conflict || o.Known == (tc.conflict != "") {
				t.Fatalf("got %+v", o)
			}
			if tc.conflict != "" && len(o.Declared) != 1 {
				t.Fatal("the declaration is not shown beside Compose")
			}
		})
	}
	// Two declared services are enough to split a repository without
	// Compose.
	if m := New(nil, nil, d("a", "x", "b", "y")); !m.Several([]string{"a/1.js", "b/1.js"}) || len(m.Known()) != 2 {
		t.Error("two declared services do not split the routes")
	}
	if m := New(nil, nil, d("a", "x", "b", "x")); m.Possible() {
		t.Error("one service with two folders is one service")
	}
	if HasFiles("gone", []string{"gone.js", "a/gone/x.js"}) || !HasFiles("a", []string{"a/gone/x.js"}) {
		t.Error("RS-15")
	}
}

// TestIdentity: what an address belongs to (row RS-16), whatever the name
// shown, and the services of extended Compose services (RS-4).
func TestIdentity(t *testing.T) {
	d := func(kv ...string) (out []config.ServiceFolder) {
		for i := 0; i < len(kv); i += 2 {
			out = append(out, config.ServiceFolder{Folder: kv[i], Service: kv[i+1]})
		}
		return out
	}
	base := []contract.Node{ctx("cart", "cart"), ctx("user", "user")}
	for _, tc := range []struct {
		compose  []contract.Node
		declared []config.ServiceFolder
		file, id string
	}{
		{base, nil, "cart/x.js", "compose:cart@cart"},
		{base, d("cart", "cart"), "cart/x.js", "compose:cart@cart"},
		{base, d("legacy", "cart"), "cart/x.js", "compose:cart@cart"},
		{base, d("legacy", "cart"), "legacy/x.js", "cart@legacy"},
		{base, d("legacy", "compose:cart"), "cart/x.js", "compose:cart@cart,legacy"},
		{base, d("b,c", "x", "a%2C", "x"), "b,c/x.js", "x@a%252C,b%2Cc"},
		{append(base, ctx("sub", "cart/sub")), nil, "cart/x.js", "compose:cart@cart!cart/sub"},
		{append(base, ctx("a", "cart/sub"), ctx("b", "cart/sub")), nil, "cart/x.js", "compose:cart@cart!cart/sub"},
		{base, d("cart/a@b!c#d", "x"), "cart/x.js", "compose:cart@cart!cart/a%40b%21c%23d"},
		{base, d("a:b", "x"), "a:b/x.js", "x@a:b"},
		{base, d("cart", "basket"), "cart/x.js", "folder:cart@cart"},
		{base, nil, "tools/x.js", "folder:tools@tools,tools/deep"},
		{base, nil, "t:o@s/x.js", "folder:t:o%40s@t:o%40s"},
	} {
		m := New(tc.compose, nil, tc.declared)
		m.CoverRoutes([]string{"cart/x.js", "tools/x.js", "tools/deep/x.js", "t:o@s/x.js"})
		if o := m.Of(tc.file); o.ID != tc.id {
			t.Errorf("%s: %s, want %s", tc.file, o.ID, tc.id)
		}
	}
	cart := New(base, nil, nil).Of("cart/x.js")
	for id, want := range map[string]bool{"cart": true, "compose:cart@old": true, "cart@legacy": true, "basket@cart": true, "x@a,cart": true, "folder:cart": true, "folder:old@old,cart": true, "compose:cart@x!y": true, "folder:cart@#9-folders-ab": true, "compose:user@user": false, "folder:old@old": false, "x@y!cart": false, "x@cart%2Ca": false} {
		if Related(id, cart) != want {
			t.Errorf("Related(%s) is %t", id, !want)
		}
	}
	for id, want := range map[string]string{"compose:cart@cart!cart/sub": "cart", "kubernetes:prod/api@x": "api", "billing": "billing", "folder:t:o%40s@t:o%40s": "t:o@s/", "folder:.@.": "./"} {
		if got := IdentityName(id); got != want {
			t.Errorf("IdentityName(%s) = %s", id, got)
		}
	}
	// A long list is its length and a digest, and still tells two apart.
	many := func(n int) string {
		var files []string
		for i := range n {
			files = append(files, fmt.Sprintf("web/api/route%03d/x.js", i))
		}
		m := New(base, nil, nil)
		m.CoverRoutes(files)
		return m.Of(files[0]).ID
	}
	if a, b := many(100), many(101); a == b || !strings.HasPrefix(a, "folder:web@#100-folders-") || len(a) > 80 || config.ServiceKeyProblem(a) != "" {
		t.Errorf("%s and %s", a, b)
	}
	files := []string{"cart/x.js", "user/x.js", "tools/a/x.js"}
	before := New(base, []string{"tools/package.json"}, nil).Sources(files)
	for name, m := range map[string]*Map{
		"a Compose service":  New(append(base, ctx("x", "x")), []string{"tools/package.json"}, nil),
		"a declaration":      New(base, []string{"tools/package.json"}, d("other", "y")),
		"a folder of routes": New(base, []string{"tools/package.json", "tools/a/package.json"}, nil),
	} {
		if m.Sources(files) == before {
			t.Errorf("Sources does not change with %s", name)
		}
	}

	ext := func(name, of, file string, unread bool) contract.Node {
		n := composeNode(name, "compose.yaml", "", "", "", "")
		n.Attributes["extends"] = of
		if file != "" {
			n.Attributes["extends_file"] = file
		}
		if unread {
			n.Attributes["extends_file_unread"] = true
		}
		return n
	}
	for name, tc := range map[string]struct {
		nodes []contract.Node
		known bool
	}{
		"in the same file":       {append(base, ext("b", "cart", "", false)), false},
		"in the named file":      {append(base, ext("b", "cart", "compose.yaml", false)), false},
		"in another file":        {append(base, ext("b", "cart", "other.yaml", false)), true},
		"in a file not read":     {append(base, ext("b", "cart", "", true)), false},
		"through a third":        {append(base, ext("b", "c", "", false), ext("c", "cart", "", false)), false},
		"of itself, in a circle": {append(base, ext("b", "c", "", false), ext("c", "b", "", false)), true},
	} {
		if o := New(tc.nodes, nil, nil).Of("cart/x.js"); o.Known != tc.known {
			t.Errorf("extends %s: %+v", name, o)
		}
	}
	if o := New(append(base, ext("b", "cart", "", false)), nil, d("cart", "compose:b")).Of("cart/x.js"); o.Name != "b" {
		t.Errorf("a declaration does not decide between an extended service and its base: %+v", o)
	}
}

// TestContractTable keeps Rows and the document 1:1.
func TestContractTable(t *testing.T) {
	data, err := os.ReadFile("../../docs/contract/claims/route-services.md")
	if err != nil {
		t.Fatal(err)
	}
	var got, want []string
	for _, m := range regexp.MustCompile(`(?m)^\| (RS-\d+|D) \| ([^|]+) \|`).FindAllStringSubmatch(string(data), -1) {
		got = append(got, m[1]+" "+m[2])
	}
	for _, r := range Rows {
		want = append(want, r.ID+" "+r.Topic)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("document rows\n%q\ncode rows\n%q", got, want)
	}
}

// TestNamed: the services calls are linked to by an address (row RS-18):
// the folders of the entry and of the service it belongs to, without what is
// inside them and another's; a folder that contradicts Compose gives none.
func TestNamed(t *testing.T) {
	nodes := []contract.Node{
		{Kind: identity.KindCompose, File: "compose.yaml", Attributes: map[string]any{"service": "cart", "folder": "cart", "folder_rule": "context", "build_context": "cart"}},
		{Kind: identity.KindCompose, File: "compose.yaml", Attributes: map[string]any{"service": "inner", "folder": "shop/inner", "folder_rule": "context", "build_context": "shop/inner"}},
		{Kind: "file"},
	}
	got := Named(nodes, []config.ServiceFolder{
		{Folder: "shop", Service: "shop", Addresses: []string{"shop:2"}},
		{Folder: "shop/admin", Service: "admin"},
		{Folder: "till", Service: "shop", Addresses: []string{"shop:1"}},
		{Folder: "cart-api", Service: "compose:cart", Addresses: []string{"cart:80"}},
		{Folder: "cart", Service: "basket", Addresses: []string{"basket:80"}},
	})
	want := []outbound.NamedService{
		{Name: "shop", Reference: "shop", Folders: []string{"shop", "till"}, Exclude: []string{"shop/admin", "shop/inner"}, Addresses: []string{"shop:1", "shop:2"}},
		{Name: "admin", Reference: "admin", Folders: []string{"shop/admin"}},
	}
	for i := range got {
		if got[i].Name == "cart" {
			got = append(got[:i], got[i+1:]...)
			break
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if Named(nodes, nil) != nil {
		t.Error("services without a declaration")
	}
}
