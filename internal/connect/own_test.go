package connect

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
)

const codexFile = linuxHome + "/.codex/config.toml"

func toml(name, command string, args ...string) string {
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = fmt.Sprintf("%q", a)
	}
	return fmt.Sprintf("[mcp_servers.%s]\ncommand = %q\nargs = [%s]\n", name, command, strings.Join(quoted, ", "))
}

func shown(p Plan, s System) string {
	var out bytes.Buffer
	p.Write(&out, s)
	if p.Manual != "" {
		out.WriteString(p.ByHand(s) + "\n")
	}
	return out.String()
}

// TestWhose lists the forms of an entry and whose it is.
func TestWhose(t *testing.T) {
	const repo = "/src/shop"
	cases := []struct {
		command string // words split at |
		cwd     string
		want    ownership
	}{
		{"graphvein|mcp|/src/shop", "", ours},
		{"/opt/x/graphvein|mcp|/src/shop/", "", ours},
		{"/opt/x/graphvein.exe|mcp|/src/shop", "", ours},
		{"/bin/graphvein|mcp|--structured-only|/src/shop", "", ours},
		{"/bin/graphvein|mcp|/src/shop|--repository|x|--structured-only=false", "", ours},
		{"/bin/graphvein|mcp|--repository=x|/src/shop", "", ours},
		{"/bin/graphvein|mcp", repo, ours},
		{"/bin/graphvein|mcp|shop", "/src", ours},
		{"/bin/graphvein|mcp|/link/shop", "", ours},
		{"npx|graphvein|mcp|/src/shop", "", ours},
		{"npx|-y|graphvein@0.4.4|mcp|/src/shop", "", ours},
		{"/usr/bin/npx|--yes|graphvein|mcp|/src/shop", "", ours},
		{"cmd|/c|npx|-y|graphvein|mcp|/src/shop", "", ours},
		{"bunx|graphvein@latest|mcp|/src/shop", "", ours},
		{"pnpm|dlx|graphvein|mcp|/src/shop", "", ours},
		{"/work/gv-test|mcp|/src/shop", "", ours}, // the running program

		{"/opt/graphvein-tools/bin/other|mcp|/src/shop", "", foreign},
		{"/opt/graphvein/other|mcp|/src/shop", "", foreign},
		{"other|mcp|/src/shop", "", foreign},
		{"other|/src/graphvein|/src/shop", "", foreign},
		{"npx|-y|graphvein-tools|mcp|/src/shop", "", foreign},
		{"npx|-y|@other/graphvein|/src/shop", "", foreign},
		{"graphvein|serve|/src/shop", "", foreign},
		{"graphvein", "", foreign},
		{"graphvein|mcp|/src/other", "", foreign},
		{"graphvein|mcp|/src/shop-2", "", foreign},
		{"graphvein|mcp", "/src/other", foreign},
		{"graphvein|mcp|--project|/src/shop", "", foreign},
		{"graphvein|mcp|--project|/src/shop/graphvein-project.yaml", "", foreign},
		{"sh|-c|graphvein mcp /src/other", "", foreign},
		{"env|graphvein|mcp|/src/shop/web", "", foreign},
		{"sh|-c|cd /src/shop/ && graphvein mcp", "", unclear},
		{"", "", foreign},

		{"graphvein|mcp", "", unclear}, // the folder the agent runs in
		{"graphvein|mcp|.", "", unclear},
		{"graphvein|mcp|~/shop", repo, unclear},
		{"graphvein|mcp|$HOME/shop", repo, unclear},
		{"graphvein|mcp|/src/${NAME}", "", unclear},
		{"graphvein|mcp|--new-flag|/src/shop", "", unclear},
		{"graphvein|mcp|/src/shop|/src/two", "", unclear},
		{"./graphvein|mcp|/src/shop", repo, unclear},
		{"npx|--package|graphvein|graphvein|mcp|/src/shop", "", unclear},
		{"node|/x/graphvein.js|mcp|/src/shop", "", unclear},
		{"env|A=secret|graphvein|mcp|/src/shop", "", unclear},
		{"sh|-c|cd /src && graphvein mcp shop", "", unclear},
		{"sh|-c|exec 'graphvein' mcp '/src/shop'", "", unclear},
		{"npx|--yes|graphvein@latest|--|mcp|/src/shop", "", unclear},
		{"npx|--yes|graphvein@latest|--|mcp|/src/other", "", foreign},

		// The program starts behind the link: in /src/deep/in, not beside it.
		{"graphvein|mcp|../shop", "/src/lnk", foreign},
		{"graphvein|mcp|../../shop", "/src/lnk", ours},
	}
	c := linux(nil)
	c.exe, c.links = "/work/gv-test", map[string]string{"/link": "/src", "/src/lnk": "/src/deep/in"}
	s := c.system()
	for _, c := range cases {
		e := entry{cwd: c.cwd}
		if c.command != "" {
			e.command = strings.Split(c.command, "|")
		}
		if got := s.whose(e, Target{Path: repo}); got != c.want {
			t.Errorf("%s (in %q): %d, want %d", c.command, c.cwd, got, c.want)
		}
	}
	for _, folder := range []string{"/src/shop", "/src/shop/graphvein-project.yaml"} {
		if got := s.whose(entry{command: []string{"graphvein", "mcp", "--project", folder}}, Target{Path: repo, Project: true}); got != ours {
			t.Errorf("project %s: %d", folder, got)
		}
	}
	w := computer{os: "windows", exe: `C:\t\graphvein.exe`}.system()
	for command, want := range map[string]ownership{
		`C:\T\Graphvein.EXE|mcp|d:/SRC/shop`:              ours,
		`cmd.exe|/C|npx.cmd|-y|graphvein|mcp|D:\src\shop`: ours,
		`graphvein|mcp|/d/src/shop`:                       unclear, // a Git Bash path
	} {
		if got := w.whose(entry{command: strings.Split(command, "|")}, Target{Path: `D:\src\shop`}); got != want {
			t.Errorf("%s: %d, want %d", command, got, want)
		}
	}
}

