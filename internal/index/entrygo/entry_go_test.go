package entrygo_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/entry/entrytest"
	"github.com/graphvein/graphvein/internal/golden"
)

// entryGoRecords indexes a Go entry fixture (T104 EGO) and returns its
// cli_command and mcp_tool nodes, the edges touching them and the entry
// diagnostics, in stream order.
func entryGoRecords(t *testing.T, fixture string) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join("../../../testdata/fixtures", fixture))); err != nil {
		t.Fatal(err)
	}
	return entryGoRecordsAt(t, root)
}

// entryGoShipped makes entryGoRecordsAt read the inferred tier table as
// shipped (entry.GoInferred) instead of the fact tier.
var entryGoShipped bool

// entryGoRecordsAt indexes a directory and returns its entry records as
// entryGoRecords does: the fact tier (no assumption set admitted), unless
// the test override switches the inferred tier on or entryGoShipped asks
// for the table as shipped.
func entryGoRecordsAt(t *testing.T, root string) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	t.Helper()
	if !entryGoShipped {
		defer entry.SetFactOnly()()
	}
	data, _, _ := emit(t, root, open(t), options(t))
	var nodes []contract.Node
	var edges []contract.Edge
	var diags []contract.Diagnostic
	for _, line := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
		var head struct {
			Type string `json:"type"`
			Kind string `json:"kind"`
			Code string `json:"code"`
		}
		if err := json.Unmarshal(line, &head); err != nil {
			t.Fatal(err)
		}
		switch {
		case head.Type == "node" && (head.Kind == entry.KindCommand || head.Kind == entry.KindTool):
			var n contract.Node
			if err := json.Unmarshal(line, &n); err != nil {
				t.Fatal(err)
			}
			nodes = append(nodes, n)
		case head.Type == "edge":
			var e contract.Edge
			if err := json.Unmarshal(line, &e); err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(e.Target, entry.KindCommand+":") || strings.HasPrefix(e.Target, entry.KindTool+":") {
				edges = append(edges, e)
			}
		case head.Type == "diagnostic" && slices.Contains(entry.DiagnosticCodes, head.Code):
			var d contract.Diagnostic
			if err := json.Unmarshal(line, &d); err != nil {
				t.Fatal(err)
			}
			diags = append(diags, d)
		}
	}
	return nodes, edges, diags
}

// entryLines renders records for the golden: one line per node with its
// attributes, per edge and per diagnostic.
func entryLines(nodes []contract.Node, edges []contract.Edge, diags []contract.Diagnostic) map[string][]string {
	out := map[string][]string{"nodes": {}, "edges": {}, "diagnostics": {}}
	for _, n := range nodes {
		attrs, _ := json.Marshal(n.Attributes)
		out["nodes"] = append(out["nodes"], fmt.Sprintf("%s %d:%d %s", n.Identity, n.Span.StartLine, n.Span.EndLine, attrs))
	}
	for _, e := range edges {
		out["edges"] = append(out["edges"], fmt.Sprintf("%s %s -> %s @%d", e.Kind, e.Source, e.Target, e.Evidence[0].Span.StartLine))
	}
	for _, d := range diags {
		out["diagnostics"] = append(out["diagnostics"], fmt.Sprintf("%s %s %s: %s", d.File, d.Severity, d.Code, d.Message))
	}
	return out
}

