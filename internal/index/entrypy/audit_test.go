package entrypy_test

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/index/entrypy/pyr0"
)

// pyAuditProgram is a program of one library with a registration the test
// can find, and a place for one more statement.
type pyAuditProgram struct {
	project, source, object string
}

var pyAuditPrograms = map[string]pyAuditProgram{
	"click":   {`dependencies = ["click==8.5.1"]`, "import click\n\n\n@click.group()\ndef cli():\n    pass\n\n\n@cli.command(\"x\")\ndef x():\n    pass\n\n\n%s\n\nif __name__ == \"__main__\":\n    cli()\n", "cli"},
	"typer":   {`dependencies = ["typer==0.29.2"]`, "import typer\n\napp = typer.Typer()\n\n\n@app.command()\ndef x():\n    pass\n\n\n@app.command()\ndef y():\n    pass\n\n\n%s\n\nif __name__ == \"__main__\":\n    app()\n", "app"},
	"mcp":     {`dependencies = ["mcp==1.30.0"]`, "from mcp.server.fastmcp import FastMCP\n\nmcp = FastMCP(\"p\")\n\n\n@mcp.tool()\ndef t() -> str:\n    return \"t\"\n\n\n%s\n\nif __name__ == \"__main__\":\n    mcp.run()\n", "mcp"},
	"mcp2":    {`dependencies = ["mcp==2.3.0"]`, "from mcp.server.mcpserver import MCPServer\n\nmcp = MCPServer(\"p\")\n\n\n@mcp.tool()\ndef t() -> str:\n    return \"t\"\n\n\n%s\n\nif __name__ == \"__main__\":\n    mcp.run()\n", "mcp"},
	"fastmcp": {`dependencies = ["fastmcp==4.2.5"]`, "from fastmcp import FastMCP\n\nmcp = FastMCP(\"p\")\n\n\n@mcp.tool\ndef t() -> str:\n    return \"t\"\n\n\n%s\n\nif __name__ == \"__main__\":\n    mcp.run()\n", "mcp"},
}

// pyAuditRecords indexes one program of the audit test (inferred tier by
// the override: the pins are ranges inside one line).
func pyAuditRecords(t *testing.T, prog pyAuditProgram, stmt string) []string {
	t.Helper()
	project := "[project]\nname = \"p\"\nversion = \"0.1.0\"\nrequires-python = \">=3.14\"\n" + prog.project + "\n"
	return pyr0.ProgramRecords(t, map[string]string{"pyproject.toml": project, "p/__init__.py": "", "p/cli.py": strings.Replace(prog.source, "%s", stmt, 1)}, false, true)
}

// pyAuditRefused are the API audit's refused public methods of the read
// objects (id, library, Class.member), as the audit lists them; the
// no-effect methods come from the pass's member table
// (entry.PythonNoEffectMethods, kept equal to the audit by the private
// audit test TestPyMemberTable).
var pyAuditRefused = []struct{ ID, Library, Name string }{
	{"PA-289", "click", "BaseCommand.invoke"},
	{"PA-291", "click", "BaseCommand.make_context"},
	{"PA-292", "click", "BaseCommand.parse_args"},
	{"PA-311", "click", "Command.invoke"},
	{"PA-313", "click", "Command.make_context"},
	{"PA-314", "click", "Command.make_parser"},
	{"PA-315", "click", "Command.parse_args"},
	{"PA-350", "click", "Group.get_command"},
	{"PA-352", "click", "Group.invoke"},
	{"PA-353", "click", "Group.list_commands"},
	{"PA-354", "click", "Group.parse_args"},
	{"PA-355", "click", "Group.resolve_command"},
	{"PA-362", "click", "MultiCommand.get_command"},
	{"PA-363", "click", "MultiCommand.invoke"},
	{"PA-364", "click", "MultiCommand.list_commands"},
	{"PA-365", "click", "MultiCommand.parse_args"},
	{"PA-366", "click", "MultiCommand.resolve_command"},
	{"PA-974", "mcp", "FastMCP.get_context"},
	{"PA-1690", "fastmcp", "FastMCP.add_extension"},
	{"PA-1691", "fastmcp", "FastMCP.add_middleware"},
	{"PA-1693", "fastmcp", "FastMCP.add_provider"},
	{"PA-1696", "fastmcp", "FastMCP.add_tool"},
	{"PA-1697", "fastmcp", "FastMCP.add_tool_transformation"},
	{"PA-1698", "fastmcp", "FastMCP.add_transform"},
	{"PA-1704", "fastmcp", "FastMCP.remove_tool"},
	{"PA-1705", "fastmcp", "FastMCP.remove_tool_transformation"},
}

// pyAuditRelease is the release each audit program pins.
var pyAuditRelease = map[string]string{"click": "8.5.1", "typer": "0.29.2", "mcp": "1.30.0", "mcp2": "2.3.0", "fastmcp": "4.2.5"}