// TestUnclear covers entries Graphvein is not certain about: they are named,
// without their command, and never changed. Only one that holds the
// repository's path stops a new entry.
func TestUnclear(t *testing.T) {
	target := Target{Path: "/src/shop"}
	for before, stops := range map[string]bool{
		toml("gv", "graphvein", "mcp"):                                                         false,
		toml("gv", "sh", "-c", "cd /src/shop-2 && graphvein mcp"):                              false,
		toml("gv", "sh", "-c", "cd /old/src/shop && graphvein mcp"):                            false,
		toml("gv", "sh", "-c", "cd /src/shop && graphvein mcp"):                                true,
		toml("gv", "env", "KEY=secret", "graphvein", "mcp", "/src/shop"):                       true,
		toml("gv", "npx", "--yes", "graphvein@latest", "--", "mcp", "/src/shop"):               true,
		"[mcp_servers.gv]\ncommand = \"graphvein\"\nargs = [\"mcp\", 1, \"/src/shop\"]\n":      true,
		"[mcp_servers.gv]\ncommand = \"\"\"graphvein\"\"\"\nargs = [\"mcp\", \"/src/shop\"]\n": true,
	} {
		s := linux(map[string]string{codexFile: before}).system()
		for _, remove := range []bool{false, true} {
			p, err := s.Make(agent(t, "codex"), target, remove)
			text := shown(p, s)
			if err != nil || !strings.Contains(text, `The entry "gv" in `+codexFile+" may also start Graphvein for this index. Graphvein cannot tell for certain") || strings.Contains(text, "secret") {
				t.Errorf("%q: %v\n%s", before, err, text)
			}
			switch {
			case remove:
				if p.State != Absent || !strings.HasPrefix(text, codexFile+" has no entry that certainly starts graphvein mcp /src/shop.\n") {
					t.Errorf("%q: state %d\n%s", before, p.State, text)
				}
			case p.State != Add || (p.Manual != "") != stops || stops != strings.Contains(text, "Nothing was changed: the entry \"gv\" may connect this index already."):
				t.Errorf("%q: state %d\n%s", before, p.State, text)
			case !stops && !strings.HasPrefix(string(p.After), before):
				t.Errorf("%q: the entry was changed:\n%s", before, p.After)
			}
		}
	}
}

// TestRemoveAll: every entry of the repository goes, others stay, among them
// one of another program with graphvein in its path.
func TestRemoveAll(t *testing.T) {
	keep := toml("notes", "/opt/graphvein-tools/bin/other", "mcp", "/src/shop") + toml("two", "graphvein", "mcp", "/src/two")
	before := toml("gv", "graphvein", "mcp", "/src/shop") + keep + toml("graphvein", "npx", "-y", "graphvein", "mcp", "/src/shop")
	s := linux(map[string]string{codexFile: before}).system()
	p, err := s.Make(agent(t, "codex"), Target{Path: "/src/shop"}, true)
	if err != nil || p.State != Remove || p.Manual != "" || string(p.After) != keep {
		t.Fatalf("%+v %v\n%s", p, err, p.After)
	}
	if text := shown(p, s); !strings.Contains(text, `Remove the entries "gv" and "graphvein" from`) || p.Done() != `Done. Removed the entries "gv" and "graphvein" from `+codexFile+". Restart Codex to apply it." {
		t.Errorf("%s%s", text, p.Done())
	}
	// Both of OpenCode's places at once.
	const file = linuxHome + "/.config/opencode/opencode.json"
	one := `"%s": {"type": "local", "command": ["graphvein", "mcp", "/src/shop"]}`
	s = linux(map[string]string{file: fmt.Sprintf(`{"mcp": {`+one+`, "servers": {`+one+`}}}`, "a", "b")}).system()
	if p, err = s.Make(agent(t, "opencode"), Target{Path: "/src/shop"}, true); err != nil || p.Manual != "" || string(p.After) != `{"mcp": { "servers": {}}}` {
		t.Errorf("%+v %v\n%s", p, err, p.After)
	}
}

