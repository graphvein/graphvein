package connect

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// computer is a described system: nothing of the real one is read.
type computer struct {
	os, home, exe string
	programs      map[string]string // name to place
	env           map[string]string
	files         map[string]string
	openCode      string
	links         map[string]string // link to place
	locked        string            // why no file may be written
	foldCase      bool              // the disk takes small and capital letters for the same
	variables     []string          // what the index needs; the Postgres variable when it is set
}

func (c computer) system() System {
	return System{
		OS: c.os, Home: c.home, Executable: c.exe,
		Getenv: func(k string) string { return c.env[k] },
		ReadFile: func(p string) ([]byte, error) {
			if s, ok := c.files[p]; ok {
				return []byte(s), nil
			}
			return nil, &fs.PathError{Op: "open", Path: p, Err: fs.ErrNotExist}
		},
		Exists: func(p string) bool {
			if p == c.exe {
				return true
			}
			for f := range c.files {
				if f == p || strings.HasPrefix(f, p+"/") {
					return true
				}
			}
			return false
		},
		List: func(dir string) []string {
			var names []string
			for f := range c.files {
				if rest, ok := strings.CutPrefix(f, dir+"/"); ok {
					name, _, _ := strings.Cut(rest, "/")
					if !slices.Contains(names, name) {
						names = append(names, name)
					}
				}
			}
			return names
		},
		Resolve: func(p string) string {
			for link, to := range c.links {
				if p == link || strings.HasPrefix(p, link+"/") {
					return to + strings.TrimPrefix(p, link)
				}
			}
			return p
		},
		Abs:      func(p string) string { return path.Join("/work", p) },
		SameFile: func(a, b string) bool { return c.foldCase && strings.EqualFold(a, b) },
		Locked:   func(string) string { return c.locked },
		IndexVariables: func(string) []string {
			if c.variables == nil && c.env["GRAPHVEIN_POSTGRES_URL"] != "" {
				return []string{"GRAPHVEIN_POSTGRES_URL"}
			}
			return c.variables
		},
		LookPath: func(p string) (string, error) {
			if at, ok := c.programs[p]; ok {
				return at, nil
			}
			return "", errors.New("not found")
		},
		Version: func(string) (string, error) { return c.openCode, nil },
	}
}

var everything = map[string]string{"claude": "/bin/claude", "codex": "/bin/codex", "npx": "/bin/npx", "opencode": "/bin/opencode", "agy": "/bin/agy", "graphvein": "/bin/graphvein"}