// TestEntryAPIAuditPyPrograms is test 4.1 c / 4.2 of the API audit for
// the members of the read objects: one generated program per public
// method the audit classes refuse, and per method it classes no-effect, on
// the objects the rows read (click Command and Group, typer Typer, the
// SDK's FastMCP and MCPServer, fastmcp's FastMCP), calling it on the
// object after its registrations; one program per library (family). A
// refused member must leave the object unclaimed; a no-effect member
// whose rows cover the program's line must leave the claims as they are
// (it registers, renames and removes nothing), one absent at a release of
// the line must refuse; neither may add or change a claim.
func TestEntryAPIAuditPyPrograms(t *testing.T) {
	classes := map[string]map[string]string{
		"click":   {"Command": "click", "Group": "click", "BaseCommand": "click", "MultiCommand": "click"},
		"typer":   {"Typer": "typer"},
		"mcp":     {"FastMCP": "mcp", "MCPServer": "mcp2"},
		"fastmcp": {"FastMCP": "fastmcp"},
	}
	baseline := map[string][]string{}
	for name, prog := range pyAuditPrograms {
		baseline[name] = pyAuditRecords(t, prog, "pass")
		if len(baseline[name]) == 0 {
			t.Fatalf("%s: the baseline program claims nothing", name)
		}
	}
	type member struct{ ID, Library, Name, Class string }
	var members []member
	for _, r := range pyAuditRefused {
		members = append(members, member{r.ID, r.Library, r.Name, "refuse"})
	}
	for _, m := range entry.PythonNoEffectMethods() {
		lib, name, _ := strings.Cut(m, " ")
		members = append(members, member{"no-effect " + m, lib, name, "no-effect"})
	}
	refused, unchanged, checked := 0, 0, 0
	var mu sync.Mutex
	seen := map[string]bool{}
	// The members' programs index in parallel, the inferred tier switched
	// on once for all of them.
	restore := entry.SetInferredOverride(0.85)
	pyr0.TierFixed = true
	defer func() { pyr0.TierFixed = false; restore() }()
	t.Run("members", func(t *testing.T) {
		for _, r := range members {
			cls, method, ok := strings.Cut(r.Name, ".")
			progName := classes[r.Library][cls]
			if !ok || progName == "" || seen[progName+"."+method] {
				continue
			}
			seen[progName+"."+method] = true
			prog := pyAuditPrograms[progName]
			// The program's object is a group (click), an app, a server:
			// the class whose chain decides is the program's own.
			own := map[string]string{"click": "Group", "typer": "Typer", "mcp": "FastMCP", "mcp2": "MCPServer", "fastmcp": "FastMCP"}[progName]
			covers := r.Class == "no-effect" && entry.PythonNoEffectCovers(r.Library, own, method, pyAuditRelease[progName])
			t.Run(r.ID, func(t *testing.T) {
				t.Parallel()
				got := pyAuditRecords(t, prog, prog.object+"."+method+"()")
				if r.Class == "no-effect" {
					// The call's arguments are not checked: it may raise,
					// so the root and what it serves are conditional.
					for i, line := range got {
						got[i] = strings.TrimSuffix(line, " conditional")
					}
				}
				for _, line := range got {
					if !slices.Contains(baseline[progName], line) {
						t.Errorf("%s %s (%s): claims %q, not a claim of the program without it", r.ID, r.Name, r.Class, line)
					}
				}
				mu.Lock()
				defer mu.Unlock()
				checked++
				switch {
				case !covers && len(got) > 0:
					t.Errorf("%s %s (%s): the object is still claimed: %q", r.ID, r.Name, r.Class, got)
				case covers && !slices.Equal(got, baseline[progName]):
					t.Errorf("%s %s (no-effect): claims %q, want the program's own %q", r.ID, r.Name, got, baseline[progName])
				case len(got) == 0:
					refused++
				default:
					unchanged++
				}
			})
		}
	})
	if checked == 0 {
		t.Fatal("no member checked")
	}
	t.Logf("%d members: %d leave the claims unchanged, %d refuse", checked, unchanged, refused)
}

// TestEntryGrammarAuditPyPrograms is test 4.1 c of the grammar audit for
// the reflective forms the audit refuses (PYG-305..PYG-313, PYG-320): one
// program per form; none may claim the object it can reach.
func TestEntryGrammarAuditPyPrograms(t *testing.T) {
	forms := map[string]string{
		"PYG-305": `exec("cli.commands.clear()")`,
		"PYG-306": `eval("cli")`,
		"PYG-307": `getattr(cli, "comm" + "ands").clear()`,
		"PYG-308": `globals()["cli"] = None`,
		"PYG-309": `__import__("p." + "cli")`,
		"PYG-310": `import gc
gc.get_objects()`,
		"PYG-312": `import p.cli as m
m.cli = None`,
		"PYG-313": `import sys
sys.modules[__name__].cli = None`,
		"PYG-320": `type("C", (), {})`,
	}
	prog := pyAuditPrograms["click"]
	if len(pyAuditRecords(t, prog, "pass")) == 0 {
		t.Fatal("the baseline program claims nothing")
	}
	for row, stmt := range forms {
		if got := pyAuditRecords(t, prog, stmt); len(got) > 0 {
			t.Errorf("%s (%s): claims %q", row, stmt, got)
		}
	}
}