// TestRemoveUnreadable: a file that cannot be read is no reason to say that
// the agent is not connected, or to show lines to add.
func TestRemoveUnreadable(t *testing.T) {
	for id, file := range map[string][2]string{
		"codex":       {codexFile, "mcp_servers = {}\n"},
		"t3-code":     {linuxHome + "/.t3/userdata/settings.json", "{ // comment\n}"},
		"claude-code": {linuxHome + "/.claude.json", "{"},
	} {
		s := linux(map[string]string{file[0]: file[1]}).system()
		p, err := s.Make(agent(t, id), Target{Path: "/src/shop"}, true)
		text := shown(p, s)
		if err != nil || p.State != Remove || p.After != nil || len(p.Commands) > 0 ||
			!strings.Contains(text, "Graphvein could not read "+file[0]) ||
			!strings.Contains(text, "To disconnect, delete the entry that starts graphvein mcp /src/shop yourself.") ||
			strings.Contains(text, "Add to") || strings.Contains(text, "not connected") {
			t.Errorf("%s: %+v %v\n%s", id, p, err, text)
		}
	}
	// Adding with a broken ~/.claude.json: the command, but not run.
	p, err := linux(map[string]string{linuxHome + "/.claude.json": "{"}).system().Make(agent(t, "claude"), Target{Path: "/src/shop"}, false)
	if err != nil || len(p.Commands) != 1 || p.Manual == "" {
		t.Errorf("%+v %v", p, err)
	}
}

// TestShownIsWritten: the lines shown for a moved Codex entry are the lines
// written, with the variables the index needs.
func TestShownIsWritten(t *testing.T) {
	c := linux(nil)
	c.variables = []string{"GRAPHVEIN_POSTGRES_URL"}
	make := func(more string) Plan {
		t.Helper()
		c.files = map[string]string{codexFile: toml("graphvein", "/old/graphvein", "mcp", "/src/shop") + more}
		p, err := c.system().Make(agent(t, "codex"), Target{Path: "/src/shop"}, false)
		if err != nil || p.State != Change {
			t.Fatalf("%+v %v", p, err)
		}
		return p
	}
	for more, want := range map[string]string{
		"":                          `env_vars = ["GRAPHVEIN_POSTGRES_URL"]`,
		"env_vars = ['A', \"B\"]\n": `env_vars = ["A", "B", "GRAPHVEIN_POSTGRES_URL"]`,
		"env_vars = [\"GRAPHVEIN_POSTGRES_URL\"]": `args = ["mcp", "/src/shop"]`,
	} {
		p := make(more)
		if !strings.Contains(p.Snippet, want) || strings.Contains(p.Snippet, "env_vars") != strings.Contains(want, "env_vars") {
			t.Errorf("%q: shown\n%s", more, p.Snippet)
		}
		for _, line := range strings.Split(strings.TrimSpace(p.Snippet), "\n") {
			if !strings.Contains(string(p.After), line) {
				t.Errorf("%q: %s is shown and not written:\n%s", more, line, p.After)
			}
		}
	}
	if p := make("env_vars = [{name = \"A\"}]\n"); p.Manual == "" || p.After != nil {
		t.Errorf("another form of env_vars: %+v", p)
	}
}

// TestVariables covers the notes on where the index is.
func TestVariables(t *testing.T) {
	c := linux(nil)
	c.variables, c.env = []string{"GRAPHVEIN_SQLITE_PATH"}, map[string]string{"GRAPHVEIN_SQLITE_PATH": "./my.db", "XDG_DATA_HOME": "/x"}
	s := c.system()
	p, _ := s.Make(agent(t, "codex"), Target{Path: "/src/shop"}, false)
	if text := shown(p, s); !strings.Contains(text, "through GRAPHVEIN_SQLITE_PATH. Set it") || !strings.Contains(text, "GRAPHVEIN_SQLITE_PATH holds a relative path") || strings.Contains(text, "XDG_DATA_HOME") {
		t.Error(text)
	}
}

