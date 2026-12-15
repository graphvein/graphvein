package entrypy_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/index/entrypy/pyr0"
)

// TestEntryPyMainGuard is the process-entry guard class (GPY-7, PYG-282;
// the TypeScript adjudication's `require.main === module` finding): a
// registration under `if __name__ == "__main__":` runs only in the program
// whose main module is that file; a program that imports the module (a
// console script naming it, a `-m` of another module) never makes it and
// claims nothing for it, never `conditional`; a test of the main module
// in a form outside the decided ones makes the program claim nothing.
func TestEntryPyMainGuard(t *testing.T) {
	guarded := `import click


@click.group()
def cli():
    pass


@cli.command("a")
def first():
    print("a")


if __name__ == "__main__":
    @cli.command("m")
    def only_main():
        print("m")

    cli()
`
	cases := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"script-imports-guarded", map[string]string{"p/__init__.py": "", "p/cli.py": guarded,
			"pyproject.toml": pyr0.ProgramsProject + "\n[project.scripts]\npcli = \"p.cli:cli\"\n"},
			[]string{"pcli|p/cli.py|cmd []|none", "pcli|p/cli.py|cmd [a]|first", "|p/cli.py|cmd []|none", "|p/cli.py|cmd [a]|first",
				"|p/cli.py|cmd [m]|only_main"}},
		{"reversed-operands", map[string]string{"p/__init__.py": "", "p/cli.py": strings.Replace(guarded, `__name__ == "__main__"`, `"__main__" == __name__`, 1)},
			[]string{"|p/cli.py|cmd []|none", "|p/cli.py|cmd [a]|first", "|p/cli.py|cmd [m]|only_main"}},
		{"negated-else", map[string]string{"p/__init__.py": "", "p/cli.py": strings.Replace(guarded, "if __name__ == \"__main__\":\n", "if __name__ != \"__main__\":\n    pass\nelse:\n", 1)},
			// The else branch of a `!=` test is a main guard as well (the
			// recovery row of the round-0 probe cls-guard-ne).
			[]string{"|p/cli.py|cmd []|none", "|p/cli.py|cmd [a]|first", "|p/cli.py|cmd [m]|only_main"}},
		{"main-imports-guarded", map[string]string{"p/__init__.py": "", "p/cli.py": guarded,
			"p/__main__.py": "from p.cli import cli\n\nif __name__ == \"__main__\":\n    cli()\n"},
			[]string{"|p/__main__.py|cmd []|none", "|p/__main__.py|cmd [a]|first", "|p/cli.py|cmd []|none", "|p/cli.py|cmd [a]|first",
				"|p/cli.py|cmd [m]|only_main"}},
		{"spec-form-unknown", map[string]string{"p/__init__.py": "", "p/cli.py": strings.Replace(guarded, `if __name__ == "__main__":`, `if __spec__ is None:`, 1),
			"p/__main__.py": "from p.cli import cli\n\nif __name__ == \"__main__\":\n    cli()\n"},
			nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := pyr0.ProgramRecords(t, c.files, true, true)
			if !slices.Equal(got, c.want) {
				t.Errorf("records\n got %q\nwant %q", got, c.want)
			}
		})
	}
}

// TestEntryPyFactTier checks the fact tier on a locked project: commands
// exist as facts with their dispatch unproven (EA-6), tools with their
// handler; the inferred tier adds the command handlers.
func TestEntryPyFactTier(t *testing.T) {
	files := map[string]string{"p/__init__.py": "", "p/cli.py": `import typer

app = typer.Typer()


@app.command()
def hello(name: str = typer.Argument(..., help="who")):
    print(name)


@app.command()
def bye(execute: bool = typer.Option(False, "--execute", help="really")) -> None:
    print("bye")
`, "p/server.py": `from fastmcp import FastMCP

mcp = FastMCP("p")


@mcp.tool
def add(a: int, b: int = 1) -> int:
    return a + b


if __name__ == "__main__":
    mcp.run()
`, "pyproject.toml": pyr0.ProgramsProject + "\n[project.scripts]\npcli = \"p.cli:app\"\n"}
	// The fact tier is checked with the Python fact tier switched on (as
	// shipped it is off: TestEntryPyInferredOnly).
	defer entry.SetPythonFactTier(true)()
	fact := pyr0.ProgramRecords(t, files, true, false)
	want := []string{"pcli|p/cli.py|cmd []|unproven", "pcli|p/cli.py|cmd [bye]|unproven", "pcli|p/cli.py|cmd [hello]|unproven", "|p/server.py|tool add|add"}
	if !slices.Equal(fact, want) {
		t.Errorf("fact tier\n got %q\nwant %q", fact, want)
	}
	inferred := pyr0.ProgramRecords(t, files, true, true)
	want = []string{"pcli|p/cli.py|cmd []|none", "pcli|p/cli.py|cmd [bye]|bye", "pcli|p/cli.py|cmd [hello]|hello", "|p/server.py|tool add|add"}
	if !slices.Equal(inferred, want) {
		t.Errorf("inferred tier\n got %q\nwant %q", inferred, want)
	}
	// Without the lock the pin is a range inside one line: EA-2 only.
	if got := pyr0.ProgramRecords(t, files, false, false); len(got) != 0 {
		t.Errorf("fact tier without a lock claims %q", got)
	}
}