// TestEntryGoFixtures indexes the cobra and Go MCP fixtures, checks their
// entry records against the goldens and that every row of the Go table is
// reached (docs/contract/claims/entry-go.md).
//
// The same fixtures are indexed again with the inferred tier switched on
// (the test override; no Go family has its adjudicated sample yet): the
// inferred records and their edges are checked against
// entry-go-inferred.golden.json, and every other record must equal the
// fact tier's.
func TestEntryGoFixtures(t *testing.T) {
	fixtures := []string{"entry-go-cobra", "entry-go-mcp", "entry-go-closed", "entry-go-grammar", "entry-go-toolchain", "entry-go-deps"}
	inferred := map[string][]string{}
	tagged := entrytest.Collect(t, func() {
		for _, fixture := range fixtures {
			nodes, edges, diags := entryGoRecords(t, fixture)
			for _, n := range nodes {
				if err := contract.Validate(n); err != nil {
					t.Errorf("%s: %v", n.Identity, err)
				}
				if _, ok := n.Attributes["tier"]; ok {
					t.Errorf("%s: the fact tier stores a tier", n.Identity)
				}
			}
			golden.Check(t, "../../../testdata/fixtures/"+fixture+".golden.json", entryLines(nodes, edges, diags))
			func() {
				defer entry.SetInferredOverride(0.85)()
				inodes, iedges, idiags := entryGoRecords(t, fixture)
				if len(idiags) != len(diags) {
					t.Errorf("%s: the inferred tier has %d diagnostics, the fact tier %d", fixture, len(idiags), len(diags))
				}
				lines := entryLines(inodes, iedges, idiags)
				factLines := entryLines(nodes, edges, diags)
				factByID := map[string]string{}
				for i, n := range nodes {
					factByID[n.Identity] = factLines["nodes"][i]
				}
				seen := map[string]bool{}
				for i, n := range inodes {
					seen[n.Identity] = true
					fact, inFact := factByID[n.Identity]
					if n.Attributes["tier"] == entry.TierInferred {
						inferred["nodes"] = append(inferred["nodes"], fixture+" "+lines["nodes"][i])
						// A record only the inferred tier holds rests on
						// EA-2: library code the repository holds (RG A4).
						if inFact || !slices.Contains(stringsOf(n.Attributes["assumes"]), "EA-2") {
							t.Errorf("%s: %s is inferred only and does not name EA-2 (or the fact tier holds it too)", fixture, n.Identity)
						}
						continue
					}
					// A fact record of the split (row EF-18) is the fact
					// tier's record; what the inferred tier states beyond
					// it is its refinement, listed in the inferred golden.
					if r, ok := n.Attributes[entry.RefinementKey]; ok {
						refinement, _ := json.Marshal(r)
						inferred["refinements"] = append(inferred["refinements"], fmt.Sprintf("%s %s %s", fixture, n.Identity, refinement))
						attrs := maps.Clone(n.Attributes)
						delete(attrs, entry.RefinementKey)
						n.Attributes = attrs
						lines["nodes"][i] = entryLines([]contract.Node{n}, nil, nil)["nodes"][0]
					}
					if !inFact || lines["nodes"][i] != fact {
						t.Errorf("%s: a fact record differs between the tiers:\n%s\n%s", fixture, fact, lines["nodes"][i])
					}
				}
				for _, n := range nodes {
					if !seen[n.Identity] {
						t.Errorf("%s: the fact record %s is missing from the inferred tier", fixture, n.Identity)
					}
				}
				for i, e := range iedges {
					if e.Provenance == "inferred" {
						inferred["edges"] = append(inferred["edges"], fmt.Sprintf("%s %s %v", fixture, lines["edges"][i], e.Confidence))
					}
				}
			}()
		}
	})
	golden.Check(t, "../../../testdata/fixtures/entry-go-inferred.golden.json", inferred)
	entrytest.CheckCovered(t, entry.GoTable, tagged, nil)
}

// goHandlerName maps a handler identity to the runtime name an oracle
// prints for it: the package directory and the qualified name.
func goHandlerName(identity string) (dir, name string) {
	kind, file, qualified, err := contract.ParseIdentity(identity)
	if err != nil || kind != "function" && kind != "method" {
		return "", ""
	}
	return filepath.ToSlash(filepath.Dir(file)), qualified
}