// TestWhere covers settings Graphvein must not write, and an agent that is
// not there.
func TestWhere(t *testing.T) {
	git := map[string]string{"/src/shop/.git/HEAD": ""}
	inside := "/src/shop/.codex/config.toml is inside the Git repository /src/shop, where"
	for name, c := range map[string]struct {
		env, locked string
		target      Target
		want        string
	}{
		"in the repository above": {env: "/src/shop/.codex", target: Target{Path: "/src/shop/web"}, want: inside},
		"in a project's member":   {env: "/src/shop/.codex", target: Target{Path: "/src/all", Project: true, Members: []string{"/src/shop/api"}}, want: inside},
		"a relative folder":       {env: ".codex", target: Target{Path: "/work"}, want: "/work/.codex/config.toml is inside /work, where"},
		"not to be written by us": {env: "/x", locked: "/x/config.toml belongs to another user", target: Target{Path: "/src/shop"}, want: "belongs to another user"},
		"beside the repository":   {env: "/src/.codex", target: Target{Path: "/src/shop/web"}},
	} {
		com := linux(git)
		com.env, com.locked = map[string]string{"CODEX_HOME": c.env}, c.locked
		p, err := com.system().Make(agent(t, "codex"), c.target, false)
		if err != nil || (p.Manual == "") != (c.want == "") || !strings.Contains(p.Manual, c.want) {
			t.Errorf("%s: %q %v", name, p.Manual, err)
		}
	}
	c := linux(nil)
	c.programs = nil
	s := c.system()
	p, _ := s.Make(agent(t, "codex"), Target{Path: "/src/shop"}, false)
	if text := shown(p, s); !strings.Contains(text, "Codex was not found on this computer. If it keeps its settings in another folder, set CODEX_HOME") {
		t.Error(text)
	}
}

// TestClaudeScopes covers where Claude Code reads servers from: its local
// scope under the main checkout, .mcp.json, and the user scope. The layout is
// the one Claude Code 2.1.358 writes.
func TestClaudeScopes(t *testing.T) {
	const state = linuxHome + "/.claude.json"
	server := func(name, path, more string) string {
		return fmt.Sprintf(`%q: {"type": "stdio", "command": "/bin/graphvein", "args": ["mcp", %q]%s}`, name, path, more)
	}
	worktree := map[string]string{
		"/src/shop/.git/HEAD":                   "",
		"/src/wt/.git":                          "gitdir: /src/shop/.git/worktrees/wt\n",
		"/src/shop/.git/worktrees/wt/commondir": "../..\n",
		"/src/module/.git":                      "gitdir: ../shop/.git/modules/module\n",
	}
	with := func(more map[string]string) computer {
		files := map[string]string{}
		for _, m := range []map[string]string{worktree, more} {
			for k, v := range m {
				files[k] = v
			}
		}
		return linux(files)
	}
	run := func(c computer, path string, remove bool) (Plan, string) {
		t.Helper()
		s := c.system()
		p, err := s.Make(agent(t, "claude"), Target{Path: path}, remove)
		if err != nil {
			t.Fatal(err)
		}
		return p, shown(p, s)
	}
	remove := func(scope, name string) []string { return []string{"claude", "mcp", "remove", "--scope", scope, name} }

	if p, text := run(with(nil), "/src/wt/web", false); p.State != Add || !strings.Contains(text, "one list of servers for /src/shop and its Git worktrees") {
		t.Errorf("a new entry in a worktree:\n%s", text)
	}
	if _, text := run(with(nil), "/src/module", false); strings.Contains(text, "worktrees") {
		t.Errorf("a submodule:\n%s", text)
	}
	local := with(map[string]string{state: `{"projects": {"/src/shop": {"mcpServers": {` + server("graphvein", "/src/wt", "") + `}}}}`})
	if p, text := run(local, "/src/wt", false); p.State != Connected {
		t.Errorf("connected from a worktree:\n%s", text)
	}
	if p, text := run(local, "/src/wt", true); !slices.EqualFunc(p.Commands, [][]string{remove("local", "graphvein")}, slices.Equal) {
		t.Errorf("removed from a worktree:\n%s", text)
	}
	if p, _ := run(local, "/src/shop", false); p.Name != "graphvein-shop" {
		t.Errorf("the name of the main checkout's entry: %s", p.Name)
	}

	both := with(map[string]string{state: `{"mcpServers": {` + server("everywhere", "/src/shop", "") + `}, "projects": {"/src/shop": {"mcpServers": {` + server("graphvein", "/src/shop", "") + `}}}}`,
		"/src/shop/.mcp.json": `{"mcpServers": {` + server("shared", "/src/shop", "") + `}}`})
	p, text := run(both, "/src/shop", true)
	if !slices.EqualFunc(p.Commands, [][]string{remove("local", "graphvein"), remove("user", "everywhere")}, slices.Equal) ||
		!strings.Contains(text, `The entry "shared" in /src/shop/.mcp.json is for this index too`) || !strings.Contains(p.Done(), "still there") {
		t.Errorf("all scopes:\n%s%s", text, p.Done())
	}
	shared := with(map[string]string{"/src/shop/.mcp.json": `{"mcpServers": {` + server("shared", "/src/shop", "") + `}}`})
	if p, text := run(shared, "/src/shop", false); p.State != Connected || p.Name != "shared" || !p.Pending || strings.Contains(text, "is connected") {
		t.Errorf(".mcp.json:\n%s", text)
	}
	if p, text := run(shared, "/src/shop", true); p.Manual == "" || len(p.Commands) > 0 || !strings.Contains(text, `delete the entry "shared" yourself`) {
		t.Errorf(".mcp.json, remove:\n%s", text)
	}
	gone := with(map[string]string{"/src/shop/.mcp.json": strings.ReplaceAll(`{"mcpServers": {`+server("graphvein", "/src/shop", "")+`}}`, "/bin/", "/old/")})
	if p, text := run(gone, "/src/shop", false); p.State != Add || p.Name != "graphvein-shop" {
		t.Errorf(".mcp.json that does not start:\n%s", text)
	}

	// claude mcp add would lose what else the entry holds.
	for more, manual := range map[string]bool{"": false, `, "env": {}`: false, `, "env": {"GRAPHVEIN_SQLITE_PATH": "/secret.db"}`: true, `, "timeout": 5`: true} {
		moved := with(map[string]string{state: `{"mcpServers": {` + strings.ReplaceAll(server("gv", "/src/shop", more), "/bin/", "/old/") + `}}`})
		p, text := run(moved, "/src/shop", false)
		if p.State != Change || (p.Manual != "") != manual || manual == (len(p.Commands) > 0) || strings.Contains(text, "secret") {
			t.Errorf("moved, %s:\n%s", more, text)
		}
		if !strings.Contains(text, "in every folder you work in") {
			t.Errorf("the user scope is not named:\n%s", text)
		}
		if !manual && !slices.Equal(p.Commands[1][:6], []string{"claude", "mcp", "add", "--scope", "user", "gv"}) {
			t.Errorf("the scope of the update: %v", p.Commands)
		}
	}
}

