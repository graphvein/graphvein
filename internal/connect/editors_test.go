package connect

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

// linuxEditor is VS Code with Cline and Kilo Code on Linux.
func linuxEditor() map[string]string {
	return map[string]string{
		"/usr/share/code/resources/app/package.json":                                  `{"name": "Code", "version": "1.152.0"}`,
		"/usr/share/code/resources/app/product.json":                                  `{"nameShort": "Code"}`,
		linuxHome + "/.vscode/extensions/saoudrizwan.claude-dev-4.1.30/package.json":  "{}",
		linuxHome + "/.vscode/extensions/kilocode.kilo-code-7.11.3-linux-x64/LICENSE": "",
	}
}

// onlyInsiders is Windows with VS Code Insiders, Cline and Kilo Code, and no
// VS Code. The editor stands in a folder named after its build.
func onlyInsiders() map[string]string {
	const home = "C:/Users/Ada B"
	const at = home + "/AppData/Local/Programs/Microsoft VS Code Insiders"
	return map[string]string{
		at + "/bin/code-insiders.cmd":                                               windowsCommand("Code - Insiders", `d9cccddf6b\`),
		at + "/d9cccddf6b/resources/app/package.json":                               `{"version": "1.153.0-insider"}`,
		at + "/d9cccddf6b/resources/app/product.json":                               `{"nameShort": "Code - Insiders"}`,
		home + "/AppData/Roaming/Code - Insiders/User/settings.json":                "{}",
		home + "/.vscode-insiders/extensions/saoudrizwan.claude-dev-4.1.30/x":       "",
		home + "/.vscode-insiders/extensions/kilocode.kilo-code-7.11.3-win32-x64/x": "",
	}
}

// windowsCommand is bin/code.cmd of microsoft/vscode; build is the folder a
// versioned install adds, "" without one.
func windowsCommand(program, build string) string {
	return "@echo off\r\nsetlocal\r\nset VSCODE_DEV=\r\nset ELECTRON_RUN_AS_NODE=1\r\n\"%~dp0..\\" + program + ".exe\" \"%~dp0..\\" + build + "resources\\app\\out\\cli.js\" %*\r\n"
}

// oldEditors is macOS with both editors in versions that keep a file for each
// profile, and with versions of the extensions that keep one for each editor.
func oldEditors() map[string]string {
	const home = "/Users/ada"
	files := map[string]string{
		home + "/Library/Application Support/Code/User/globalStorage/storage.json": `{"userDataProfiles": [{"location": "-4a1f", "name": "Work"}, {"location": "77", "name": "Shared", "useDefaultFlags": {"mcp": true}}]}`,
	}
	for _, e := range editors {
		files["/Applications/"+e.app+".app/Contents/Resources/app/package.json"] = `{"version": "1.120.1"}`
		files["/Applications/"+e.app+".app/Contents/Resources/app/product.json"] = `{"nameShort": "` + e.data + `"}`
		files[home+"/"+e.dot+"/extensions/saoudrizwan.claude-dev-3.89.2/x"] = ""
	}
	files[home+"/.vscode-insiders/extensions/kilocode.kilo-code-5.12.0/x"] = ""
	files[home+"/.vscode/extensions/kilocode.kilo-code-7.0.40-darwin-arm64/x"] = ""
	return files
}

// TestEditorsSideBySide: VS Code and VS Code Insiders differ in names only,
// on each system.
func TestEditorsSideBySide(t *testing.T) {
	type paths struct{ install, user, extensions string }
	systems := []struct {
		os, home string
		of       map[string]paths
	}{
		{"windows", `C:\Users\ada`, map[string]paths{
			"vscode":          {"C:/Users/ada/AppData/Local/Programs/Microsoft VS Code", "C:/Users/ada/AppData/Roaming/Code/User", "C:/Users/ada/.vscode/extensions"},
			"vscode-insiders": {"C:/Users/ada/AppData/Local/Programs/Microsoft VS Code Insiders", "C:/Users/ada/AppData/Roaming/Code - Insiders/User", "C:/Users/ada/.vscode-insiders/extensions"}}},
		{"darwin", "/Users/ada", map[string]paths{
			"vscode":          {"/Applications/Visual Studio Code.app/Contents/Resources/app", "/Users/ada/Library/Application Support/Code/User", "/Users/ada/.vscode/extensions"},
			"vscode-insiders": {"/Applications/Visual Studio Code - Insiders.app/Contents/Resources/app", "/Users/ada/Library/Application Support/Code - Insiders/User", "/Users/ada/.vscode-insiders/extensions"}}},
		{"linux", "/home/ada", map[string]paths{
			"vscode":          {"/usr/share/code", "/home/ada/.config/Code/User", "/home/ada/.vscode/extensions"},
			"vscode-insiders": {"/usr/share/code-insiders", "/home/ada/.config/Code - Insiders/User", "/home/ada/.vscode-insiders/extensions"}}},
	}
	for _, sys := range systems {
		home := strings.ReplaceAll(sys.home, `\`, "/")
		for _, e := range editors {
			at := sys.of[e.id]
			for _, build := range []string{"", "0123456789"} {
				for release, want := range map[string]string{
					"1.153.0-insider": home + "/.copilot/mcp-config.json",
					"1.142.0":         home + "/.copilot/mcp-config.json",
					"1.142.0-insider": at.user + "/mcp.json",
					"1.141.2":         at.user + "/mcp.json",
					"1.102.0":         at.user + "/mcp.json",
				} {
					name := fmt.Sprintf("%s, %s %s, build folder %q", sys.os, e.name, release, build)
					files := map[string]string{at.extensions + "/saoudrizwan.claude-dev-3.89.2/x": ""}
					switch app := at.install + "/resources/app"; {
					case sys.os == "darwin":
						files[at.install+"/package.json"] = `{"version": "` + release + `"}`
						files[at.install+"/product.json"] = `{"nameShort": "` + e.data + `"}`
					case sys.os == "windows" && build != "":
						files[at.install+"/bin/"+e.program+".cmd"] = windowsCommand(e.data, build+`\`)
						app = at.install + "/" + build + "/resources/app"
						fallthrough
					default:
						files[app+"/package.json"] = `{"version": "` + release + `"}`
						files[app+"/product.json"] = `{"nameShort": "` + e.data + `"}`
					}
					s := computer{os: sys.os, home: sys.home, exe: "/bin/graphvein", files: files}.system()
					p, err := s.Make(agent(t, e.id), Target{Path: "/src/shop"}, false)
					if err != nil || p.Manual != "" || p.File != want || p.State != Add || p.missing != "" {
						t.Errorf("%s: file %s, want %s, manual %q, missing %q, %v", name, p.File, want, p.Manual, p.missing, err)
					}
					for _, other := range editors {
						if s.editorFound(other) != (other.id == e.id) {
							t.Errorf("%s: %s found is %v", name, other.name, other.id != e.id)
						}
					}
					cline := s.Variants(agents(t, "cline"))
					p, err = s.Make(cline[0], Target{Path: "/src/shop"}, false)
					if want := at.user + "/globalStorage/saoudrizwan.claude-dev/settings/cline_mcp_settings.json"; err != nil || len(cline) != 1 || p.File != want || p.Manual != "" || p.Agent.Name != "Cline in "+e.name {
						t.Errorf("%s: %s in %s, want %s, manual %q, %v", name, p.Agent.Name, p.File, want, p.Manual, err)
					}
				}
			}
		}
	}
}

// agents is the agent as the command line names it.
func agents(t *testing.T, id string) Agent {
	t.Helper()
	a, ok := Find(id)
	if !ok {
		t.Fatal(id)
	}
	return a
}

// TestEditorPlaces covers editors in other places than their installers use.
func TestEditorPlaces(t *testing.T) {
	const old, now = `{"version": "1.120.0"}`, `{"version": "1.152.0"}`
	copilot := linuxHome + "/.copilot/mcp-config.json"
	cases := []struct {
		name     string
		c        computer
		file     string
		manual   bool
		contains string // in the text
	}{
		{"portable", computer{programs: map[string]string{"code": "/opt/vs/bin/code"}, files: map[string]string{"/opt/vs/resources/app/package.json": old, "/opt/vs/data/user-data/User/settings.json": ""}}, "/opt/vs/data/user-data/User/mcp.json", false, ""},
		{"through a link", computer{programs: map[string]string{"code": "/usr/bin/code"}, links: map[string]string{"/usr/bin/code": "/opt/vs/bin/code"}, files: map[string]string{"/opt/vs/resources/app/package.json": now}}, copilot, false, ""},
		{"another settings folder", computer{env: map[string]string{"XDG_CONFIG_HOME": "/x"}, files: map[string]string{"/usr/share/code/resources/app/package.json": old}}, "/x/Code/User/mcp.json", false, ""},
		{"COPILOT_HOME", computer{env: map[string]string{"COPILOT_HOME": "/x/"}, files: map[string]string{"/usr/share/code/resources/app/package.json": now}}, "/x/mcp-config.json", false, ""},
		{"a remote computer", computer{files: map[string]string{linuxHome + "/.vscode-server/bin/1/package.json": old, linuxHome + "/.vscode-server/cli/servers/Stable-2/server/package.json": now}}, copilot, false, ""},
		{"settings without a version", computer{files: map[string]string{linuxHome + "/.config/Code/User/settings.json": "{}"}}, copilot, true, "could not find out which version of VS Code"},
		{"WSL without an editor", computer{env: map[string]string{"WSL_DISTRO_NAME": "Ubuntu"}, programs: map[string]string{"code": "/mnt/c/VS/bin/code"}, files: map[string]string{"/mnt/c/VS/resources/app/package.json": now}}, copilot, true, "run this command in a terminal on Windows"},
		{"WSL with a window open", computer{env: map[string]string{"WSL_DISTRO_NAME": "Ubuntu"}, files: map[string]string{linuxHome + "/.vscode-server/bin/1/package.json": now}}, copilot, false, ""},
		{"only Insiders", computer{files: map[string]string{"/usr/share/code-insiders/resources/app/package.json": now}}, copilot, true, "VS Code was not found on this computer. VS Code Insiders was found: for it, run graphvein connect vscode-insiders."},
	}
	for _, c := range cases {
		c.c.os, c.c.home, c.c.exe = "linux", linuxHome, "/bin/graphvein"
		for name := range maps.Clone(c.c.files) {
			if app, ok := strings.CutSuffix(name, "/resources/app/package.json"); ok {
				names := map[bool]string{true: "Code - Insiders", false: "Code"}
				c.c.files[app+"/resources/app/product.json"] = `{"nameShort": "` + names[strings.HasSuffix(app, "insiders")] + `"}`
			}
		}
		s := c.c.system()
		p, err := s.Make(agent(t, "vscode"), Target{Path: "/src/shop"}, false)
		var out strings.Builder
		p.Write(&out, s)
		if text := out.String() + p.Manual; err != nil || p.File != c.file || (p.Manual != "") != c.manual || !strings.Contains(text, c.contains) {
			t.Errorf("%s: %s, manual %q, %v\n%s", c.name, p.File, p.Manual, err, text)
		}
	}
}

// TestListed: a computer with VS Code Insiders alone is offered nothing for
// VS Code, also when their common file connects the index.
func TestListed(t *testing.T) {
	ids := func(files map[string]string) string {
		var out []string
		for _, a := range (computer{os: "windows", home: `C:\Users\Ada B`, exe: "x", files: files}).system().Listed() {
			out = append(out, a.Name)
		}
		return strings.Join(out[5:], ", ")
	}
	insiders := onlyInsiders()
	insiders["C:/Users/Ada B/.copilot/mcp-config.json"] = `{"mcpServers": {"graphvein": {"command": "graphvein", "args": ["mcp", "D:/src/shop"]}}}`
	if got := ids(insiders); got != "VS Code Insiders, Cline, Kilo Code" {
		t.Error(got)
	}
	if got := ids(nil); got != "VS Code, Cline, Kilo Code" {
		t.Error(got)
	}
}

// TestVariants covers which settings an extension has.
func TestVariants(t *testing.T) {
	const cline, insiders = linuxHome + "/.vscode/extensions/saoudrizwan.claude-dev-", linuxHome + "/.vscode-insiders/extensions/saoudrizwan.claude-dev-"
	const shared = linuxHome + "/.cline/data/settings/cline_mcp_settings.json"
	own := func(folder string) string {
		return linuxHome + "/.config/" + folder + "/User/globalStorage/saoudrizwan.claude-dev/settings/cline_mcp_settings.json"
	}
	cases := []struct {
		name  string
		files []string
		want  []string
		sure  bool
	}{
		{"new in both", []string{cline + "4.1.30/x", insiders + "4.1.31/x"}, []string{shared}, true},
		{"old in both", []string{cline + "3.89.2/x", insiders + "4.0.12/x"}, []string{own("Code"), own("Code - Insiders")}, true},
		{"one of each", []string{cline + "3.89.2/x", insiders + "4.1.21/x"}, []string{shared, own("Code")}, true},
		{"an update beside the old one", []string{cline + "3.89.2/x", cline + "4.1.30/x"}, []string{shared}, true},
		{"one that chooses its file", []string{cline + "4.1.7/x"}, []string{shared}, false},
		{"the last one that does", []string{cline + "4.1.20/x"}, []string{shared}, false},
		{"the first one that does not", []string{cline + "4.1.21/x"}, []string{shared}, true},
		{"uninstalled, its storage left", []string{own("Code"), linuxHome + "/.vscode/extensions/other.one-1.0.0/x", insiders + "3.89.2/x"}, []string{own("Code - Insiders")}, true},
		{"its storage alone", []string{own("Code")}, []string{shared}, false},
		{"not here", nil, []string{shared}, false},
		{"another extension", []string{cline + "tools-9.9.9/x"}, []string{shared}, false},
	}
	for _, c := range cases {
		files := map[string]string{}
		for _, f := range c.files {
			files[f] = ""
		}
		s := linux(files).system()
		var got []string
		for _, a := range s.Variants(agents(t, "cline")) {
			p, err := s.Make(a, Target{Path: "/src/shop"}, false)
			if err != nil || (p.Manual == "") != c.sure {
				t.Errorf("%s: %q %v", c.name, p.Manual, err)
			}
			got = append(got, p.File)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// An uninstalled version that waits to be deleted does not count.
	s := linux(map[string]string{cline + "4.1.30/x": "", linuxHome + "/.vscode/extensions/.obsolete": `{"saoudrizwan.claude-dev-4.1.30":true}`}).system()
	if s.Installed(agents(t, "cline")) {
		t.Error("an uninstalled extension was found")
	}
	// The variables that move the file.
	for name, want := range map[string]string{"CLINE_MCP_SETTINGS_PATH": "/x", "CLINE_DATA_DIR": "/x/settings/cline_mcp_settings.json", "CLINE_DIR": "/x/data/settings/cline_mcp_settings.json"} {
		c := linux(linuxEditor())
		c.env = map[string]string{name: "/x"}
		if p, _ := c.system().Make(agent(t, "cline"), Target{Path: "/src/shop"}, false); p.File != want {
			t.Errorf("%s: %s", name, p.File)
		}
	}
}

// TestEditorEntries covers which entries count, by the files each product
// reads and the forms it writes itself.
func TestEditorEntries(t *testing.T) {
	const (
		copilot = linuxHome + "/.copilot/mcp-config.json"
		profile = linuxHome + "/.config/Code/User/mcp.json"
		cline   = linuxHome + "/.cline/data/settings/cline_mcp_settings.json"
		kilo    = linuxHome + "/.config/kilo/"
		legacy  = linuxHome + "/.config/Code/User/globalStorage/kilocode.kilo-code/settings/mcp_settings.json"
	)
	command := func(program string) string {
		return `"command": "` + program + `", "args": ["mcp", "/src/shop"]`
	}
	list := func(program string) string {
		return `"type": "local", "command": ["` + program + `", "mcp", "/src/shop"]`
	}
	here := command("/bin/graphvein")
	cases := []struct {
		name, agent string
		files       map[string]string
		state       State
		off         bool
		unclear     int
		after       string // the changed file after an update
		removes     string // the file a removal changes, "" when it changes none
	}{
		{name: "its own file", agent: "vscode", files: map[string]string{copilot: `{"mcpServers": {"gv": {` + here + `}}}`}, state: Connected, removes: copilot},
		{name: "the profile, passed on to Copilot", agent: "vscode", files: map[string]string{profile: `{"servers": {"gv": {` + here + `}}, /* c */ }`}, state: Connected, removes: profile},
		{name: "a profile that cannot be read", agent: "vscode", files: map[string]string{profile: `{`}, state: Add},
		{name: "the opened folder", agent: "vscode", files: map[string]string{"/src/shop/.vscode/mcp.json": `{"servers": {"gv": {"command": "graphvein", "args": ["mcp", "${workspaceFolder}"]}}}`}, state: Connected},
		{name: "the opened folder, by its own place", agent: "vscode", files: map[string]string{"/src/shop/.vscode/mcp.json": `{"servers": {"gv": {"command": "graphvein", "args": ["mcp"]}}}`}, state: Connected},
		{name: "the opened folder, a program that is gone", agent: "vscode", files: map[string]string{"/src/shop/.vscode/mcp.json": `{"servers": {"gv": {` + command("/old/graphvein") + `}}}`}, state: Add},
		{name: ".mcp.json of the folder", agent: "vscode", files: map[string]string{"/src/shop/.mcp.json": `{"mcpServers": {"gv": {` + here + `}}}`}, state: Connected},
		{name: "a variable in the profile", agent: "vscode", files: map[string]string{profile: `{"servers": {"gv": {"command": "graphvein", "args": ["mcp", "${workspaceFolder}"]}}}`}, state: Add, unclear: 1},
		{name: "a moved program keeps the chosen tools", agent: "vscode", files: map[string]string{copilot: `{"mcpServers": {"gv": {"type": "local", ` + command("/old/graphvein") + `, "tools": ["find"], "env": {"A": "b"}}}}`}, state: Change,
			after: `{"mcpServers": {"gv": {"type": "local", ` + here + `, "tools": ["find"], "env": {"A": "b"}}}}`, removes: copilot},
		{name: "a moved program in the profile", agent: "vscode", files: map[string]string{profile: `{"servers": {"gv": {` + command("/old/graphvein") + `}}}`}, state: Change, after: `{"servers": {"gv": {` + here + `}}}`, removes: profile},
		{name: "a folder to start in, in the profile", agent: "vscode", files: map[string]string{profile: `{"servers": {"gv": {"command": "graphvein", "args": ["mcp"], "cwd": "/src/shop"}}}`}, state: Connected, removes: profile},
		{name: "the list of the folder without a name above it", agent: "vscode", files: map[string]string{"/src/shop/.mcp.json": `{"gv": {` + here + `}, /* c */ }`}, state: Connected},
		{name: ".github/mcp.json", agent: "vscode", files: map[string]string{"/src/shop/.github/mcp.json": `{"mcpServers": {"gv": {` + here + `}}}`}, state: Connected},
		{name: ".github/mcp.json beside .mcp.json", agent: "vscode", files: map[string]string{"/src/shop/.mcp.json": "{}", "/src/shop/.github/mcp.json": `{"mcpServers": {"gv": {` + here + `}}}`}, state: Add},
		{name: "switched off for Copilot", agent: "vscode", files: map[string]string{copilot: `{"mcpServers": {"gv": {` + here + `}}}`, linuxHome + "/.copilot/settings.json": `{"disabledMcpServers": ["gv"]}`}, state: Connected, off: true, removes: copilot},

		{name: "Cline's older form", agent: "cline", files: map[string]string{cline: `{"mcpServers": {"gv": {` + here + `, "disabled": false}}}`}, state: Connected, removes: cline},
		{name: "the form of its command line program", agent: "cline", files: map[string]string{cline: `{"mcpServers": {"gv": {"transport": {"type": "stdio", ` + here + `}, "disabled": true}}}`}, state: Connected, off: true, removes: cline},
		{name: "that form with a moved program", agent: "cline", files: map[string]string{cline: `{"mcpServers": {"gv": {"transport": {"type": "stdio", ` + command("/old/graphvein") + `}, "metadata": {"a": 1}}}}`}, state: Change,
			after: `{"mcpServers": {"gv": {"transport": {"type": "stdio", ` + here + `}, "metadata": {"a": 1}}}}`, removes: cline},
		{name: "another server in that form", agent: "cline", files: map[string]string{cline: `{"mcpServers": {"gv": {"transport": {"type": "stdio", "command": "/bin/other", "args": ["mcp", "/src/shop"]}}}}`}, state: Add},

		{name: "Kilo Code's other file", agent: "kilo-code", files: map[string]string{kilo + "opencode.json": `{"mcp": {"gv": {` + list("/bin/graphvein") + `}}}`}, state: Connected, removes: kilo + "opencode.json"},
		{name: "the file of older versions", agent: "kilo-code", files: map[string]string{legacy: `{"mcpServers": {"gv": {` + here + `}}}`}, state: Connected, removes: legacy},
		{name: "that file with a moved program", agent: "kilo-code", files: map[string]string{legacy: `{"mcpServers": {"gv": {` + command("/old/graphvein") + `, "alwaysAllow": []}}}`}, state: Change,
			after: `{"mcpServers": {"gv": {` + here + `, "alwaysAllow": []}}}`, removes: legacy},
		{name: "switched off in the folder", agent: "kilo-code", files: map[string]string{kilo + "kilo.jsonc": `{"mcp": {"gv": {` + list("/bin/graphvein") + `}}}`, "/src/shop/.kilo/kilo.jsonc": `{"mcp": {"gv": {"enabled": false}}}`}, state: Connected, off: true, removes: kilo + "kilo.jsonc"},
		{name: "the folder's server has the name", agent: "kilo-code", files: map[string]string{kilo + "kilo.jsonc": `{"mcp": {"gv": {` + list("/bin/graphvein") + `}}}`, "/src/shop/kilo.json": `{"mcp": {"gv": {"type": "local", "command": ["other"]}}}`}, state: Add, removes: kilo + "kilo.jsonc"},
		{name: "the folder in the home folder wins", agent: "kilo-code", files: map[string]string{linuxHome + "/.kilo/kilo.json": `{"mcp": {"gv": {` + list("/bin/graphvein") + `}}}`, "/src/shop/kilo.json": `{"mcp": {"gv": {"type": "local", "command": ["other"]}}}`}, state: Connected, removes: linuxHome + "/.kilo/kilo.json"},
	}
	for _, c := range cases {
		files := linuxEditor()
		for name, text := range c.files {
			files[name] = text
		}
		s, target := linux(files).system(), Target{Path: "/src/shop"}
		p, err := s.Make(agent(t, c.agent), target, false)
		if err != nil || p.Manual != "" || p.State != c.state || p.Off != c.off || len(p.Unclear) != c.unclear {
			t.Errorf("%s: state %d, off %v, unclear %v, manual %q, %v", c.name, p.State, p.Off, p.Unclear, p.Manual, err)
		}
		if c.after != "" && string(p.After) != c.after {
			t.Errorf("%s: changed\n%s\nwant\n%s", c.name, p.After, c.after)
		}
		p, err = s.Make(agent(t, c.agent), target, true)
		changes := ""
		if p.State == Remove && p.Manual == "" {
			changes = p.File
		}
		if err != nil || changes != c.removes || changes != "" && strings.Contains(string(p.After), `"gv"`) {
			t.Errorf("%s: removes from %q, want %q, %v\n%s", c.name, changes, c.removes, err, p.After)
		}
	}
}

// TestKiloFile: a new entry goes where Kilo Code adds one itself.
func TestKiloFile(t *testing.T) {
	const dir = linuxHome + "/.config/kilo/"
	for has, want := range map[string]string{"": "kilo.jsonc", "kilo.json": "kilo.json", "opencode.json": "opencode.json", "config.json": "config.json"} {
		files := linuxEditor()
		if has != "" {
			files[dir+has] = "{}"
		}
		if p, err := linux(files).system().Make(agent(t, "kilo"), Target{Path: "/src/shop"}, false); err != nil || p.File != dir+want || p.Manual != "" {
			t.Errorf("with %q: %s %q %v", has, p.File, p.Manual, err)
		}
	}
}

// TestReplaced: a folder whose name the agent would change gets no lines to
// add by hand, which would not work either.
func TestReplaced(t *testing.T) {
	for _, c := range []struct{ agent, path, mark string }{
		{"vscode", "/src/${HOME}/shop", "${HOME}"}, {"vscode", "/src/a $home b", "$home"}, {"vscode", "/src/a$", ""}, {"vscode", "/src/5$/shop", ""},
		{"cline", "/src/${env:A}", "${env:A}"}, {"cline", "/src/$HOME", ""},
		{"kilo-code", "/src/{file:x}", "{file:x}"}, {"kilo-code", "/src/{env:A}", "{env:A}"}, {"kilo-code", "/src/{a}", ""},
		{"opencode", "/src/{env:A}", "{env:A}"}, {"opencode", "/src/{file:x}", "{file:x}"}, {"opencode", "/src/$HOME", ""},
	} {
		s := linux(linuxEditor()).system()
		p, err := s.Make(agent(t, c.agent), Target{Path: c.path}, false)
		var out strings.Builder
		p.Write(&out, s)
		if err != nil || (p.Refused != "") != (c.mark != "") {
			t.Errorf("%s %s: %q %v", c.agent, c.path, p.Refused, err)
		}
		if c.mark != "" && (p.After != nil || strings.Contains(out.String(), `"command"`) || !strings.Contains(out.String(), "would replace "+c.mark+" in the path "+c.path)) {
			t.Errorf("%s %s:\n%s", c.agent, c.path, out.String())
		}
	}
}

// text is all that a run prints for an agent, without the question.
func text(t *testing.T, s System, a Agent, remove bool) (Plan, string) {
	t.Helper()
	p, err := s.Make(a, Target{Path: "/src/shop"}, remove)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	p.Write(&out, s)
	if p.Manual != "" {
		out.WriteString(p.ByHand(s))
	}
	return p, out.String()
}

// TestDoubt: where a version, a variable, a setting or the form of a file
// leaves open whether the agent uses an entry, Graphvein says so. It neither
// writes one nor calls one connected.
func TestDoubt(t *testing.T) {
	const (
		copilot  = linuxHome + "/.copilot/mcp-config.json"
		cline    = linuxHome + "/.cline/data/settings/cline_mcp_settings.json"
		settings = linuxHome + "/.config/Code/User/settings.json"
		app      = "/usr/share/code/resources/app/package.json"
		clineAt  = linuxHome + "/.vscode/extensions/saoudrizwan.claude-dev-4.1.30/package.json"
		kiloAt   = linuxHome + "/.vscode/extensions/kilocode.kilo-code-7.11.3-linux-x64/LICENSE"
		entry    = `{"mcpServers": {"gv": {"command": "/bin/graphvein", "args": ["mcp", "/src/shop"]}}}`
		mark     = "\xef\xbb\xbf"
	)
	cases := []struct {
		name, agent, file string
		files             map[string]string // "" takes one away
		env               map[string]string
		want              string
	}{
		{"a byte order mark, Cline", "cline", cline, map[string]string{cline: mark + "{}"}, nil, "begins with a byte order mark, which Cline cannot read. Save it as UTF-8 without one"},
		{"a byte order mark, VS Code", "vscode", copilot, map[string]string{copilot: mark + "{}"}, nil, "begins with a byte order mark, which VS Code cannot read. Save it as UTF-8 without one"},
		{"a relative COPILOT_HOME", "vscode", "/work/x/mcp-config.json", nil, map[string]string{"COPILOT_HOME": "x"}, "COPILOT_HOME holds the relative path x, and VS Code can start in another folder. Give the full path"},
		{"a relative CLINE_DIR with blanks", "cline", "/work/x/data/settings/cline_mcp_settings.json", nil, map[string]string{"CLINE_DIR": " x "}, "CLINE_DIR holds the relative path x"},
		{"a relative XDG_CONFIG_HOME", "kilo-code", "/work/x/kilo/kilo.jsonc", nil, map[string]string{"XDG_CONFIG_HOME": "x"}, "XDG_CONFIG_HOME holds the relative path x"},
		{"the same for OpenCode", "opencode", "/work/x/opencode/opencode.json", nil, map[string]string{"XDG_CONFIG_HOME": "x"}, "XDG_CONFIG_HOME holds the relative path x"},
		{"Cline 4.1.20", "cline", cline, map[string]string{clineAt: "", strings.Replace(clineAt, "4.1.30", "4.1.20", 1): "{}"}, nil, "Cline 4.1.20 is installed, and only 4.1.21 and newer are certain to read this file. Update Cline"},
		{"Kilo Code 7.0.27", "kilo-code", linuxHome + "/.config/kilo/kilo.jsonc", map[string]string{kiloAt: "", strings.Replace(kiloAt, "7.11.3", "7.0.27", 1): "x"}, nil, "Kilo Code 7.0.27 is installed, and only 7.0.28 and newer"},
		{"VS Code 1.101", "vscode", linuxHome + "/.config/Code/User/mcp.json", map[string]string{app: `{"version": "1.101.2"}`}, nil, "VS Code 1.101.2 is installed, and only 1.102 and newer read this file. Update VS Code"},
		{"no MCP servers allowed", "vscode", copilot, map[string]string{settings: `{ // c
			"chat.mcp.access": "none", }`}, nil, `he setting chat.mcp.access in ` + settings + ` is "none", which can keep VS Code from starting this server.`},
	}
	for _, c := range cases {
		files := linuxEditor()
		for name, text := range c.files {
			if files[name] = text; text == "" {
				delete(files, name)
			}
		}
		com := linux(files)
		com.env = c.env
		s := com.system()
		a := agents(t, c.agent)
		if c.agent != "vscode" && c.agent != "opencode" {
			a = s.Variants(a)[0]
		}
		p, out := text(t, s, a, false)
		if p.State != Add || p.File != c.file || p.Manual == "" || !strings.Contains(out, c.want) || strings.Contains(out, "make this change yourself") {
			t.Errorf("%s: state %d, file %s\n%s", c.name, p.State, p.File, out)
		}
		// With the entry there.
		if !strings.HasSuffix(c.file, ".json") || strings.Contains(c.file, "User") || c.agent == "opencode" {
			continue
		}
		before := ""
		if strings.HasPrefix(files[c.file], mark) {
			before = mark
		}
		files[c.file] = before + entry
		if p, out = text(t, s, a, false); p.State != Connected || p.Open == "" || !strings.Contains(out, "but it is not certain that "+a.Name+" uses it: ") || strings.Contains(out, "is connected") {
			t.Errorf("%s, entry there: state %d\n%s", c.name, p.State, out)
		}
		if p, out = text(t, s, a, true); p.State != Remove || p.Manual != "" {
			t.Errorf("%s, removing: state %d\n%s", c.name, p.State, out)
		}
	}
}

// TestDiscoverySetting: VS Code's own list can be told to leave out
// ~/.copilot/mcp-config.json. The setting is named and never changed.
func TestDiscoverySetting(t *testing.T) {
	const settings = linuxHome + "/.config/Code/User/settings.json"
	const says = "The setting chat.mcp.discovery.enabled in " + settings + " keeps the servers of this file out of the list of VS Code itself; Copilot chats still use them."
	for value, named := range map[string]bool{"false": true, `{"copilot": false}`: true, "true": false, `{"windsurf": false}`: false, `{"copilot": true}`: false} {
		files := linuxEditor()
		files[settings] = `{"chat.mcp.discovery.enabled": ` + value + `}`
		s := linux(files).system()
		p, out := text(t, s, agents(t, "vscode"), false)
		if p.Manual != "" || strings.Contains(out, says) != named {
			t.Errorf("%s:\n%s", value, out)
		}
		files[p.File] = string(p.After)
		if p, out = text(t, s, agents(t, "vscode"), false); p.State != Connected || strings.Contains(out, says) != named {
			t.Errorf("%s, connected:\n%s", value, out)
		}
	}
}

// TestSwitchedOffName: a name GitHub Copilot does not start is not given to a
// new entry, and the file that switches an entry off is named.
func TestSwitchedOffName(t *testing.T) {
	files := linuxEditor()
	files[linuxHome+"/.copilot/settings.json"] = `{"disabledMcpServers": ["graphvein"]}`
	s := linux(files).system()
	p, _ := text(t, s, agents(t, "vscode"), false)
	if p.Name != "graphvein-shop" {
		t.Errorf("name %s", p.Name)
	}
	files[p.File] = `{"mcpServers": {"graphvein": {"command": "/old/graphvein", "args": ["mcp", "/src/shop"]}}}`
	p, out := text(t, s, agents(t, "vscode"), false)
	if p.State != Change || !strings.Contains(out, "switched off in "+linuxHome+"/.copilot/settings.json") || !strings.Contains(p.Done(), "switched off in "+linuxHome+"/.copilot/settings.json") {
		t.Errorf("%s\n%s", out, p.Done())
	}
	files[p.File] = string(p.After)
	if _, out = text(t, s, agents(t, "vscode"), false); !strings.Contains(out, `as "graphvein", but it is switched off in `+linuxHome+"/.copilot/settings.json.") {
		t.Error(out)
	}
}

// TestSharedNote: who else reads a file is said of the common file only.
func TestSharedNote(t *testing.T) {
	const profile = linuxHome + "/.config/Code/User/mcp.json"
	const legacy = linuxHome + "/.config/Code/User/globalStorage/kilocode.kilo-code/settings/mcp_settings.json"
	files := linuxEditor()
	files[profile] = `{"servers": {"gv": {"command": "/old/graphvein", "args": ["mcp", "/src/shop"]}}}`
	files[legacy] = `{"mcpServers": {"gv": {"command": "/old/graphvein", "args": ["mcp", "/src/shop"]}}}`
	s := linux(files).system()
	for _, id := range []string{"vscode", "kilo-code"} {
		for _, remove := range []bool{false, true} {
			if p, out := text(t, s, s.Variants(agents(t, id))[0], remove); p.File != profile && p.File != legacy || strings.Contains(out, "applies to") {
				t.Errorf("%s, remove %v, %s:\n%s", id, remove, p.File, out)
			}
		}
	}
	// An old VS Code beside a new Insiders is not named.
	files["/usr/share/code/resources/app/package.json"] = `{"version": "1.120.0"}`
	files["/usr/share/code-insiders/resources/app/package.json"] = `{"version": "1.153.0-insider"}`
	files["/usr/share/code-insiders/resources/app/product.json"] = `{"nameShort": "Code - Insiders"}`
	if _, out := text(t, s, agents(t, "vscode-insiders"), false); !strings.Contains(out, "\nVS Code Insiders and GitHub Copilot CLI read this file, so") {
		t.Error(out)
	}
	// Nor does it take away the entry that only the others read.
	delete(files, profile)
	files[linuxHome+"/.copilot/mcp-config.json"] = `{"mcpServers": {"gv": {"command": "/bin/graphvein", "args": ["mcp", "/src/shop"]}}}`
	p, out := text(t, s, agents(t, "vscode"), true)
	if p.State != Absent || !strings.HasPrefix(out, profile+" has no entry that starts") || !strings.Contains(out, `The entry "gv" in `+linuxHome+"/.copilot/mcp-config.json is for this index too. It stays, because") {
		t.Errorf("state %d\n%s", p.State, out)
	}
	if p, _ = text(t, s, agents(t, "vscode-insiders"), true); p.State != Remove {
		t.Errorf("Insiders: state %d", p.State)
	}
}

// TestRemoteProfile: an old editor's server reads the profile file in its own
// folder.
func TestRemoteProfile(t *testing.T) {
	files := map[string]string{linuxHome + "/.vscode-server/bin/1/package.json": `{"version": "1.130.0"}`}
	if p, _ := text(t, linux(files).system(), agents(t, "vscode"), false); p.File != linuxHome+"/.vscode-server/data/User/mcp.json" || p.Manual != "" {
		t.Errorf("%s %q", p.File, p.Manual)
	}
}

// TestRunningExtension: the editor's own list says which version runs.
func TestRunningExtension(t *testing.T) {
	const at = linuxHome + "/.vscode/extensions/"
	const user = linuxHome + "/.config/Code/User/"
	item := func(v string) string {
		return `[{"identifier": {"id": "Saoudrizwan.claude-dev", "uuid": "x"}, "version": "` + v + `"}]`
	}
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"an older one runs":   {map[string]string{at + "extensions.json": item("3.89.2")}, "Cline in VS Code 3.89.2"},
		"the newer one runs":  {map[string]string{at + "extensions.json": item("4.1.30")}, "Cline 4.1.30"},
		"none runs":           {map[string]string{at + "extensions.json": "[]"}, ""},
		"a list with a fault": {map[string]string{at + "extensions.json": "["}, "Cline 4.1.30"},
		"in another profile":  {map[string]string{at + "extensions.json": "[]", user + "globalStorage/storage.json": `{"userDataProfiles": [{"location": "a", "name": "Work"}]}`, user + "profiles/a/extensions.json": item("4.1.30")}, "Cline 4.1.30"},
	} {
		c.files[at+"saoudrizwan.claude-dev-3.89.2/x"], c.files[at+"saoudrizwan.claude-dev-4.1.30/x"] = "", ""
		s := linux(c.files).system()
		got := ""
		if a := s.Variants(agents(t, "cline"))[0]; a.in.known {
			got = a.Name + " " + a.in.version.String()
		}
		if got != c.want || s.Installed(agents(t, "cline")) != (c.want != "") {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// TestOtherProduct: an editor made from VS Code can have a command named code.
func TestOtherProduct(t *testing.T) {
	c := computer{os: "linux", home: linuxHome, exe: "/bin/graphvein", programs: map[string]string{"code": "/opt/cursor/bin/code"},
		files: map[string]string{"/opt/cursor/resources/app/package.json": `{"version": "2.4.21"}`, "/opt/cursor/resources/app/product.json": `{"nameShort": "Cursor"}`, "/opt/cursor/data/user-data/x": ""}}
	if s := c.system(); s.editorFound(editors[0]) || s.portable(editors[0]) != "" {
		t.Error("Cursor was taken for VS Code")
	}
}

// TestUninstalledEditor: VS Code was uninstalled, its settings and extensions
// are still there, and VS Code Insiders is in use.
func TestUninstalledEditor(t *testing.T) {
	home := `C:\Users\Ada`
	at := "C:/Users/Ada/AppData/Local/Programs/Microsoft VS Code Insiders"
	cmd := "@echo off\r\nsetlocal\r\n\"%~dp0..\\Code - Insiders.exe\" \"%~dp0..\\c8a9e84ff2\\resources\\app\\out\\cli.js\" %*\r\n"
	files := map[string]string{
		"C:/Users/Ada/AppData/Roaming/Code/User/settings.json":                                "{}",
		"C:/Users/Ada/.vscode/argv.json":                                                      "{}",
		"C:/Users/Ada/.vscode/extensions/saoudrizwan.claude-dev-3.89.2/package.json":          "{}",
		"C:/Users/Ada/AppData/Roaming/Code - Insiders/User/settings.json":                     "{}",
		"C:/Users/Ada/.vscode-insiders/extensions/saoudrizwan.claude-dev-4.1.30/package.json": "{}",
		at + "/bin/code-insiders.cmd":                                                         cmd,
		at + "/c8a9e84ff2/resources/app/package.json":                                         `{"version": "1.153.0-insider"}`,
		at + "/c8a9e84ff2/resources/app/product.json":                                         `{"nameShort": "Code - Insiders"}`,
	}
	c := computer{os: "windows", home: home, exe: `C:\x\graphvein.exe`, programs: map[string]string{"code-insiders": at + "/bin/code-insiders"}, files: files}
	s := c.system()
	if s.editorFound(editors[0]) || !s.editorFound(editors[1]) {
		t.Errorf("VS Code found: %v, Insiders found: %v", s.editorFound(editors[0]), s.editorFound(editors[1]))
	}
	for _, a := range s.Listed() {
		if a.ID == "vscode" || strings.Contains(a.Name, " in VS Code") {
			t.Errorf("the list names %s", a.Name)
		}
	}
	if b, ok := s.editorBuild(editors[1]); !ok || b.version != (version{1, 153, 0}) {
		t.Errorf("Insiders: %v %v", b, ok)
	}
}

// TestPnpmOnWindows: the command of a global pnpm install is a .cmd file.
func TestPnpmOnWindows(t *testing.T) {
	c := computer{os: "windows", home: `C:\Users\Ada B`, exe: `C:\Users\Ada B\AppData\Local\pnpm\global\5\.pnpm\@graphvein+win32-x64@1.0.0\node_modules\@graphvein\win32-x64\graphvein.exe`,
		programs: map[string]string{"graphvein": "x"}, files: onlyInsiders()}
	for id, install := range map[string]bool{"vscode-insiders": true, "cline": true, "kilo-code": true, "codex": false} {
		p, out := text(t, c.system(), c.system().Variants(agents(t, id))[0], false)
		if p.Install != install || install && (p.After != nil || !strings.Contains(out, "  pnpm remove -g graphvein\n  npm install -g graphvein\n  graphvein connect "+id) || !strings.Contains(out, "through pnpm.")) {
			t.Errorf("%s: %v\n%s", id, p.Install, out)
		}
	}
}