// TestCobraOracle compares the cobra fixture's claims with cobra's own
// listing (GRAPHVEIN_COBRA_ORACLE names a directory with cobra-base.json
// and cobra-extra.json, the scratch driver's dumps without and with
// ENTRY_FIXTURE_EXTRA). Every claimed command must be reported at its path
// with its aliases, hidden and deprecated flags, runnability and handler;
// an unconditional one in both runs; a root's default_commands must equal
// the implicit commands cobra adds. A disagreement is a precision stop.
func TestCobraOracle(t *testing.T) {
	dir := os.Getenv("GRAPHVEIN_COBRA_ORACLE")
	if dir == "" {
		t.Skip("GRAPHVEIN_COBRA_ORACLE is not set")
	}
	type command struct {
		Path       []string `json:"path"`
		Aliases    []string `json:"aliases"`
		Hidden     bool     `json:"hidden"`
		Deprecated bool     `json:"deprecated"`
		Runnable   bool     `json:"runnable"`
		Handler    string   `json:"handler"`
	}
	type program struct {
		Program  string    `json:"program"`
		Module   string    `json:"module"`
		Panic    string    `json:"panic"`
		Defaults []string  `json:"defaults"`
		Commands []command `json:"commands"`
		FindOK   bool      `json:"find_ok"`
	}
	modes := map[string]map[string]program{}
	for _, mode := range []string{"base", "extra"} {
		data, err := os.ReadFile(filepath.Join(dir, "cobra-"+mode+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var list []program
		if err := json.Unmarshal(data, &list); err != nil {
			t.Fatal(err)
		}
		modes[mode] = map[string]program{}
		for _, p := range list {
			if !p.FindOK {
				t.Errorf("%s %s: cobra's Find does not round-trip its own listing", mode, p.Program)
			}
			modes[mode][p.Program] = p
		}
	}
	nodes, _, diags := entryGoRecords(t, "entry-go-cobra")
	compared, handlers := 0, 0
	for _, n := range nodes {
		a := n.Attributes
		program, _ := a["program"].(string)
		var path []string
		for _, p := range a["path"].([]any) {
			path = append(path, p.(string))
		}
		conditional, _ := a["conditional"].(bool)
		label := program + " " + strings.Join(path, " ")
		for _, mode := range []string{"base", "extra"} {
			p, ok := modes[mode][program]
			if ok && p.Panic != "" {
				// A run that panics serves nothing and decides nothing
				// about presence (round 0's rule, design record D7); a
				// program every run of which panics is checked below.
				continue
			}
			if !ok {
				t.Errorf("%s: claimed, but cobra reports no program %q", label, program)
				continue
			}
			var found *command
			for i := range p.Commands {
				if slices.Equal(p.Commands[i].Path, path) || len(path) == 0 && len(p.Commands[i].Path) == 0 {
					found = &p.Commands[i]
				}
			}
			if found == nil {
				if !conditional || mode == "extra" {
					t.Errorf("%s: claimed, cobra does not report it (%s run)", label, mode)
				}
				continue
			}
			compared++
			// Unknown aliases are absent (EF-1): compared only when stored.
			var aliases []string
			stored, _ := a["aliases"].([]any)
			for _, x := range stored {
				aliases = append(aliases, x.(string))
			}
			if a["aliases_unknown"] != true && !slices.Equal(aliases, found.Aliases) {
				t.Errorf("%s: aliases %v, cobra %v", label, aliases, found.Aliases)
			}
			if a["hidden_unknown"] != true && a["hidden"] != found.Hidden {
				t.Errorf("%s: hidden %v, cobra %v", label, a["hidden"], found.Hidden)
			}
			if a["deprecated_unknown"] != true && a["deprecated"] != found.Deprecated {
				t.Errorf("%s: deprecated %v, cobra %v", label, a["deprecated"], found.Deprecated)
			}
			if a["runnable_unknown"] != true && a["runnable"] != found.Runnable {
				t.Errorf("%s: runnable %v, cobra %v", label, a["runnable"], found.Runnable)
			}
			if a["handler"] == entry.HandlerFunction {
				dir, name := goHandlerName(a["handler_identity"].(string))
				// The driver imports the two main packages as copies and
				// the fixture's other Go modules by their own paths.
				pkg := map[string]string{"prefixed": "example.com/entrycobra/oracle/pfx", "branded": "example.com/entrycobra/oracle/brand",
					"fielded": "example.com/fielded", "ranged": "example.com/ranged", "embedded": "example.com/embedded",
					"fieldremove": "example.com/fieldremove", "comphelper": "example.com/comphelper"}[dir]
				if pkg == "" {
					pkg = "example.com/entrycobra/" + dir
				}
				want := pkg + "." + name
				if strings.Contains(name, ".") {
					parts := strings.SplitN(name, ".", 2)
					want = pkg + ".(*" + parts[0] + ")." + parts[1] + "-fm"
				}
				if found.Handler != want {
					t.Errorf("%s: handler %s, cobra runs %s", label, want, found.Handler)
				}
				handlers++
			}
			if len(path) == 0 {
				if list, ok := a["default_commands"].([]any); ok {
					var claimed []string
					for _, x := range list {
						claimed = append(claimed, x.(string))
					}
					sort.Strings(claimed)
					if !slices.Equal(claimed, p.Defaults) && !(len(claimed) == 0 && len(p.Defaults) == 0) {
						t.Errorf("%s: default_commands %v, cobra %v", label, claimed, p.Defaults)
					}
				}
			}
		}
	}
	// A provable startup panic (ECB-P2) must be one.
	errored := false
	for _, d := range diags {
		errored = errored || d.Code == entry.CodeRegistrationError
	}
	for _, n := range nodes {
		program, _ := n.Attributes["program"].(string)
		every := true
		for _, mode := range []string{"base", "extra"} {
			p, ok := modes[mode][program]
			every = every && ok && p.Panic != ""
		}
		if every && !errored && n.Attributes["handler"] != entry.HandlerUnproven {
			t.Errorf("%s: claimed with a handler, every run of %q panics", n.Identity, program)
		}
	}
	for _, d := range diags {
		if d.Code == entry.CodeRegistrationError {
			if p := modes["base"]["broken"]; p.Panic == "" {
				t.Errorf("%s: claimed a startup panic, cobra does not panic", d.Message)
			}
		}
	}
	t.Logf("cobra oracle: %d claimed commands, %d command comparisons, %d handler comparisons", len(nodes), compared, handlers)
}

// TestGoMCPOracle compares the Go MCP fixture's claims with the SDKs' own
// listings (GRAPHVEIN_GO_MCP_ORACLE names a directory with mcp-base.json
// and mcp-extra.json: go-sdk v1.9.0 ListTools over in-memory transports
// and mark3labs/mcp-go v1.7.0 ListTools over an in-process client, each
// tool called to see which handler answers). Every claimed tool must be
// listed by its server (a conditional one in the extra run, a
// runtime_changed one may be missing) with its title and hints, and a
// function handler must be the one that answers; a claimed startup panic
// must be one.
func TestGoMCPOracle(t *testing.T) {
	dir := os.Getenv("GRAPHVEIN_GO_MCP_ORACLE")
	if dir == "" {
		t.Skip("GRAPHVEIN_GO_MCP_ORACLE is not set")
	}
	type tool struct {
		Name        string `json:"name"`
		Title       string `json:"title"`
		AnnTitle    string `json:"annotations_title"`
		ReadOnly    *bool  `json:"read_only"`
		Destructive *bool  `json:"destructive"`
		Handler     string `json:"handler"`
	}
	type server struct {
		Server string `json:"server"`
		Dir    string `json:"dir"`
		Panic  string `json:"panic"`
		Tools  []tool `json:"tools"`
	}
	modes := map[string]map[string]server{}
	for _, mode := range []string{"base", "extra"} {
		data, err := os.ReadFile(filepath.Join(dir, "mcp-"+mode+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var list []server
		if err := json.Unmarshal(data, &list); err != nil {
			t.Fatal(err)
		}
		modes[mode] = map[string]server{}
		for _, s := range list {
			modes[mode][s.Server] = s
		}
	}
	nodes, _, diags := entryGoRecords(t, "entry-go-mcp")
	// A startup panic names the tool: every registration of that name in
	// that file belongs to a server that panics.
	errored := map[string]bool{}
	for _, d := range diags {
		if d.Code == entry.CodeRegistrationError {
			errored[d.File+":"+strings.SplitN(strings.SplitN(d.Message, "tool \"", 2)[1], "\"", 2)[0]] = true
		}
	}
	compared, handlers, skipped, shadowed := 0, 0, 0, 0
	for _, n := range nodes {
		a := n.Attributes
		pkgDir := filepath.ToSlash(filepath.Dir(n.File))
		if a["scope"] == "test" || pkgDir == "oldsdk" {
			// The test server is not listed by the driver; oldsdk needs
			// go-sdk v0.2.0 (checked by a scratch probe, not this driver).
			skipped++
			continue
		}
		// The server is the one the registering function builds, else the
		// package's NewServer (helpers it calls).
		owner := strings.SplitN(n.QualifiedName, ".", 2)[0]
		srv := pkgDir + "." + owner
		if _, ok := modes["base"][srv]; !ok {
			srv = pkgDir + ".NewServer"
		}
		name := a["name"].(string)
		label := srv + " " + name
		if errored[n.File+":"+name] {
			for _, mode := range []string{"base", "extra"} {
				if modes[mode][srv].Panic == "" {
					t.Errorf("%s: claimed a startup panic, the SDK does not panic", label)
				}
			}
			compared++
			continue
		}
		conditional, _ := a["conditional"].(bool)
		changed, _ := a["runtime_changed"].(bool)
		panicked := 0
		for _, mode := range []string{"base", "extra"} {
			s, ok := modes[mode][srv]
			if ok && s.Panic != "" {
				// A run that panics serves nothing and decides nothing
				// about presence (round 0's rule, design record D7).
				panicked++
				continue
			}
			if !ok {
				t.Errorf("%s: claimed, the SDK lists no server", label)
				continue
			}
			var found *tool
			for i := range s.Tools {
				if s.Tools[i].Name == name {
					found = &s.Tools[i]
				}
			}
			if found == nil {
				if !changed && (!conditional || mode == "extra") {
					t.Errorf("%s: claimed, the SDK does not list it (%s run)", label, mode)
				}
				continue
			}
			compared++
			if title, ok := a["title"].(string); ok && found.Title != title && !(found.Title == "" && found.AnnTitle == title) {
				t.Errorf("%s: title %q, the SDK %q / %q", label, title, found.Title, found.AnnTitle)
			}
			for key, got := range map[string]*bool{"read_only": found.ReadOnly, "destructive": found.Destructive} {
				if want, ok := a[key].(bool); ok && (got == nil || *got != want) {
					t.Errorf("%s: %s %v, the SDK %v", label, key, want, got)
				}
			}
			if a["handler"] == entry.HandlerFunction {
				hdir, qualified := goHandlerName(a["handler_identity"].(string))
				if hdir != s.Dir || found.Handler != qualified {
					t.Errorf("%s: handler %s %s, the SDK runs %q", label, hdir, qualified, found.Handler)
				}
				handlers++
			}
			if a["shadowed"] == true {
				// The shadowing registration (a later one of the name in
				// the same function) is the one the SDK runs.
				ok := false
				for _, m := range nodes {
					if m.Identity != n.Identity && m.File == n.File && m.Attributes["name"] == name && m.Attributes["handler"] == entry.HandlerFunction &&
						strings.SplitN(m.QualifiedName, ".", 2)[0] == owner {
						_, q := goHandlerName(m.Attributes["handler_identity"].(string))
						ok = ok || q == found.Handler
					}
				}
				if !ok {
					t.Errorf("%s: claimed shadowed, but the SDK runs %q, no later registration's handler", label, found.Handler)
				}
				shadowed++
			}
		}
		if panicked == 2 && a["handler"] != entry.HandlerUnproven {
			t.Errorf("%s: claimed with a handler, every run panics", label)
		}
	}
	t.Logf("Go MCP oracle: %d claimed tools (%d skipped: test scope, oldsdk), %d comparisons, %d handler comparisons, %d shadowed verdicts", len(nodes), skipped, compared, handlers, shadowed)
}

// TestGoClosedOracle compares the claims on the closed-world probes
// (entry-go-closed, T104 EGO Revision 2) with cobra's and the Go MCP SDKs'
// own listings. GRAPHVEIN_GO_CLOSED_ORACLE names a directory with
// closed-base.json and closed-extra.json: the scratch drivers' dumps (base
// without cgo, extra with ENTRY_FIXTURE_EXTRA and cgo; ca14 built with its
// replaced cobra v1.1.3, ma14 with go-sdk v0.2.0). Every claimed command
// and tool must be served in every run that serves at all (a conditional
// one in the extra run, a runtime_changed tool may be missing), with its
// attributes, handler and implicit commands; a run that panics must be
// explained by a claimed panic or by a registration claimed without a
// handler; a claimed panic must name the registration that panics; the
// registrations the rows treat as dead must not be served.
func TestGoClosedOracle(t *testing.T) {
	dir := os.Getenv("GRAPHVEIN_GO_CLOSED_ORACLE")
	if dir == "" {
		t.Skip("GRAPHVEIN_GO_CLOSED_ORACLE is not set")
	}
	type command struct {
		Path       []string `json:"path"`
		Aliases    []string `json:"aliases"`
		Hidden     bool     `json:"hidden"`
		Deprecated bool     `json:"deprecated"`
		Runnable   bool     `json:"runnable"`
		Handler    string   `json:"handler"`
	}
	type tool struct {
		Name        string `json:"name"`
		Title       string `json:"title"`
		AnnTitle    string `json:"annotations_title"`
		ReadOnly    *bool  `json:"read_only"`
		Destructive *bool  `json:"destructive"`
		Handler     string `json:"handler"`
	}
	type dump struct {
		Key      string    `json:"key"`
		Kind     string    `json:"kind"`
		Panic    string    `json:"panic"`
		Commands []command `json:"commands"`
		Defaults []string  `json:"defaults"`
		Tools    []tool    `json:"tools"`
	}
	modes := map[string]map[string][]dump{}
	for _, mode := range []string{"base", "extra"} {
		data, err := os.ReadFile(filepath.Join(dir, "closed-"+mode+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var list []dump
		if err := json.Unmarshal(data, &list); err != nil {
			t.Fatal(err)
		}
		modes[mode] = map[string][]dump{}
		for _, e := range list {
			modes[mode][e.Key] = append(modes[mode][e.Key], e)
		}
	}
	// GRAPHVEIN_GO_CLOSED_FIXTURE names another fixture of Go modules to
	// compare the same way (entry-go-grammar, entry-go-toolchain,
	// entry-go-deps).
	fixture := os.Getenv("GRAPHVEIN_GO_CLOSED_FIXTURE")
	if fixture == "" {
		fixture = "entry-go-closed"
	}
	nodes, _, diags := entryGoRecords(t, fixture)
	probe := func(file string) string { return strings.SplitN(filepath.ToSlash(file), "/", 2)[0] }
	keyOf := func(n contract.Node) string {
		if program, ok := n.Attributes["program"].(string); ok {
			return probe(n.File) + "|" + program
		}
		return probe(n.File) + "|" + strings.SplitN(n.QualifiedName, ".TOOL", 2)[0]
	}
	// A run that panics serves nothing; it must be explained by a claimed
	// panic of that program or server, or by a registration claimed
	// without a handler (a check not proven to pass) whose name the panic
	// gives.
	explained := func(key, panicText string) bool {
		for _, d := range diags {
			if d.Code == entry.CodeRegistrationError && probe(d.File) == strings.SplitN(key, "|", 2)[0] {
				return true
			}
		}
		for _, n := range nodes {
			name, _ := n.Attributes["name"].(string)
			if keyOf(n) == key && n.Attributes["handler"] == entry.HandlerUnproven && name != "" &&
				(strings.Contains(panicText, `"`+name+`"`) || strings.Contains(panicText, `'`+name+`'`) || strings.Contains(panicText, " "+name+"'")) {
				return true
			}
		}
		return false
	}
	serving := func(mode, key string) []dump {
		var out []dump
		for _, e := range modes[mode][key] {
			if e.Panic != "" {
				if !explained(key, e.Panic) {
					t.Errorf("%s (%s run): the program panics, no claim explains it: %s", key, mode, e.Panic)
				}
				continue
			}
			out = append(out, e)
		}
		return out
	}
	compared, handlers, changedMissing, skipped, unbuilt := 0, 0, 0, 0, 0
	for _, n := range nodes {
		a := n.Attributes
		key := keyOf(n)
		if a["scope"] == "test" {
			// A test file's own servers are not run by the driver (test
			// functions take a *testing.T).
			skipped++
			continue
		}
		if _, ok := modes["base"][key]; !ok && len(modes["base"][probe(n.File)+"|*"]) > 0 {
			// The probe's package initialization ends every run before
			// any call (a panic in an init function): nothing is served;
			// a claim with a handler must be explained by it.
			for _, e := range modes["base"][probe(n.File)+"|*"] {
				if a["handler"] == entry.HandlerFunction && !explained(key, e.Panic) {
					t.Errorf("%s: claimed with a handler, the package initialization ends every run: %s", n.Identity, e.Panic)
				}
			}
			skipped++
			continue
		}
		if _, ok := modes["base"][key]; !ok && len(modes["base"][probe(n.File)+"|-"]) > 0 {
			// The probe does not build (a version no proxy serves, the
			// toolchain probe of a release that was not read): the oracle
			// has no truth for it.
			unbuilt++
			continue
		}
		if _, ok := modes["base"][key]; !ok {
			t.Errorf("%s: claimed, but no driver runs %s", n.Identity, key)
			continue
		}
		conditional, _ := a["conditional"].(bool)
		changed, _ := a["runtime_changed"].(bool)
		if unknown, _ := a["runtime_changed_unknown"].(bool); unknown {
			// Hooks or listing middleware may change the listing (not
			// proven either way): judged as a change.
			changed = true
		}
		label := key + " " + n.Identity
		for _, mode := range []string{"base", "extra"} {
			entries := serving(mode, key)
			if len(entries) == 0 {
				skipped++
				continue
			}
			if n.Kind == entry.KindCommand {
				var cmdPath []string
				for _, p := range a["path"].([]any) {
					cmdPath = append(cmdPath, p.(string))
				}
				e := entries[0]
				var found *command
				for i := range e.Commands {
					if slices.Equal(e.Commands[i].Path, cmdPath) || len(cmdPath) == 0 && len(e.Commands[i].Path) == 0 {
						found = &e.Commands[i]
					}
				}
				if found == nil {
					if !conditional || mode == "extra" {
						t.Errorf("%s: claimed, cobra does not serve it (%s run)", label, mode)
					}
					continue
				}
				compared++
				if a["hidden_unknown"] != true && a["hidden"] != found.Hidden {
					t.Errorf("%s: hidden %v, cobra %v", label, a["hidden"], found.Hidden)
				}
				if a["deprecated_unknown"] != true && a["deprecated"] != found.Deprecated {
					t.Errorf("%s: deprecated %v, cobra %v", label, a["deprecated"], found.Deprecated)
				}
				if a["runnable_unknown"] != true && a["runnable"] != found.Runnable {
					t.Errorf("%s: runnable %v, cobra %v", label, a["runnable"], found.Runnable)
				}
				if a["aliases_unknown"] != true {
					var aliases []string
					for _, x := range a["aliases"].([]any) {
						aliases = append(aliases, x.(string))
					}
					if !slices.Equal(aliases, found.Aliases) {
						t.Errorf("%s: aliases %v, cobra %v", label, aliases, found.Aliases)
					}
				}
				if a["handler"] == entry.HandlerFunction {
					hdir, name := goHandlerName(a["handler_identity"].(string))
					// The runtime name is the import path: the module
					// path for a module's root package.
					pkgs := []string{path.Base(hdir)}
					for d := hdir; d != "." && d != "/"; d = path.Dir(d) {
						if data, err := os.ReadFile(filepath.Join("../../../testdata/fixtures", fixture, d, "go.mod")); err == nil {
							pkgs = append(pkgs, path.Base(strings.Fields(string(data))[1]))
							break
						}
					}
					ok := false
					for _, pkg := range pkgs {
						ok = ok || strings.HasSuffix(found.Handler, "/"+pkg+"."+name)
					}
					if !ok {
						t.Errorf("%s: handler %s.%s, cobra runs %s", label, pkgs[0], name, found.Handler)
					}
					handlers++
				}
				if list, ok := a["default_commands"].([]any); ok && len(cmdPath) == 0 {
					var claimed []string
					for _, x := range list {
						claimed = append(claimed, x.(string))
					}
					sort.Strings(claimed)
					got := append([]string(nil), e.Defaults...)
					sort.Strings(got)
					if !slices.Equal(claimed, got) && !(len(claimed) == 0 && len(got) == 0) {
						t.Errorf("%s: default_commands %v, cobra %v", label, claimed, got)
					}
				}
				continue
			}
			name := a["name"].(string)
			var found *tool
			for _, e := range entries {
				for i := range e.Tools {
					x := &e.Tools[i]
					if x.Name != name {
						continue
					}
					if found == nil || a["handler"] == entry.HandlerFunction {
						// Several servers under one function: the one
						// whose handler matches is the claim's.
						if a["handler"] != entry.HandlerFunction || strings.HasSuffix(a["handler_identity"].(string), "#"+x.Handler) {
							found = x
						} else if found == nil {
							found = x
						}
					}
				}
			}
			if found == nil {
				switch {
				case changed:
					changedMissing++
				case !conditional || mode == "extra":
					t.Errorf("%s: claimed, the SDK does not list it (%s run)", label, mode)
				}
				continue
			}
			compared++
			if title, ok := a["title"].(string); ok && found.Title != title && !(found.Title == "" && found.AnnTitle == title) {
				t.Errorf("%s: title %q, the SDK %q / %q", label, title, found.Title, found.AnnTitle)
			}
			for k, got := range map[string]*bool{"read_only": found.ReadOnly, "destructive": found.Destructive} {
				if want, ok := a[k].(bool); ok && (got == nil || *got != want) {
					t.Errorf("%s: %s %v, the SDK %v", label, k, want, got)
				}
			}
			if a["handler"] == entry.HandlerFunction {
				if _, qualified := goHandlerName(a["handler_identity"].(string)); found.Handler != qualified {
					t.Errorf("%s: handler %s, the SDK runs %q", label, qualified, found.Handler)
				}
				handlers++
			}
		}
	}
	// A claimed panic names the registration that panics.
	panics := 0
	for _, d := range diags {
		if d.Code != entry.CodeRegistrationError {
			continue
		}
		quoted := strings.SplitN(strings.SplitN(d.Message, `"`, 2)[1], `"`, 2)[0]
		found := false
		for _, mode := range []string{"base", "extra"} {
			for key, list := range modes[mode] {
				if !strings.HasPrefix(key, probe(d.File)+"|") {
					continue
				}
				for _, e := range list {
					found = found || strings.Contains(e.Panic, `"`+quoted+`"`) || strings.Contains(e.Panic, " "+quoted+"'") || strings.Contains(e.Panic, "'"+quoted+"'")
				}
			}
		}
		if !found {
			t.Errorf("%s: claimed panic %q, no run panics there", d.File, d.Message)
		}
		panics++
	}
	// Registrations the rows treat as dead (after the root event) are not
	// served.
	absent := map[string][]string{"ca6|ca6": {"late"}, "ca6|other": {"last"}, "ma7|RunSDK": {"late"}, "ma7|RunHelper": {"after"}, "ma7|RunM3": {"late"}}
	for key, names := range absent {
		for _, mode := range []string{"base", "extra"} {
			for _, e := range modes[mode][key] {
				for _, n := range names {
					for _, c := range e.Commands {
						if len(c.Path) > 0 && c.Path[len(c.Path)-1] == n {
							t.Errorf("%s: %q is not claimed (dead), but cobra serves it (%s run)", key, n, mode)
						}
					}
					for _, x := range e.Tools {
						if x.Name == n {
							t.Errorf("%s: %q is not claimed (dead), but the SDK lists it (%s run)", key, n, mode)
						}
					}
				}
			}
		}
	}
	t.Logf("closed oracle: %d claimed nodes, %d comparisons, %d handler comparisons, %d panics, %d runtime_changed tools not listed, %d mode skips (the program panics), %d claims of probes that do not build", len(nodes), compared, handlers, panics, changedMissing, skipped, unbuilt)
}

// stringsOf reads a stored list of strings.
func stringsOf(v any) []string {
	var out []string
	switch list := v.(type) {
	case []string:
		return list
	case []any:
		for _, x := range list {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}
