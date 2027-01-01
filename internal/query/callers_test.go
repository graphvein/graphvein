package query_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/query"
	"github.com/graphvein/graphvein/internal/store/sqlite"
	"github.com/graphvein/graphvein/internal/traverse"
)

// TestMain closes the shared compilation cache after the tests.
func TestMain(m *testing.M) { os.Exit(parsetest.Main(m)) }

// ask indexes a fixture and runs one command on it.
func ask(t *testing.T, fixture, command, term string) query.Response {
	t.Helper()
	return askDeep(t, fixture, command, term, 1)
}

func askDeep(t *testing.T, fixture, command, term string, depth int) query.Response {
	t.Helper()
	ctx := context.Background()
	root, err := filepath.Abs("../../testdata/fixtures/" + fixture)
	if err != nil {
		t.Fatal(err)
	}
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var stream bytes.Buffer
	if _, err := index.Emit(ctx, root, s, &stream, index.Options{Repository: "fixture", GeneratedAt: "2026-12-30T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}); err != nil {
		t.Fatal(err)
	}
	if err := ingest.Stream(ctx, &stream, s); err != nil {
		t.Fatal(err)
	}
	out, err := query.Execute(ctx, s, query.Options{Command: command, Term: term, Root: root, Repository: "fixture", Depth: depth})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func reached(out query.Response) []string {
	var ids []string
	for _, r := range out.Results {
		ids = append(ids, r.Node.Identity)
	}
	return ids
}

// TestCallersOfProcedure asks for a remote procedure by the path clients
// call: its calls and the code that makes them (langfuse gap 6).
func TestCallersOfProcedure(t *testing.T) {
	out := ask(t, "trpc", "callers", "post.byId")
	if out.Target == nil || out.Target.Kind != "rpc_procedure" {
		t.Fatalf("target %+v, error %q", out.Target, out.Error)
	}
	kinds := map[string]bool{}
	for _, r := range out.Results {
		kinds[r.Node.Kind] = true
	}
	if !kinds["rpc_call"] || !kinds["function"] {
		t.Errorf("results %v", reached(out))
	}
}

// TestCallersOfConstructor answers with the callers of the class.
func TestCallersOfConstructor(t *testing.T) {
	want := []string{"function:src/created.ts#create", "route:src/routes.ts#GET%20%2Fa", "variable:src/created.ts#mailer"}
	for _, term := range []string{"Mailer", "Mailer.constructor"} {
		out := ask(t, "ts-callers", "callers", term)
		if got := reached(out); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", term, got, want)
		}
		if out.CallsNotRead == nil || out.CallsNotRead.Calls != 4 || out.CallsNotRead.Files != 1 {
			t.Errorf("%s: calls not read %+v", term, out.CallsNotRead)
		}
	}
}

// TestHandedOver lists where a function is handed over as a value, apart
// from its callers (gitea gap 3).
func TestHandedOver(t *testing.T) {
	out := ask(t, "go-callers", "callers", "home")
	if len(out.Results) != 0 {
		t.Errorf("callers %v", reached(out))
	}
	var texts []string
	for _, h := range out.HandedOver {
		texts = append(texts, h.Text())
	}
	want := []string{"handed to server.hook in register, main.go:45", "handed to r.Get in register, main.go:46", "handed to web.Handler in register, main.go:49", "handed over in register, main.go:50",
		"handed over in register, main.go:53", "handed to Handle in register, main.go:55"}
	if !slices.Equal(texts, want) {
		t.Errorf("%q, want %q", texts, want)
	}
}

// TestPossiblyMissingCallers names the unresolved calls of the target's name.
func TestPossiblyMissingCallers(t *testing.T) {
	out := ask(t, "ts-callers", "callers", "Store.shown")
	if len(out.Results) != 0 || out.PossiblyMissingCallers != 1 || out.PossiblyMissingCallSites[0].File != "src/private.js" {
		t.Errorf("results %v, sites %+v", reached(out), out.PossiblyMissingCallSites)
	}
}

// TestCreatedClass is row WK-1: creating a class runs its constructor, not
// what its fields hold, and a file that calls a function is not what the
// files that import it use.
func TestCreatedClass(t *testing.T) {
	ends := func(out query.Response) map[string]string {
		texts := map[string]string{}
		for _, e := range out.Ends {
			texts[e.Node] = e.Text
		}
		return texts
	}
	for _, c := range []struct {
		term string
		want []string
	}{
		{"writeMovie", []string{"class:src/classes.ts#Radarr", "method:src/classes.ts#Plain.save"}},
		{"flag", []string{"file:src/start.ts#src%2Fstart.ts"}},
		{"Radarr.constructor", []string{"function:src/server.ts#radarr", "route:src/server.ts#GET%20%2Fradarr"}},
		// The class makes the call too, and what creates it calls the
		// constructor all the same.
		{"writeLog", []string{"class:src/classes.ts#Twice", "method:src/classes.ts#Plain.constructor", "method:src/classes.ts#Radarr.constructor", "method:src/classes.ts#Twice.constructor",
			"function:src/server.ts#plain", "function:src/server.ts#radarr", "function:src/server.ts#twice",
			"route:src/server.ts#GET%20%2Fplain", "route:src/server.ts#GET%20%2Fradarr", "route:src/server.ts#GET%20%2Ftwice"}},
	} {
		out := askDeep(t, "ts-created", "impact", c.term, 5)
		if got := reached(out); !slices.Equal(got, c.want) {
			t.Errorf("impact %s: %v, want %v", c.term, got, c.want)
		}
		if c.term == "writeMovie" && ends(out)["class:src/classes.ts#Radarr"] != traverse.FieldsEndText {
			t.Errorf("the class ends the walk without a word: %+v", out.Ends)
		}
	}
	// Row NX-4: a class that inherits the constructor.
	if got := ends(ask(t, "ts-created", "callers", "Plain.constructor"))["method:src/classes.ts#Plain.constructor"]; got != query.InheritedEndText(1, "Plain") {
		t.Errorf("callers of an inherited constructor: %q", got)
	}
	// A file that is asked for is followed to the files that import it.
	if got := reached(askDeep(t, "ts-created", "impact", "src/start.ts", 1)); !slices.Contains(got, "file:src/main.ts#src%2Fmain.ts") {
		t.Errorf("impact of a file: %v", got)
	}
}

// TestCallersEnds: a walk that ends at a constant says so.
func TestCallersEnds(t *testing.T) {
	out := ask(t, "ts-callers", "callers", "Mailer")
	want := "variable:src/created.ts#mailer"
	if !slices.ContainsFunc(out.Ends, func(e query.End) bool { return e.Node == want && e.Text == query.CallersEndText }) {
		t.Errorf("no end line for %s: %+v", want, out.Ends)
	}
}

// TestMissingCallersNames: `new x.Db()` names the class of a constructor, and
// a call record has no callers that a name could find.
func TestMissingCallersNames(t *testing.T) {
	class, constructor := ask(t, "ts-callers", "callers", "Mailer"), ask(t, "ts-callers", "callers", "Mailer.constructor")
	if class.PossiblyMissingCallers != 1 || constructor.PossiblyMissingCallers != 1 {
		t.Errorf("possibly missing: class %d, constructor %d", class.PossiblyMissingCallers, constructor.PossiblyMissingCallers)
	}
	record := ask(t, "trpc", "callers", "rpc_call:app/src/client/hooks.tsx#Posts.RPC%20api.post.byId.useSuspenseQuery")
	if record.Target == nil || record.Target.Kind != "rpc_call" || record.PossiblyMissingCallers != 0 {
		t.Errorf("a call record: %+v, %d possibly missing callers", record.Target, record.PossiblyMissingCallers)
	}
}
