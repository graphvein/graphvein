package entrypy_test

import (
	"os"
	"slices"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/index/entrypy/pyr0"
)

// TestEntryPyRecoveryRows checks that the round-0 probes of the recovery
// rows claim what the oracle observed (claim file
// docs/contract/claims/entry-python.md: the reach of a reflective form,
// the main guard with `!=`, Annotated typer parameters and exit
// callbacks, the API audit's no-effect methods): TestEntryRound0Py checks
// that no claim is wrong; this test that the claims are made. The probes
// pin ranges inside one line (EA-2): the inferred tier by the override.
func TestEntryPyRecoveryRows(t *testing.T) {
	cases := []struct {
		fixture string
		want    []string
		// names is an assumption every record must name.
		names string
	}{
		// The namespace forms sit in a coroutine nothing awaits: reached
		// only through a call the pass cannot follow (EA-5).
		{"cls-reflective-unrun", []string{"|p/server.py|tool a|a"}, ""},
		// A membership test reaches no module; the branches it decides
		// are conditional.
		{"cls-reflective-membership", []string{"pcli|p/cli.py|cmd []|none", "pcli|p/cli.py|cmd [a]|a", "pcli|p/cli.py|cmd [b]|b conditional",
			"pcli|p/cli.py|cmd [x]|x conditional"}, ""},
		{"cls-guard-ne", []string{"|p/cli.py|cmd []|none", "|p/cli.py|cmd [a]|first", "|p/cli.py|cmd [m]|only_main", "|p/other.py|cmd []|none",
			"|p/other.py|cmd [o]|other"}, ""},
		{"cls-typer-annotated", []string{"pcli|p/cli.py|cmd []|none", "pcli|p/cli.py|cmd [bye]|bye", "pcli|p/cli.py|cmd [hello]|hello"}, ""},
		// A no-effect method's arguments are not checked: what follows the
		// call is conditional.
		{"cls-noeffect-click", []string{"pcli|p/cli.py|cmd []|none conditional", "pcli|p/cli.py|cmd [a]|a conditional"}, ""},
		{"cls-noeffect-mcp", []string{"|p/server.py|tool a|a conditional"}, ""},
		{"cls-noeffect-fastmcp", []string{"|p/server.py|tool a|a conditional"}, ""},
		// Outside the accepted forms (a default inside Annotated, typer's
		// parameter info twice): the check is undecided, every handler of
		// the program unproven (typer raises while building them).
		// The optional typer parameter row (`T | None`, `Optional[T]`).
		{"cls-typer-optional", []string{"pcli|p/cli.py|cmd []|none", "pcli|p/cli.py|cmd [bye]|bye", "pcli|p/cli.py|cmd [hello]|hello"}, ""},
		// The reach rows: a literal import of a module outside the
		// repository, the namespace of a fresh standard-library object
		// built from literals.
		{"cls-reach-import-literal", []string{"pcli|p/cli.py|cmd []|none", "pcli|p/cli.py|cmd [a]|a"}, ""},
		{"cls-reach-fresh-dict", []string{"pcli|p/cli.py|cmd []|none", "pcli|p/cli.py|cmd [a]|a"}, ""},
		// A literal import of a repository module reaches the program.
		{"cls-reach-import-repo", nil, ""},
		// Startup reflection on targets the pass cannot identify (rows
		// EPY-R1..EPY-R4): EA-1; the near misses name what the claims
		// depend on and refuse.
		{"cls-reflect-modules", []string{"pcli|p/cli.py|cmd []|none", "pcli|p/cli.py|cmd [a]|a", "pcli|p/cli.py|cmd [b]|b"}, "EA-1"},
		{"cls-reflect-modules-claims", nil, ""},
		{"cls-reflect-hook", []string{"|p/__main__.py|tool a|a"}, "EA-1"},
		{"cls-reflect-hook-claims", nil, ""},
		{"cls-reflect-exec", []string{"|p/__main__.py|tool a|a"}, "EA-1"},
		{"cls-reflect-globals", []string{"pcli|p/cli.py|cmd []|none", "pcli|p/cli.py|cmd [bye]|bye", "pcli|p/cli.py|cmd [hello]|hello",
			"pcli|p/cli.py|cmd [stay]|stay"}, "EA-1"},
		{"cls-reflect-globals-claims", nil, ""},
		// The inlined-helper row (EPY-W1): plain forms and, with code
		// around the call, EA-5 on the handler; the near misses keep the
		// handler unproven (or the name unknown).
		{"cls-wraps-asyncio", []string{"pcli|p/cli.py|cmd []|none", "pcli|p/cli.py|cmd [backfill]|backfill", "pcli|p/cli.py|cmd [plain]|plain"}, ""},
		{"cls-wraps-tracked", []string{"|p/__main__.py|tool list_flows|list_flows", "|p/__main__.py|tool login|login"}, "EA-5"},
		{"cls-wraps-click", []string{"pcli|p/cli.py|cmd []|none", "pcli|p/cli.py|cmd [other]|other", "pcli|p/cli.py|cmd [sync-items]|sync_items"}, ""},
		{"cls-wraps-fastmcp", []string{"|p/__main__.py|tool search|search"}, ""},
		{"cls-wraps-near", []string{"pcli|p/cli.py|cmd []|unproven", "pcli|p/cli.py|cmd [fifth]|unproven"}, ""},
		// click and typer never run a coroutine function's body.
		// typer and click parameter forms (EPY-P1..EPY-P4); the near
		// misses (Literal before typer 0.19, a secondary flag on a string
		// option) leave every handler unproven.
		{"cls-typer-path", []string{"pcli|p/cli.py|cmd []|none", "pcli|p/cli.py|cmd [build]|build", "pcli|p/cli.py|cmd [check]|check"}, ""},
		{"cls-typer-enum", []string{"pcli|p/cli.py|cmd []|none", "pcli|p/cli.py|cmd [export]|export", "pcli|p/cli.py|cmd [paint]|paint"}, ""},
		{"cls-typer-literal", []string{"pcli|p/cli.py|cmd []|none", "pcli|p/cli.py|cmd [serve]|serve", "pcli|p/cli.py|cmd [stop]|stop"}, ""},
		{"cls-typer-literal-l3", []string{"pcli|p/cli.py|cmd []|unproven", "pcli|p/cli.py|cmd [serve]|unproven", "pcli|p/cli.py|cmd [stop]|unproven"}, ""},
		{"cls-click-flags", []string{"pcli|p/cli.py|cmd []|none", "pcli|p/cli.py|cmd [quiet]|quiet", "pcli|p/cli.py|cmd [say]|say"}, ""},
		{"cls-typer-flags", []string{"pcli|p/cli.py|cmd []|none", "pcli|p/cli.py|cmd [deploy]|deploy", "pcli|p/cli.py|cmd [status]|status"}, ""},
		{"cls-typer-flag-nonbool", []string{"pcli|p/cli.py|cmd []|unproven", "pcli|p/cli.py|cmd [other]|unproven", "pcli|p/cli.py|cmd [tag]|unproven"}, ""},
		// A single typer command after a step that may end the program:
		// the shape is settled (no parse happens if the step ends it).
		{"cls-typer-single-maybe", []string{"pcli|p/cli.py|cmd []|only conditional"}, ""},
		{"cls-cli-async", []string{"pcli|p/cli.py|cmd []|none", "pcli|p/cli.py|cmd [fifth]|fifth", "pcli|p/cli.py|cmd [fourth]|unproven",
			"pcli|p/cli.py|cmd [third]|unproven"}, ""},
		{"cls-typer-annotated-default", []string{"pcli|p/cli.py|cmd []|unproven", "pcli|p/cli.py|cmd [bye]|unproven", "pcli|p/cli.py|cmd [hello]|unproven"}, ""},
	}
	restore := entry.SetInferredOverride(0.85)
	defer restore()
	for _, c := range cases {
		t.Run(c.fixture, func(t *testing.T) {
			var nodes []contract.Node
			func() {
				if os.Getenv("PY_TRACE") != "" {
					defer entry.SetPythonTrace(func(l string) { t.Log(l) })()
				}
				nodes, _, _ = pyr0.Records(t, "entry-py-round0/"+c.fixture)
			}()
			if got := pyr0.RecordLines(nodes, true); !slices.Equal(got, c.want) {
				t.Errorf("records\n got %q\nwant %q", got, c.want)
			}
			for _, n := range nodes {
				if a, _ := n.Attributes["assumes"].([]any); c.names != "" && !slices.Contains(a, any(c.names)) {
					t.Errorf("%s does not name %s", n.Identity, c.names)
				}
			}
		})
	}
}