// TestOpenCodeFiles: OpenCode joins opencode.json and opencode.jsonc.
func TestOpenCodeFiles(t *testing.T) {
	const dir = linuxHome + "/.config/opencode/opencode.json"
	file := func(name, program string) string {
		return fmt.Sprintf(`{"mcp": {"servers": {%q: {"type": "local", "command": [%q, "mcp", "/src/shop"]}}}}`, name, program)
	}
	run := func(c computer, path string, remove bool) Plan {
		t.Helper()
		p, err := c.system().Make(agent(t, "opencode"), Target{Path: path}, remove)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	c := linux(map[string]string{dir: file("graphvein", "graphvein"), dir + "c": "{}"})
	if p := run(c, "/src/shop", false); p.State != Connected {
		t.Errorf("%+v", p)
	}
	if p := run(c, "/src/shop", true); p.State != Remove || p.File != dir || string(p.After) != `{"mcp": {"servers": {}}}` {
		t.Errorf("%s: %s", p.File, p.After)
	}
	if p := run(c, "/src/two", false); p.Name != "graphvein-two" || p.File != dir+"c" {
		t.Errorf("%s in %s", p.Name, p.File)
	}
	c = linux(map[string]string{dir: file("a", "graphvein"), dir + "c": file("b", "graphvein")})
	if p := run(c, "/src/shop", true); p.File != dir+"c" || len(p.Stays) != 1 || !strings.Contains(p.Stays[0], `"a" in `+dir) {
		t.Errorf("%+v", p)
	}
	// The version matters only for a new entry.
	c = linux(map[string]string{dir: file("a", "/old/graphvein")})
	c.programs = nil
	if p := run(c, "/src/shop", true); p.Manual != "" || p.State != Remove {
		t.Errorf("remove without a version: %+v", p)
	}
}

func TestQuote(t *testing.T) {
	for arg, want := range map[string][2]string{ // Linux, Windows
		"D:/src/shop":     {"D:/src/shop", "D:/src/shop"},
		"D:/my shop":      {`"D:/my shop"`, `"D:/my shop"`},
		"D:/src/$(calc)":  {"'D:/src/$(calc)'", "'D:/src/$(calc)'"},
		"D:/a`b":          {"'D:/a`b'", "'D:/a`b'"},
		"D:/a,b":          {`"D:/a,b"`, `"D:/a,b"`},
		"@a":              {`"@a"`, `"@a"`},
		"D:/it's":         {`"D:/it's"`, `"D:/it's"`},
		"D:/a”; calc; “b": {`"D:/a”; calc; “b"`, "'D:/a”; calc; “b'"},
	} {
		if l, w := (System{OS: "linux"}).quote(arg), (System{OS: "windows"}).quote(arg); l != want[0] || w != want[1] {
			t.Errorf("%s: %s and %s", arg, l, w)
		}
	}
	for p, ok := range map[string]bool{"/src/shop": true, "/src/ä 店": true, "/a\x1b[2K": false, "/a\x7f": false, "/a\nb": false, "/a\xff": false, "/it's $(x)": true} {
		if err := CheckPath(p, "linux"); (err == nil) != ok {
			t.Errorf("%q: %v", p, err)
		}
	}
	if CheckPath("D:/it's $(x)", "windows") == nil {
		t.Error("a name that no quotes hold is accepted")
	}
}

// TestTyped: a folder is shown the way its system writes it, and a command
// keeps forward slashes only where a shell would change the backslashes.
func TestTyped(t *testing.T) {
	for p, want := range map[string]string{
		"D:/src/shop": `"D:\src\shop"`, `D:\src\my shop`: `"D:\src\my shop"`, `D:\src\$(calc)`: `'D:\src\$(calc)'`,
		`D:\`: "D:/", `\\nas\src\shop`: "//nas/src/shop",
	} {
		if got := (System{OS: "windows"}).Quote(p); got != want {
			t.Errorf("%s: %s, want %s", p, got, want)
		}
	}
	if got := (System{OS: "linux"}).Quote("/src/shop"); got != "/src/shop" {
		t.Error(got)
	}
}

// TestCodexProject covers the .codex/config.toml files of the repository.
// What Codex uses was read from codex mcp list (0.177.4).
func TestCodexProject(t *testing.T) {
	const file = "/src/shop/.codex/config.toml"
	trust := "[projects.\"/src/shop\"]\ntrust_level = \"trusted\"\n"
	mine, other := toml("graphvein", "/bin/graphvein", "mcp", "/src/shop"), toml("graphvein", "/bin/graphvein", "mcp", "/src/two")
	make := func(user, project string, remove bool) (Plan, string) {
		t.Helper()
		s := linux(map[string]string{"/src/shop/.git/HEAD": "", codexFile: user, file: project}).system()
		p, err := s.Make(agent(t, "codex"), Target{Path: "/src/shop"}, remove)
		if err != nil {
			t.Fatal(err)
		}
		return p, shown(p, s)
	}
	for _, c := range []struct {
		name, user, project string
		state               State
		entry               string
		off                 bool
	}{
		{"in the repository", trust, mine, Connected, "graphvein", false},
		{"not trusted", "", mine, Add, "graphvein-shop", false},
		{"the repository's entry wins", trust + mine, other, Add, "graphvein-shop", false},
		{"not trusted, so it does not", mine, other, Connected, "graphvein", false},
		{"switched off in the repository", trust + mine, "[mcp_servers.graphvein]\nenabled = false\n", Connected, "graphvein", true},
		{"switched off by the user", trust + other + "enabled = false\n", mine, Connected, "graphvein", true},
		{"other arguments in the repository", trust + other, "[mcp_servers.graphvein]\nargs = [\"mcp\", \"/src/shop\"]\n", Connected, "graphvein", false},
		{"moved, joined from two files", trust + mine, "[mcp_servers.graphvein]\ncommand = \"/old/graphvein\"\n", Add, "graphvein-shop", false},
	} {
		if p, text := make(c.user, c.project, false); p.State != c.state || p.Name != c.entry || p.Off != c.off || p.Manual != "" {
			t.Errorf("%s: state %d, name %s, off %v\n%s", c.name, p.State, p.Name, p.Off, text)
		}
	}
	p, text := make(trust+mine, mine, true)
	if string(p.After) != trust || !strings.Contains(text, `The entry "graphvein" in `+file+" is for this index too. The file belongs to the repository") ||
		p.Done() != `Done. Removed the entry "graphvein" from `+codexFile+". The other entries named above are still there." {
		t.Errorf("remove from both:\n%s%s", text, p.Done())
	}
	if p, text = make("", mine, true); p.Manual == "" || p.After != nil || !strings.Contains(text, "is inside the Git repository /src/shop, where Graphvein writes nothing. To disconnect, delete the entry \"graphvein\" yourself.") {
		t.Errorf("remove from the repository only:\n%s", text)
	}
	if _, text = make(mine, "x = [", false); !strings.Contains(text, "Graphvein could not read "+file) {
		t.Errorf("an unreadable file:\n%s", text)
	}
	if _, text = make("", "", true); !strings.HasPrefix(text, codexFile+" and "+file+" have no entry that starts graphvein mcp /src/shop.") {
		t.Errorf("none:\n%s", text)
	}
}

// TestOpenCodeProject covers how OpenCode joins its files (read from opencode
// debug config, 1.19.6).
func TestOpenCodeProject(t *testing.T) {
	const dir = linuxHome + "/.config/opencode/opencode.json"
	server := func(path, more string) string {
		return fmt.Sprintf(`"graphvein": {"type": "local", "command": ["graphvein", "mcp", %q]%s}`, path, more)
	}
	direct := func(s string) string { return `{"mcp": {` + s + `}}` }
	nested := func(s string) string { return `{"mcp": {"servers": {` + s + `}}}` }
	mine, other := server("/src/shop", ""), server("/src/two", "")
	for _, c := range []struct {
		name  string
		files map[string]string
		state State
		entry string
		off   bool
	}{
		{"jsonc wins", map[string]string{dir: nested(mine), dir + "c": nested(other)}, Add, "graphvein-shop", false},
		{"jsonc wins, the other way", map[string]string{dir: nested(other), dir + "c": nested(mine)}, Connected, "graphvein", false},
		{"switched off in the weaker file", map[string]string{dir: direct(server("/src/two", `, "enabled": false`)), dir + "c": direct(mine)}, Connected, "graphvein", true},
		{"the repository wins", map[string]string{dir: direct(mine), "/src/shop/opencode.json": direct(other)}, Add, "graphvein-shop", false},
		{"in the repository", map[string]string{"/src/shop/opencode.json": direct(mine)}, Connected, "graphvein", false},
		{".opencode wins", map[string]string{"/src/shop/opencode.json": direct(mine), "/src/shop/.opencode/opencode.jsonc": direct(other)}, Add, "graphvein-shop", false},
		{"the upper place wins", map[string]string{dir: direct(mine), "/src/shop/opencode.json": nested(other)}, Connected, "graphvein", false},
	} {
		c.files["/src/shop/.git/HEAD"] = ""
		p, err := linux(c.files).system().Make(agent(t, "opencode"), Target{Path: "/src/shop"}, false)
		if err != nil || p.State != c.state || p.Name != c.entry || p.Off != c.off || p.Manual != "" {
			t.Errorf("%s: state %d, name %s, off %v, manual %q, %v", c.name, p.State, p.Name, p.Off, p.Manual, err)
		}
	}
	s := linux(map[string]string{"/src/shop/.git/HEAD": "", dir: direct(mine), "/src/shop/opencode.json": direct(mine)}).system()
	p, err := s.Make(agent(t, "opencode"), Target{Path: "/src/shop"}, true)
	if err != nil || p.File != dir || string(p.After) != `{"mcp": {}}` || len(p.Stays) != 1 || !strings.Contains(p.Stays[0], "/src/shop/opencode.json") {
		t.Errorf("remove: %+v %v", p, err)
	}
	// Before 1.19.6 the lower place is not read.
	c := linux(map[string]string{dir: nested(mine)})
	c.openCode = "1.18.0"
	if p, _ := c.system().Make(agent(t, "opencode"), Target{Path: "/src/shop"}, false); p.State != Add {
		t.Errorf("an old OpenCode: %+v", p)
	}
}

// TestClaudeUses covers which entry Claude Code uses of two with one name, and
// the lists of what the user approved, rejected and switched off (read from
// claude mcp get, 2.1.358).
func TestClaudeUses(t *testing.T) {
	const state = linuxHome + "/.claude.json"
	server := func(path string) string {
		return fmt.Sprintf(`{"mcpServers": {"gv": {"command": "/bin/graphvein", "args": ["mcp", %q]}}`, path)
	}
	mine, other := server("/src/shop"), server("/src/two")
	record := func(user, project string) string { return user + `, "projects": {"/src/shop": {` + project + `}}}` }
	for _, c := range []struct {
		name, state, shared, local string
		want                       State
		off, pending               bool
	}{
		{"user, other one approved", record(mine, `"enabledMcpjsonServers": ["gv"]`), other + "}", "", Add, false, false},
		{"user, other one approved in the settings", record(mine, ""), other + "}", `{"enableAllProjectMcpServers": true}`, Add, false, false},
		{"user, other one waits", record(mine, ""), other + "}", "", Connected, false, false},
		{"user, other one rejected", record(mine, `"disabledMcpjsonServers": ["gv"]`), other + "}", "", Connected, false, false},
		{"approved", record("{\"a\": 1", `"enabledMcpjsonServers": ["gv"]`), mine + "}", "", Connected, false, false},
		{"rejected", record("{\"a\": 1", `"disabledMcpjsonServers": ["gv"]`), mine + "}", "", Connected, true, false},
		{"waits", "{}", mine + "}", "", Connected, false, true},
		{"switched off", record("{\"a\": 1", `"disabledMcpServers": ["gv"], `+strings.TrimPrefix(mine, "{")), "{}", "", Connected, true, false},
	} {
		files := map[string]string{"/src/shop/.git/HEAD": "", state: c.state, "/src/shop/.mcp.json": c.shared}
		if c.local != "" {
			files["/src/shop/.claude/settings.local.json"] = c.local
		}
		s := linux(files).system()
		p, err := s.Make(agent(t, "claude"), Target{Path: "/src/shop"}, false)
		if err != nil || p.Manual != "" || p.State != c.want || p.Off != c.off || p.Pending != c.pending {
			t.Errorf("%s: %v\n%s", c.name, err, shown(p, s))
		}
		if text := shown(p, s); strings.Contains(text, "is connected to") != (p.State == Connected && !c.off && !c.pending) {
			t.Errorf("%s:\n%s", c.name, text)
		}
	}
	// Worktrees of a bare repository: Claude Code files them under it.
	bare := linux(map[string]string{
		"/src/proj/one/.git": "gitdir: /src/proj/.bare/worktrees/one\n", "/src/proj/.bare/worktrees/one/commondir": "../..\n",
		state: `{"projects": {"/src/proj/.bare": ` + server("/src/proj/one") + "}}}",
	})
	if p, _ := bare.system().Make(agent(t, "claude"), Target{Path: "/src/proj/one"}, false); p.State != Connected {
		t.Errorf("a bare repository's worktree: %+v", p)
	}
	bare.files[state] = "{}"
	if p, _ := bare.system().Make(agent(t, "claude"), Target{Path: "/src/proj/one"}, false); len(p.Notes) != 1 || !strings.Contains(p.Notes[0], "/src/proj/.bare and its Git worktrees") {
		t.Errorf("a new entry there: %v", p.Notes)
	}
}

// TestSwitchedOff: an update does not say that a switched-off entry is used.
func TestSwitchedOff(t *testing.T) {
	s := linux(map[string]string{codexFile: toml("graphvein", "/old/graphvein", "mcp", "/src/shop") + "enabled = false\n"}).system()
	p, err := s.Make(agent(t, "codex"), Target{Path: "/src/shop"}, false)
	if err != nil || p.State != Change || !strings.Contains(string(p.After), "enabled = false") {
		t.Fatalf("%+v %v", p, err)
	}
	if text := shown(p, s); strings.Contains(text, "then offers") || p.Done() != `Done. The entry "graphvein" is still switched off in `+codexFile+"; switch it on to use Graphvein." {
		t.Errorf("%s%s", text, p.Done())
	}
}

// TestLetterCase: some disks take small and capital letters for the same.
func TestLetterCase(t *testing.T) {
	c := linux(map[string]string{codexFile: toml("graphvein", "/bin/graphvein", "mcp", "/src/Shop")})
	for _, fold := range []bool{false, true} {
		c.foldCase = fold
		if p, _ := c.system().Make(agent(t, "codex"), Target{Path: "/SRC/shop"}, false); (p.State == Connected) != fold {
			t.Errorf("fold %v: state %d", fold, p.State)
		}
		in := c
		in.env = map[string]string{"CODEX_HOME": "/SRC/two/.codex"}
		if p, _ := in.system().Make(agent(t, "codex"), Target{Path: "/src/two"}, false); (p.Manual != "") != fold {
			t.Errorf("settings inside, fold %v: %q", fold, p.Manual)
		}
	}
}

// TestHomeRepository: a home folder that is a Git repository is named.
func TestHomeRepository(t *testing.T) {
	c := linux(map[string]string{linuxHome + "/.git/HEAD": ""})
	for id, want := range map[string]string{
		"codex":  codexFile + " is inside the Git repository " + linuxHome + ", where Graphvein writes nothing. Please make this change yourself.",
		"claude": "when you work in the Git repository " + linuxHome + ".",
	} {
		s := c.system()
		p, _ := s.Make(agent(t, id), Target{Path: linuxHome + "/src/shop"}, false)
		if text := shown(p, s); !strings.Contains(text, want) {
			t.Errorf("%s:\n%s", id, text)
		}
	}
}