// TestTexts pins what users read for each agent on each kind of system.
func TestTexts(t *testing.T) {
	systems := []struct {
		name   string
		c      computer
		target Target
	}{
		{"linux", computer{os: "linux", home: "/home/ada", exe: "/usr/local/bin/graphvein", programs: everything, openCode: "1.19.6", files: linuxEditor()}, Target{Path: "/src/shop"}},
		{"macos-npm", computer{os: "darwin", home: "/Users/ada", exe: "/opt/homebrew/lib/node_modules/graphvein/node_modules/@graphvein/darwin-arm64/graphvein", programs: everything, openCode: "1.19.6",
			env: map[string]string{"GRAPHVEIN_POSTGRES_URL": "postgres://ada:secret@db/graphvein"}, files: oldEditors()}, Target{Path: "/Users/ada/my shop"}},
		{"windows", computer{os: "windows", home: `C:\Users\Ada B`, exe: `C:\Tools\Graphvein 1\graphvein.exe`, programs: map[string]string{"claude": `C:\npm\claude.cmd`, "opencode": "x"}, openCode: "1.18.0", files: onlyInsiders()}, Target{Path: `D:\src\my shop`}},
		{"windows-npx", computer{os: "windows", home: `C:\Users\ada`, exe: `C:\Users\ada\AppData\Local\npm-cache\_npx\12ab\node_modules\@graphvein\win32-x64\graphvein.exe`, programs: map[string]string{"claude": `C:\bin\claude.exe`}}, Target{Path: `D:\src\shop`}},
		{"project", computer{os: "linux", home: "/home/ada", exe: "/usr/local/bin/graphvein", programs: everything, openCode: "opencode 2.0.1", files: linuxEditor()}, Target{Path: "/src/shop-all", Project: true}},
	}
	for _, sys := range systems {
		t.Run(sys.name, func(t *testing.T) {
			var out bytes.Buffer
			s := sys.c.system()
			var agents []Agent
			for _, a := range Agents {
				agents = append(agents, s.Variants(a)...)
			}
			for _, a := range agents {
				fmt.Fprintf(&out, "=== %s\n", s.Command(a, sys.target))
				p, err := s.Make(a, sys.target, false)
				if err != nil {
					t.Fatal(err)
				}
				p.Write(&out, s)
				if p.Manual != "" {
					fmt.Fprintf(&out, "\n%s\n", p.ByHand(s))
				}
			}
			if strings.Contains(out.String(), "secret") {
				t.Error("the text shows the database password")
			}
			file := filepath.Join("testdata", sys.name+".golden.txt")
			if *update {
				if err := os.WriteFile(file, out.Bytes(), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if got := out.String(); got != strings.ReplaceAll(string(want), "\r\n", "\n") {
				t.Errorf("text changed:\n%s", got)
			}
		})
	}
}

const linuxHome = "/home/ada"

func linux(files map[string]string) computer {
	return computer{os: "linux", home: linuxHome, exe: "/bin/graphvein", programs: everything, openCode: "1.19.6", files: files}
}

func agent(t *testing.T, id string) Agent {
	t.Helper()
	a, ok := Find(id)
	if !ok {
		t.Fatalf("no agent %s", id)
	}
	if _, ok := extensions[a.ID]; ok {
		return linux(linuxEditor()).system().Variants(a)[0]
	}
	return a
}

// TestRoundTrip adds and removes the entry in settings that exist: the text
// in between holds the old one's lines, and removing gives them back.
func TestRoundTrip(t *testing.T) {
	const jsonc = linuxHome + "/.config/opencode/opencode.jsonc"
	const toml = linuxHome + "/.codex/config.toml"
	const t3 = linuxHome + "/.t3/userdata/settings.json"
	const gemini = linuxHome + "/.gemini/config/mcp_config.json"
	cases := []struct {
		name, agent, file, before string
		add                       string // the file with the entry; "" checks the lines only
		after                     string // the file after removing; "" means before
	}{
		{name: "toml with comments", agent: "codex", file: toml,
			before: "# mine\nmodel = \"x\" # keep\n\n[mcp_servers.other]\ncommand = 'a'\nargs = [\n  \"b\", # c\n]\n# end\n",
			add:    "# mine\nmodel = \"x\" # keep\n\n[mcp_servers.other]\ncommand = 'a'\nargs = [\n  \"b\", # c\n]\n# end\n\n[mcp_servers.graphvein]\ncommand = \"/bin/graphvein\"\nargs = [\"mcp\", \"/src/shop\"]\n"},
		{name: "toml with Windows line ends", agent: "codex", file: toml, before: "a = 1\r\n[b]\r\nc = '''\r\n[not.a.table]\r\n'''\r\n"},
		{name: "toml without a last line end", agent: "codex", file: toml, before: "a = 1", after: "a = 1\n"},
		{name: "empty toml", agent: "codex", file: toml, before: ""},
		{name: "jsonc with comments and commas", agent: "opencode", file: jsonc,
			before: "{\n    // mine\n    \"theme\": \"x\", /* keep */\n    \"mcp\": {\n        \"servers\": {\n            \"other\": { \"type\": \"remote\", \"url\": \"https://a/b\" }, // why\n        },\n    },\n}\n",
			add:    "{\n    // mine\n    \"theme\": \"x\", /* keep */\n    \"mcp\": {\n        \"servers\": {\n            \"other\": { \"type\": \"remote\", \"url\": \"https://a/b\" }, // why\n            \"graphvein\": {\n                \"type\": \"local\",\n                \"command\": [\"/bin/graphvein\", \"mcp\", \"/src/shop\"]\n            },\n        },\n    },\n}\n"},
		{name: "a comment behind the last member", agent: "opencode", file: jsonc,
			before: "{\n  \"mcp\": {\n    \"servers\": {\n      \"other\": {\"type\": \"local\", \"command\": [\"a\"]} // why, really\n    }\n  }\n}\n",
			add:    "{\n  \"mcp\": {\n    \"servers\": {\n      \"other\": {\"type\": \"local\", \"command\": [\"a\"]}, // why, really\n      \"graphvein\": {\n        \"type\": \"local\",\n        \"command\": [\"/bin/graphvein\", \"mcp\", \"/src/shop\"]\n      }\n    }\n  }\n}\n"},
		{name: "json on one line", agent: "antigravity", file: gemini, before: `{"mcpServers":{"other":{"command":"a"}}}`,
			add:   "{\"mcpServers\":{\"other\":{\"command\":\"a\"},\n  \"graphvein\": {\n    \"command\": \"/bin/graphvein\",\n    \"args\": [\"mcp\", \"/src/shop\"]\n  }\n}}",
			after: "{\"mcpServers\":{\"other\":{\"command\":\"a\"}\n}}"},
		{name: "empty servers", agent: "t3-code", file: t3, before: "{\n\t\"a\": [1, {\"b\": null}],\n\t\"mcpServers\": {}\n}\n",
			add: "{\n\t\"a\": [1, {\"b\": null}],\n\t\"mcpServers\": {\n\t\t\"graphvein\": {\n\t\t\t\"command\": \"/bin/graphvein\",\n\t\t\t\"args\": [\"mcp\", \"/src/shop\"]\n\t\t}\n\t}\n}\n"},
		{name: "Cline", agent: "cline", file: linuxHome + "/.cline/data/settings/cline_mcp_settings.json", before: "{\n  \"mcpServers\": {\n    \"z\": {\n      \"transport\": {\"type\": \"sse\", \"url\": \"https://a/b\"},\n      \"oauth\": {\"tokens\": {}}\n    }\n  }\n}\n"},
		{name: "Kilo Code", agent: "kilo", file: linuxHome + "/.config/kilo/kilo.jsonc",
			before: "{\n  \"$schema\": \"https://app.kilo.ai/config.json\",\n  // mine\n  \"permission\": {\"bash\": \"ask\"}, // keep\n}\n",
			add:    "{\n  \"$schema\": \"https://app.kilo.ai/config.json\",\n  // mine\n  \"permission\": {\"bash\": \"ask\"}, // keep\n  \"mcp\": {\n    \"graphvein\": {\n      \"type\": \"local\",\n      \"command\": [\"/bin/graphvein\", \"mcp\", \"/src/shop\"]\n    }\n  },\n}\n",
			after:  "{\n  \"$schema\": \"https://app.kilo.ai/config.json\",\n  // mine\n  \"permission\": {\"bash\": \"ask\"}, // keep\n  \"mcp\": {},\n}\n"},
		{name: "VS Code", agent: "vscode", file: linuxHome + "/.copilot/mcp-config.json", before: "{\r\n\t\"mcpServers\": {\r\n\t\t\"z\": {\"type\": \"http\", \"url\": \"https://a/b\", \"tools\": [\"*\"]}\r\n\t}\r\n}\r\n"},
		{name: "Windows line ends and a mark at the start", agent: "t3-code", file: t3, before: "\xef\xbb\xbf{\r\n  \"mcpServers\": {\r\n    \"z\": {\"command\": \"q\"}\r\n  }\r\n}\r\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			target := Target{Path: "/src/shop"}
			with := func(text string) map[string]string {
				files := linuxEditor()
				files[c.file] = text
				return files
			}
			p, err := linux(with(c.before)).system().Make(agent(t, c.agent), target, false)
			if err != nil || p.Manual != "" || p.State != Add || p.File != c.file {
				t.Fatalf("plan %+v, error %v", p, err)
			}
			added := string(p.After)
			if c.add != "" && added != c.add {
				t.Errorf("added:\n%q\nwant:\n%q", added, c.add)
			}
			if strings.Contains(c.before, "\r\n") && strings.Count(added, "\n") != strings.Count(added, "\r\n") {
				t.Errorf("mixed line ends: %q", added)
			}
			files := with(added)
			if p, err = linux(files).system().Make(agent(t, c.agent), target, false); err != nil || p.State != Connected {
				t.Fatalf("after adding: %+v, %v", p, err)
			}
			p, err = linux(files).system().Make(agent(t, c.agent), target, true)
			if err != nil || p.Manual != "" || p.State != Remove {
				t.Fatalf("removing: %+v, %v", p, err)
			}
			want := c.after
			if want == "" {
				want = c.before
			}
			if string(p.After) != want {
				t.Errorf("removed:\n%q\nwant:\n%q", p.After, want)
			}
		})
	}
}

// TestNotTouched lists settings Graphvein must leave alone: it still shows
// what to write.
func TestNotTouched(t *testing.T) {
	files := map[string][]string{
		"codex": {"a = \n", "a = \"open\n", "[mcp_servers", "mcp_servers = {}\n", "[mcp_servers]\nx = {command = \"y\"}\n", "[[mcp_servers]]\n",
			"mcp_servers.x.command = \"y\"\n", "a = [1\n", "a = 1 2 = 3\n[", "a = \"\"\"x\n", "junk\n", "a = {b = 1]\n"},
		"opencode":    {"{", "[]", "{\"mcp\": []}", "{\"mcp\": 1}", "{\"a\":1,\"a\":2}", "{\"a\":1} x", "{/* open", "{\"a\" 1}", "{,}"},
		"t3-code":     {"{ // comment\n}", "{\"a\": 1,}", "{'a': 1}", "{\"mcpServers\": null}", "nope"},
		"antigravity": {"{\"mcpServers\": {\"a\": {}, }}", "{\"a\": tru}"},
		"vscode":      {"{ // comment\n}", "{\"mcpServers\": []}", "\xff\xfe{\x00}\x00"},
		"cline":       {"{ // comment\n}", "{\"mcpServers\": {\"a\": {}, }}", "{\"mcpServers\": 1}"},
		"kilo-code":   {"{", "{\"mcp\": []}", "{\"mcp\": {}, \"mcp\": {}}"},
	}
	for id, texts := range files {
		file := map[string]string{"codex": "/.codex/config.toml", "opencode": "/.config/opencode/opencode.json", "t3-code": "/.t3/userdata/settings.json", "antigravity": "/.gemini/config/mcp_config.json",
			"vscode": "/.copilot/mcp-config.json", "cline": "/.cline/data/settings/cline_mcp_settings.json", "kilo-code": "/.config/kilo/kilo.jsonc"}[id]
		for _, text := range texts {
			with := linuxEditor()
			with[linuxHome+file] = text
			p, err := linux(with).system().Make(agent(t, id), Target{Path: "/src/shop"}, false)
			if err != nil {
				t.Fatal(err)
			}
			if p.Manual == "" || p.After != nil || !strings.Contains(p.Snippet, "/src/shop") {
				t.Errorf("%s %q: manual %q, after %q", id, text, p.Manual, p.After)
			}
			if _, err := p.Apply(nil, nil, time.Now()); err == nil {
				t.Errorf("%s %q: written", id, text)
			}
		}
	}
	// Settings that stand inside the repository.
	p, err := linux(nil).system().Make(agent(t, "codex"), Target{Path: linuxHome}, false)
	if err != nil || !strings.Contains(p.Manual, "is inside "+linuxHome+", where") {
		t.Errorf("settings in the repository: %q, %v", p.Manual, err)
	}
}

// TestNames covers a second repository, a moved graphvein, an entry under
// another name and one that is switched off.
func TestNames(t *testing.T) {
	const file = linuxHome + "/.codex/config.toml"
	entry := func(name, command, path, more string) string {
		return fmt.Sprintf("[mcp_servers.%s]\ncommand = %q\nargs = [\"mcp\", %q, \"--structured-only\"]\n%s", name, command, path, more)
	}
	cases := []struct {
		name, before string
		state        State
		entry        string
		off          bool
	}{
		{"another repository has the name", entry("graphvein", "/bin/graphvein", "/src/other", ""), Add, "graphvein-my-shop", false},
		{"both names are taken", entry("graphvein", "/bin/graphvein", "/a", "") + entry("graphvein-my-shop", "/bin/graphvein", "/b", ""), Add, "graphvein-my-shop-2", false},
		{"under another name", entry("gv", "/bin/graphvein", "/src/My Shop", ""), Connected, "gv", false},
		{"by name on the PATH", entry("graphvein", "graphvein", "/src/My Shop/", ""), Connected, "graphvein", false},
		{"switched off", entry("graphvein", "/bin/graphvein", "/src/My Shop", "enabled = false\n"), Connected, "graphvein", true},
		{"graphvein moved", entry("graphvein", "/old/graphvein", "/src/My Shop", "env = {A = \"b\"}\n"), Change, "graphvein", false},
		{"installed since", "[mcp_servers.graphvein]\ncommand = \"npx\"\nargs = [\"-y\", \"graphvein\", \"mcp\", \"/src/My Shop\"]\n", Change, "graphvein", false},
		{"another program", "[mcp_servers.x]\ncommand = \"other\"\nargs = [\"mcp\", \"/src/My Shop\"]\n", Add, "graphvein", false},
	}
	for _, c := range cases {
		p, err := linux(map[string]string{file: c.before}).system().Make(agent(t, "codex"), Target{Path: "/src/My Shop"}, false)
		if err != nil || p.Manual != "" || p.State != c.state || p.Name != c.entry || p.Off != c.off {
			t.Errorf("%s: state %d, name %s, off %v, manual %q, %v", c.name, p.State, p.Name, p.Off, p.Manual, err)
		}
		if c.state == Change {
			want := strings.NewReplacer("/old/graphvein", "/bin/graphvein", "npx", "/bin/graphvein", `"-y", "graphvein", `, "").Replace(c.before)
			if string(p.After) != want {
				t.Errorf("%s:\n%s\nwant:\n%s", c.name, p.After, want)
			}
		}
	}
}

// TestOpenCodePlaces covers the two places OpenCode versions keep servers in.
func TestOpenCodePlaces(t *testing.T) {
	const file = linuxHome + "/.config/opencode/opencode.json"
	old := `{"mcp": {"graphvein": {"type": "local", "command": ["/bin/graphvein", "mcp", "/src/shop"]}}}`
	c := linux(map[string]string{file: old})
	if p, err := c.system().Make(agent(t, "opencode"), Target{Path: "/src/shop"}, true); err != nil || p.State != Remove || string(p.After) != `{"mcp": {}}` {
		t.Errorf("old place: %d %s %v", p.State, p.After, err)
	}
	if p, _ := c.system().Make(agent(t, "opencode"), Target{Path: "/src/two"}, false); p.Name != "graphvein-two" || !strings.Contains(string(p.After), `"servers"`) {
		t.Errorf("a second one: %s %s", p.Name, p.After)
	}
	for version, servers := range map[string]bool{"1.19.5": false, "1.19.6": true, "v1.20.0\n": true, "opencode 2.0.0": true, "0.0.0-beta-1": true} {
		c := linux(nil)
		c.openCode = version
		p, _ := c.system().Make(agent(t, "opencode"), Target{Path: "/src/shop"}, false)
		if p.Manual != "" || strings.Contains(string(p.After), `"servers"`) != servers {
			t.Errorf("%s: %q\n%s", version, p.Manual, p.After)
		}
	}
	c = linux(nil)
	c.programs = nil
	if p, _ := c.system().Make(agent(t, "opencode"), Target{Path: "/src/shop"}, false); p.Manual == "" {
		t.Error("an unknown version is written")
	}
}

// TestClaude covers the commands for Claude Code, which finds a folder under
// the top folder of its Git repository.
func TestClaude(t *testing.T) {
	state := func(program string) map[string]string {
		return map[string]string{
			linuxHome + "/.claude.json": `{"projects": {"/src/shop": {"mcpServers": {"graphvein": {"type": "stdio", "command": "` + program + `", "args": ["mcp", "/src/shop/web"], "env": {}}}}}}`,
			"/src/shop/.git/HEAD":       "",
		}
	}
	web := Target{Path: "/src/shop/web"}
	if p, err := linux(state("/bin/graphvein")).system().Make(agent(t, "claude"), web, false); err != nil || p.State != Connected {
		t.Errorf("connected: %+v %v", p, err)
	}
	p, err := linux(state("/old/graphvein")).system().Make(agent(t, "claude"), web, false)
	want := [][]string{{"claude", "mcp", "remove", "--scope", "local", "graphvein"}, {"claude", "mcp", "add", "--scope", "local", "graphvein", "--", "/bin/graphvein", "mcp", "/src/shop/web"}}
	if err != nil || p.State != Change || !slices.EqualFunc(p.Commands, want, slices.Equal) {
		t.Errorf("moved: %v %v", p.Commands, err)
	}
	if p, _ = linux(state("/bin/graphvein")).system().Make(agent(t, "claude"), web, true); !slices.EqualFunc(p.Commands, want[:1], slices.Equal) {
		t.Errorf("remove: %v", p.Commands)
	}
	c := linux(map[string]string{linuxHome + "/.claude.json": "{}"})
	c.programs = map[string]string{"claude": `C:\npm\claude.cmd`}
	if p, _ = c.system().Make(agent(t, "claude"), Target{Path: "/src/a&b"}, false); p.Manual == "" {
		t.Error("a path claude.cmd changes is passed to it")
	}
}

func TestLaunch(t *testing.T) {
	for exe, want := range map[string]string{
		"/home/a/.npm/_npx/1/node_modules/@graphvein/linux-x64/graphvein":                                                     "npx -y graphvein",
		"/tmp/bunx-0-graphvein@latest/node_modules/@graphvein/linux-x64/graphvein":                                            "bunx graphvein",
		"/home/a/.cache/pnpm/dlx/1/node_modules/.pnpm/@graphvein+linux-x64@1.0.0/node_modules/@graphvein/linux-x64/graphvein": "pnpm dlx graphvein",
		"/home/a/.local/share/pnpm/global/5/.pnpm/@graphvein+linux-x64@1.0.0/node_modules/@graphvein/linux-x64/graphvein":     "graphvein",
		"/usr/lib/node_modules/graphvein/node_modules/@graphvein/linux-x64/graphvein":                                         "/usr/lib/node_modules/graphvein/node_modules/@graphvein/linux-x64/graphvein",
		// A folder that only has a runner's name.
		"/home/a/dlx/graphvein": "/home/a/dlx/graphvein", "/home/a/bunx-1/graphvein": "/home/a/bunx-1/graphvein", "/srv/_npx/graphvein": "/srv/_npx/graphvein",
		`C:\t\graphvein.exe`: "C:/t/graphvein.exe",
	} {
		c := linux(nil)
		c.exe = exe
		if strings.HasPrefix(exe, "C:") {
			c.os = "windows"
		}
		if got := strings.Join(c.system().Launch(), " "); got != want {
			t.Errorf("%s: %s, want %s", exe, got, want)
		}
	}
}

// TestApply writes real files: a copy of the old settings is kept, a link
// stays a link, access rights stay, and settings that changed after the plan
// are not written over.
func TestApply(t *testing.T) {
	home := t.TempDir()
	real := filepath.Join(home, "dotfiles", "config.toml")
	file := filepath.Join(home, ".codex", "config.toml")
	for _, dir := range []string{filepath.Dir(real), filepath.Dir(file)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(real, []byte("a = 1\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, file); err != nil {
		if runtime.GOOS != "windows" {
			t.Fatal(err)
		}
		file = real // links need a right on Windows
		t.Setenv("CODEX_HOME", filepath.Dir(real))
	} else {
		t.Setenv("CODEX_HOME", "")
	}
	s, err := ThisSystem()
	if err != nil {
		t.Fatal(err)
	}
	s.Home = home
	for _, v := range []string{"GRAPHVEIN_POSTGRES_URL", "GRAPHVEIN_SQLITE_PATH", "GRAPHVEIN_STORE_DIR", "GRAPHVEIN_WORKSPACE_FILE", "XDG_DATA_HOME"} {
		t.Setenv(v, "")
	}
	target := Target{Path: t.TempDir()}
	plan := func() Plan {
		t.Helper()
		p, err := s.Make(agent(t, "codex"), target, false)
		if err != nil || p.Manual != "" || p.State != Add {
			t.Fatalf("%+v %v", p, err)
		}
		return p
	}
	stale := plan()
	backup, err := plan().Apply(nil, nil, time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC))
	if err != nil || filepath.Base(backup) != "config.toml.before-graphvein-20261227-100000" {
		t.Fatalf("%q %v", backup, err)
	}
	if old, _ := os.ReadFile(backup); string(old) != "a = 1\n" {
		t.Errorf("copy: %q", old)
	}
	now, _ := os.ReadFile(real)
	if !strings.HasPrefix(string(now), "a = 1\n\n[mcp_servers.graphvein]\n") {
		t.Errorf("written: %q", now)
	}
	if info, err := os.Stat(real); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o640 {
		t.Errorf("access rights: %v %v", info.Mode(), err)
	}
	if info, err := os.Lstat(file); err != nil || file != real && info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link was replaced: %v", err)
	}
	if _, err := stale.Apply(nil, nil, time.Now()); err == nil || !strings.Contains(err.Error(), "changed in the meantime") {
		t.Errorf("stale plan: %v", err)
	}
	// A new file in a new folder.
	p, err := s.Make(agent(t, "antigravity"), target, false)
	if err != nil || !p.New {
		t.Fatalf("%+v %v", p, err)
	}
	if backup, err := p.Apply(nil, nil, time.Now()); err != nil || backup != "" {
		t.Errorf("new file: %q %v", backup, err)
	}
	if left, _ := filepath.Glob(filepath.Join(home, "*", "*.graphvein-*")); len(left) > 0 {
		t.Errorf("left over: %v", left)
	}
}

// TestParent: the way up from a full path ends at the top of its drive, and
// never at ".", which would be the current folder.
func TestParent(t *testing.T) {
	for _, c := range []struct {
		os, from string
		want     []string
	}{
		{"windows", `C:\Users\ada\.codex`, []string{"C:/Users/ada", "C:/Users", "C:/", "C:/"}},
		{"windows", `D:\`, []string{"D:/"}},
		{"windows", `D:`, []string{"D:/"}},
		{"windows", `\\nas\src\shop`, []string{"//nas/src", "//nas", "//nas"}},
		{"linux", "/home/ada/", []string{"/home", "/", "/"}},
	} {
		dir := c.from
		for i, want := range c.want {
			if dir = (System{OS: c.os}).parent(dir); dir != want {
				t.Errorf("%s, %d folders above %s: %q, want %q", c.os, i+1, c.from, dir, want)
			}
		}
	}
}

// TestWindowsCurrentFolder: Windows takes "." and "C:" for the current folder.
// Run in the repository, connect once took the user's settings for a part of it.
func TestWindowsCurrentFolder(t *testing.T) {
	for _, cwd := range []string{"D:/src/shop", "C:/src/shop"} {
		for _, id := range []string{"codex", "opencode", "t3-code", "antigravity", "claude"} {
			c := computer{os: "windows", home: `C:\Users\ada`, exe: `C:\npm\graphvein.exe`, programs: everything, openCode: "1.19.6", files: map[string]string{cwd + "/.git/HEAD": ""}}
			s := c.system()
			s.SameFile = func(a, b string) bool {
				here := func(p string) string {
					if p == "." || p == "C:" && strings.HasPrefix(cwd, "C:") {
						return cwd
					}
					return p
				}
				return here(a) == here(b)
			}
			p, err := s.Make(agent(t, id), Target{Path: strings.ReplaceAll(cwd, "/", `\`)}, false)
			if err != nil || p.Manual != "" || p.State != Add {
				t.Errorf("%s in %s: state %d, %q, %v", id, cwd, p.State, p.Manual, err)
			}
		}
	}
}

// TestInsideTheRepository connects from a folder of the repository, on the
// system the test runs on: settings in the home folder are outside it.
func TestInsideTheRepository(t *testing.T) {
	home, shop := t.TempDir(), filepath.Join(t.TempDir(), "shop")
	if err := os.MkdirAll(filepath.Join(shop, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, repository := range []bool{false, true} {
		if repository {
			if err := os.Mkdir(filepath.Join(shop, ".git"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		for _, cwd := range []string{shop, filepath.Join(shop, "src"), home} {
			t.Chdir(cwd)
			s, err := ThisSystem()
			if err != nil {
				t.Fatal(err)
			}
			s.Home, s.Getenv = home, func(string) string { return "" }
			s.Executable = filepath.Join(home, "bin", "graphvein")
			for _, a := range Agents {
				if why := s.inside(s.folders(a)[0]+"/settings", Target{Path: shop}); why != "" {
					t.Errorf("%s, Git repository %v, in %s: %s", a.ID, repository, cwd, why)
				}
			}
			if why := s.inside(filepath.Join(shop, ".codex", "config.toml"), Target{Path: shop}); why == "" {
				t.Errorf("Git repository %v, in %s: a file of the repository counts as outside", repository, cwd)
			}
		}
	}
}