// TestEntryPyTraceDir indexes the directory PY_TRACE_DIR (a manual aid to
// read a corpus subset; skipped otherwise) and logs the pass's trace.
func TestEntryPyTraceDir(t *testing.T) {
	dir := os.Getenv("PY_TRACE_DIR")
	if dir == "" {
		t.Skip("PY_TRACE_DIR not set")
	}
	defer entry.SetPythonTrace(func(l string) { t.Log(l) })()
	// The inferred tier table as shipped: fact records (refined or not)
	// and inferred-only records, with their handler edges.
	pyr0.Shipped = true
	defer func() { pyr0.Shipped = false }()
	nodes, edges, _ := pyr0.RecordsAt(t, dir)
	counts := map[string]int{}
	for _, n := range nodes {
		tier := "fact"
		if n.Attributes["tier"] == entry.TierInferred {
			tier = "inferred"
		} else if _, refined := entry.Refinement(n); refined {
			tier = "refined"
		}
		counts[n.Kind+" "+tier]++
		t.Log("RECORD", tier, n.Identity, n.Attributes["handler"])
	}
	for _, e := range edges {
		if e.Kind == entry.EdgeExposesCommand || e.Kind == entry.EdgeExposesTool {
			counts[e.Kind+" "+e.Provenance]++
		}
	}
	t.Log("COUNTS", counts)
}

// TestEntryPyInferredOnly checks Python as shipped (no fact tier,
// entry.SetPythonFactTier): the records of the locked project of
// TestEntryPyFactTier are all inferred, without a refinement, each naming
// EA-3 and EA-7, with the content the inferred tier gives them.
func TestEntryPyInferredOnly(t *testing.T) {
	files := map[string]string{"p/__init__.py": "", "p/cli.py": `import typer

app = typer.Typer()


@app.command()
def hello(name: str = typer.Argument(..., help="who")):
    print(name)


@app.command()
def bye() -> None:
    print("bye")
`, "pyproject.toml": pyr0.ProgramsProject + "\n[project.scripts]\npcli = \"p.cli:app\"\n"}
	pyr0.Shipped = true
	defer func() { pyr0.Shipped = false }()
	root := t.TempDir()
	all := map[string]string{"uv.lock": pyr0.ProgramsLock}
	for k, v := range files {
		all[k] = v
	}
	for name, src := range all {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	nodes, edges, _ := pyr0.RecordsAt(t, root)
	want := map[string]float64{}
	if got := pyr0.RecordLines(nodes, true); !slices.Equal(got, []string{"pcli|p/cli.py|cmd []|none", "pcli|p/cli.py|cmd [bye]|bye", "pcli|p/cli.py|cmd [hello]|hello"}) {
		t.Errorf("records %q", got)
	}
	for _, n := range nodes {
		assumes, _ := n.Attributes["assumes"].([]any)
		if _, refined := entry.Refinement(n); refined || n.Attributes["tier"] != entry.TierInferred ||
			!slices.Contains(assumes, any("EA-3")) || !slices.Contains(assumes, any("EA-7")) {
			t.Errorf("%s: a fact, refined, or not naming EA-3 and EA-7: %v", n.Identity, n.Attributes)
		}
		c, band := pyBand(t, "typer", assumes)
		if n.Attributes["evidence"] != band {
			t.Errorf("%s: band %v, want %s (entry.PythonInferred)", n.Identity, n.Attributes["evidence"], band)
		}
		want[n.Identity] = c
	}
	for _, e := range edges {
		if (e.Kind == entry.EdgeExposesCommand || e.Kind == entry.EdgeExposesTool) && (e.Provenance != "inferred" || e.Confidence != want[e.Target]) {
			t.Errorf("edge %s %s -> %s: provenance %s, confidence %v (want inferred, %v)", e.Kind, e.Source, e.Target, e.Provenance, e.Confidence, want[e.Target])
		}
	}
}

// pyBand is the confidence and evidence band an inferred record of family
// naming the sets assumes takes from the shipped table (entry.PythonInferred):
// the lowest confidence and the weakest band of its sets' rows.
func pyBand(t *testing.T, family string, assumes []any) (float64, string) {
	t.Helper()
	rank := map[string]int{entry.EvidenceUnchecked: 0, entry.EvidenceLimited: 1, entry.EvidenceChecked: 2}
	c, band := 1.0, entry.EvidenceChecked
	for _, x := range assumes {
		found := false
		for _, f := range entry.PythonInferred {
			if f.Family != family || f.Set != x {
				continue
			}
			found = true
			fc, fb, ok := f.Band()
			if !ok {
				t.Fatalf("%s %s withheld", family, x)
			}
			c = min(c, fc)
			if rank[fb] < rank[band] {
				band = fb
			}
		}
		if !found {
			t.Fatalf("no PythonInferred row for %s %v", family, x)
		}
	}
	return c, band
}
