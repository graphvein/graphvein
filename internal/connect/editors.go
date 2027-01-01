package connect

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

// editor is VS Code or VS Code Insiders. Both are built from one source, and
// only these names differ (product.json of microsoft/vscode), so the code
// below never asks which of them it works for.
type editor struct {
	id      string // the agent's ID
	name    string // the name users read
	program string // applicationName
	data    string // nameShort, the folder with the user's settings
	dot     string // dataFolderName, the folder with the extensions
	server  string // serverDataFolderName, the same two on a remote computer
	folder  string // win32DirName, where Windows installs it
	app     string // nameLong, the app on macOS
}

var editors = []editor{
	{"vscode", "VS Code", "code", "Code", ".vscode", ".vscode-server", "Microsoft VS Code", "Visual Studio Code"},
	{"vscode-insiders", "VS Code Insiders", "code-insiders", "Code - Insiders", ".vscode-insiders", ".vscode-server-insiders", "Microsoft VS Code Insiders", "Visual Studio Code - Insiders"},
}

// extension is an agent that runs inside an editor.
type extension struct {
	id       string  // publisher and name
	settings string  // the file in its storage folder that older versions read
	old      version // older ones read that file
	current  version // these and newer ones read one file in the home folder, whatever the editor
}

var extensions = map[string]extension{
	// 4.1.0 to 4.1.20 held an old and a new Cline and chose one of them on
	// each computer, so nothing on the disk says which file they read.
	// Kilo Code before 7.0.28 did not read kilo.jsonc.
	"cline":     {"saoudrizwan.claude-dev", "cline_mcp_settings.json", version{4, 1, 0}, version{4, 1, 21}},
	"kilo-code": {"kilocode.kilo-code", "mcp_settings.json", version{7, 0, 0}, version{7, 0, 28}},
}

// Which files the versions of VS Code read by default, from the source at the
// tags before and after each (ADR 0129).
var (
	copilotHome = version{1, 142, 0} // ~/.copilot/mcp-config.json
	dotMcp      = version{1, 118, 0} // .mcp.json of the opened folder
	profileFile = version{1, 102, 0} // mcp.json of the profile
	// The first Kilo Code known to start a server in its cwd.
	kiloFolder = version{7, 5, 0}
)

type version [3]int

func (v version) before(w version) bool { return slices.Compare(v[:], w[:]) < 0 }

func (v version) String() string {
	if v[2] == 0 {
		return fmt.Sprintf("%d.%d", v[0], v[1])
	}
	return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2])
}

// readVersion reads the start of text, as 1.153.0 in "1.153.0-insider".
func readVersion(text string) (v version, ok bool) {
	n, _ := fmt.Sscanf(text, "%d.%d.%d", &v[0], &v[1], &v[2])
	return v, n == 3
}

func editorOf(a Agent) (editor, bool) {
	i := slices.IndexFunc(editors, func(e editor) bool { return e.id == a.ID })
	if i < 0 {
		return editor{}, false
	}
	return editors[i], true
}

// wsl reports whether graphvein runs in the Windows Subsystem for Linux.
func (s System) wsl() bool { return s.OS == "linux" && s.Getenv("WSL_DISTRO_NAME") != "" }

// installFolders are the places an installed editor can stand in: where its
// command is, and where its installers put it.
func (s System) installFolders(e editor) []string {
	var out []string
	if at, err := s.LookPath(e.program); err == nil {
		// WSL also finds the command of the editor on Windows, which reads
		// the settings on Windows.
		if at = s.slash(s.Resolve(at)); !s.wsl() || !strings.HasPrefix(at, "/mnt/") {
			// Other editors have a command named code, too.
			if install := s.parent(s.parent(at)); s.productName(s.appFolder(e, install)) == e.data {
				out = append(out, install)
			}
		}
	}
	home := s.slash(s.Home)
	switch s.OS {
	case "windows":
		out = append(out, s.env("LOCALAPPDATA", home+"/AppData/Local")+"/Programs/"+e.folder, s.env("ProgramFiles", "C:/Program Files")+"/"+e.folder)
	case "darwin":
		for _, apps := range []string{"/Applications/", home + "/Applications/"} {
			out = append(out, apps+e.app+".app/Contents/Resources/app")
		}
	default:
		out = append(out, "/usr/share/"+e.program, "/snap/"+e.program+"/current/usr/share/"+e.program)
	}
	return out
}

// appFolder is the folder of the editor's program files below an install
// folder. On Windows it can stand in a folder named after the build, which
// the command there names.
func (s System) appFolder(e editor, install string) string {
	if s.OS == "darwin" {
		return install
	}
	if s.OS == "windows" {
		text, _ := s.ReadFile(install + "/bin/" + e.program + ".cmd")
		if _, rest, ok := strings.Cut(string(text), `"%~dp0..\`); ok {
			if _, rest, ok = strings.Cut(rest, `"%~dp0..\`); ok {
				if build, _, ok := strings.Cut(rest, `\resources\app\`); ok && !strings.ContainsAny(build, `\/"`) {
					return install + "/" + build + "/resources/app"
				}
			}
		}
	}
	return install + "/resources/app"
}

// productName is the nameShort of the editor whose program files stand in app.
func (s System) productName(app string) string {
	var p struct{ NameShort string }
	if text, err := s.ReadFile(app + "/product.json"); err != nil || json.Unmarshal(text, &p) != nil {
		return ""
	}
	return p.NameShort
}

// build is the version of an editor that Graphvein found.
type build struct {
	version version
	early   bool // an Insiders build, which can lack a part of its version
	remote  bool // the editor's server, for windows opened from another computer
}

// reads reports whether the build has what came with version v.
func (b build) reads(v version) bool {
	return !b.version.before(v) && !(b.early && b.version == v)
}

// editorBuild is the installed editor, read from its package.json: its command
// would start the editor's program. On a remote computer it is the newest
// server there.
func (s System) editorBuild(e editor) (build, bool) {
	read := func(folder string) (build, bool) {
		var p struct{ Version string }
		text, err := s.ReadFile(folder + "/package.json")
		if err != nil || json.Unmarshal(text, &p) != nil {
			return build{}, false
		}
		v, ok := readVersion(p.Version)
		return build{version: v, early: strings.Contains(p.Version, "-")}, ok
	}
	for _, install := range s.installFolders(e) {
		if app := s.appFolder(e, install); s.productName(app) == e.data {
			if b, ok := read(app); ok {
				return b, true
			}
		}
	}
	var newest build
	found := false
	server := s.slash(s.Home) + "/" + e.server
	for in, below := range map[string]string{server + "/bin": "", server + "/cli/servers": "/server"} {
		for _, name := range s.List(in) {
			if b, ok := read(in + "/" + name + below); ok && (!found || newest.version.before(b.version)) {
				newest, found = b, true
			}
		}
	}
	newest.remote = found
	return newest, found
}

// portable is the data folder of an editor in portable mode, "" without one.
func (s System) portable(e editor) string {
	for _, install := range s.installFolders(e) {
		data := install + "/data"
		if s.OS == "darwin" {
			// Beside the app: X.app/Contents/Resources/app is four levels down.
			data = path.Clean(install+"/../../../..") + "/" + e.program + "-portable-data"
		}
		if s.Exists(data + "/user-data") {
			return data
		}
	}
	return ""
}

// userFolder holds the settings of the editor's default profile.
func (s System) userFolder(e editor) string {
	if data := s.portable(e); data != "" {
		return data + "/user-data/User"
	}
	home := s.slash(s.Home)
	base := s.env("XDG_CONFIG_HOME", home+"/.config")
	switch s.OS {
	case "windows":
		base = s.env("APPDATA", home+"/AppData/Roaming")
	case "darwin":
		base = home + "/Library/Application Support"
	}
	return s.env("VSCODE_APPDATA", base) + "/" + e.data + "/User"
}

// editorFound reports an editor whose program is here. Its settings and
// extensions stay behind when it is uninstalled, so they say nothing.
func (s System) editorFound(e editor) bool {
	_, ok := s.editorBuild(e)
	return ok
}

// hosts are the editors whose extensions count: those that are here, or both
// when neither was found, since one can stand in a place of its own.
func (s System) hosts() []editor {
	var out []editor
	for _, e := range editors {
		if s.editorFound(e) {
			out = append(out, e)
		}
	}
	if len(out) == 0 {
		return editors
	}
	return out
}

// installedExtension is an extension as one editor has it.
type installedExtension struct {
	editor  editor
	version version // the newest one installed
	known   bool    // false when only its storage folder is there
	storage string
}

// findExtension looks for an extension in an editor and in the editor's
// server for remote windows.
func (s System) findExtension(x extension, e editor) (installedExtension, bool) {
	home := s.slash(s.Home)
	remote := home + "/" + e.server
	places := []struct{ extensions, user string }{
		{home + "/" + e.dot + "/extensions", s.userFolder(e)},
		{remote + "/extensions", remote + "/data/User"},
	}
	if data := s.portable(e); data != "" {
		places[0].extensions = data + "/extensions"
	}
	for _, at := range places {
		out := installedExtension{editor: e, storage: at.user + "/globalStorage/" + x.id}
		add := func(text string) {
			if v, ok := readVersion(text); ok && (!out.known || out.version.before(v)) {
				out.version, out.known = v, true
			}
		}
		// The editor runs what its list names. Folders of other versions can
		// stand beside it. A profile can have a list of its own.
		lists := []string{at.extensions + "/extensions.json"}
		for _, p := range s.profiles(at.user) {
			if !p.UseDefaultFlags.Extensions {
				lists = append(lists, p.folder+"/extensions.json")
			}
		}
		listed := false
		for i, file := range lists {
			var list []struct {
				Identifier struct{ ID string }
				Version    string
			}
			text, err := s.ReadFile(file)
			if err != nil || json.Unmarshal(text, &list) != nil || out.known || i > 0 && !listed {
				continue
			}
			listed = true
			for _, item := range list {
				if strings.EqualFold(item.Identifier.ID, x.id) {
					add(item.Version)
				}
			}
		}
		names := s.List(at.extensions)
		if !listed {
			var removed map[string]bool // uninstalled, and deleted at the next start
			if text, err := s.ReadFile(at.extensions + "/.obsolete"); err == nil {
				_ = json.Unmarshal(text, &removed)
			}
			for _, name := range names {
				if rest, ok := strings.CutPrefix(strings.ToLower(name), x.id+"-"); ok && !removed[name] {
					add(rest)
				}
			}
		}
		// An uninstalled extension leaves its storage folder.
		if out.known || !listed && names == nil && s.Exists(out.storage) {
			return out, true
		}
	}
	return installedExtension{}, false
}

// Variants are the settings of an agent that are connected one by one. Most
// agents have one. An extension has one for all editors, and one more for each
// editor that holds a version old enough to keep a file of its own.
func (s System) Variants(a Agent) []Agent {
	x, ok := extensions[a.ID]
	if !ok {
		return []Agent{a}
	}
	var out []Agent
	shared, needed := a, false
	for _, e := range s.hosts() {
		at, found := s.findExtension(x, e)
		switch {
		case !found:
		case at.known && at.version.before(x.old):
			own := a
			own.Name, own.in = a.Name+" in "+e.name, at
			own.Check = "MCP Servers in " + own.Name
			out = append(out, own)
		default:
			if needed = true; at.known && (!shared.in.known || shared.in.version.before(at.version)) {
				shared.in = at
			}
		}
	}
	if needed || len(out) == 0 {
		out = append([]Agent{shared}, out...)
	}
	return out
}

// Listed are the agents graphvein connect names without an agent. Of the two
// editors it names those that are here, and VS Code when neither is.
func (s System) Listed() []Agent {
	var here []bool
	for _, e := range editors {
		here = append(here, s.editorFound(e))
	}
	var out []Agent
	for _, a := range Agents {
		if i := slices.IndexFunc(editors, func(e editor) bool { return e.id == a.ID }); i >= 0 && !here[i] && (i > 0 || slices.Contains(here, true)) {
			continue
		}
		out = append(out, s.Variants(a)...)
	}
	return out
}

// notFound adds to the sentence that an editor or an extension is missing.
func (s System) notFound(a Agent) string {
	note := ""
	if _, ok := editorOf(a); ok {
		for _, e := range editors {
			if e.id != a.ID && s.editorFound(e) {
				note += fmt.Sprintf(" %s was found: for it, run graphvein connect %s.", e.name, e.id)
			}
		}
	} else if _, ok := extensions[a.ID]; !ok {
		return ""
	}
	if s.wsl() {
		note += fmt.Sprintf(" This terminal runs in WSL, which has settings of its own. For folders that you open on Windows, run this command in a terminal on Windows, where %s is installed.", a.Name)
	}
	return note
}

// profile is a profile of an editor beside the default one.
type profile struct {
	Name            string
	Location        any // the folder's name
	UseDefaultFlags struct{ Mcp, Extensions bool }
	folder          string
}

// profiles are the profiles kept in a user folder.
func (s System) profiles(user string) []profile {
	var state struct{ UserDataProfiles []profile }
	text, err := s.ReadFile(user + "/globalStorage/storage.json")
	if err != nil || json.Unmarshal(text, &state) != nil {
		return nil
	}
	var out []profile
	for _, p := range state.UserDataProfiles {
		if name, ok := p.Location.(string); ok {
			p.folder = user + "/profiles/" + name
			out = append(out, p)
		}
	}
	return out
}

// marks are the texts an agent replaces in its settings, wherever they stand.
var marks = map[string]*regexp.Regexp{
	"vscode":          regexp.MustCompile(`\$(\{[^}]*\}|[A-Za-z_][A-Za-z0-9_]*)`),
	"vscode-insiders": regexp.MustCompile(`\$(\{[^}]*\}|[A-Za-z_][A-Za-z0-9_]*)`),
	"cline":           regexp.MustCompile(`\$\{env:[^}]+\}`),
	"kilo-code":       regexp.MustCompile(`\{(env|file):[^}]+\}`),
	"opencode":        regexp.MustCompile(`\{(env|file):[^}]+\}`),
}

// replaced is the first text in a new entry that the agent would replace with
// something else, and the path that holds it.
func (s System) replaced(a Agent, t Target) (mark, in string) {
	pattern := marks[a.ID]
	if pattern == nil {
		return "", ""
	}
	for _, word := range append(s.Launch(), s.args(t)...) {
		if m := pattern.FindString(word); m != "" {
			return m, word
		}
	}
	return "", ""
}

// relative is the doubt about a variable that moves the agent's settings and
// holds a relative path: the agent reads it from the folder it starts in.
// Only the first of the names that is set counts.
func (s System) relative(a Agent, names ...string) doubt {
	for _, name := range names {
		v := strings.TrimSpace(s.Getenv(name))
		if v == "" {
			continue
		}
		if s.absolute(v) {
			break
		}
		return doubt{why: fmt.Sprintf("%s holds the relative path %s, and %s can start in another folder", name, v, a.Name), advice: "Give the full path in it, also where " + a.Name + " starts, then run this command again."}
	}
	return doubt{}
}

// editorSettings are the user's settings of an editor that decide which
// servers it starts.
func (s System) editorSettings(user string) (access string, discovery any) {
	text, err := s.ReadFile(user + "/settings.json")
	if err != nil {
		return "", nil
	}
	root, err := parseJSON(text, true)
	if err != nil {
		return "", nil
	}
	if m := root.member("chat.mcp.access"); m != nil {
		access, _ = m.value.decoded.(string)
	}
	if m := root.member("chat.mcp.discovery.enabled"); m != nil {
		discovery = m.value.decoded
	}
	return access, discovery
}

// readers are the programs here that read ~/.copilot/mcp-config.json.
func (s System) readers(of editor) string {
	var out []string
	for _, e := range editors {
		if b, ok := s.editorBuild(e); ok && b.reads(copilotHome) || e == of {
			out = append(out, e.name)
		}
	}
	return list(append(out, "GitHub Copilot CLI"))
}

// commandAndArgs is a server's program and arguments in two settings.
func commandAndArgs(command []string) []field {
	return []field{{"command", command[0]}, {"args", command[1:]}}
}

// editorLayout is where VS Code keeps servers. Its own list also shows those
// of the opened folder.
func (s System) editorLayout(p *Plan, e editor) jsonLayout {
	b, known := s.editorBuild(e)
	now := !known || b.reads(copilotHome)
	home, user := s.folders(p.Agent)[0], s.userFolder(e)
	if b.remote {
		user = s.slash(s.Home) + "/" + e.server + "/data/User"
	}
	folder := s.clean(p.Target.Path)
	l := jsonLayout{
		sources: []jsonSource{
			// VS Code's own list starts these servers in the home folder,
			// whatever their cwd says.
			{path: home + "/mcp-config.json", places: [][]string{{"mcpServers"}}, noMark: true, copilot: true, hidden: !now, optional: !now},
			{path: user + "/mcp.json", places: [][]string{{"servers"}}, lenient: true, cwd: true, optional: now},
		},
		parent: []string{"mcpServers"},
		fields: commandAndArgs,
		entry: func(command []string) []field {
			return slices.Concat([]field{{"type", "stdio"}}, commandAndArgs(command), []field{{"tools", []string{"*"}}})
		},
		notes:    []string{s.readers(e) + " read this file, so the change applies to each of them."},
		addNotes: []string{p.Agent.Name + " can ask whether you trust this server when it first starts it."},
		strict:   true,
	}
	if !p.Target.Project { // a project has no folder to open
		l.sources = append(l.sources, jsonSource{path: folder + "/.vscode/mcp.json", places: [][]string{{"servers"}}, lenient: true, cwd: true, project: true, workspace: folder})
		shared := jsonSource{path: folder + "/.mcp.json", places: [][]string{{"mcpServers"}}, project: true, noMark: true, lenient: now, bare: now, copilot: now}
		if !known || b.reads(dotMcp) {
			l.sources = append(l.sources, shared)
		}
		// GitHub Copilot reads this one in place of a missing .mcp.json.
		if now && !s.Exists(shared.path) {
			shared.path, shared.bare = folder+"/.github/mcp.json", false
			l.sources = append(l.sources, shared)
		}
	}
	access, discovery := "", any(nil)
	if !b.remote { // the user's settings stand on the computer with the window
		access, discovery = s.editorSettings(user)
	}
	if now {
		l.doubt = s.relative(p.Agent, "COPILOT_HOME")
		l.offFile = home + "/settings.json"
		if text, err := s.ReadFile(l.offFile); err == nil {
			if root, err := parseJSON(text, true); err != nil {
				p.unread(l.offFile)
			} else if m := root.member("disabledMcpServers"); m != nil {
				l.disabled, _ = stringsOf(m.value.decoded)
			}
		}
		if on, ok := discovery.(map[string]any); discovery == false || ok && on["copilot"] == false {
			l.about = []string{fmt.Sprintf("The setting chat.mcp.discovery.enabled in %s keeps the servers of this file out of the list of %s itself; Copilot chats still use them.", s.native(user+"/settings.json"), e.name)}
		}
	} else {
		l.into, l.parent, l.notes = 1, []string{"servers"}, nil
		l.entry = func(command []string) []field {
			return append([]field{{"type", "stdio"}}, commandAndArgs(command)...)
		}
		if !b.remote {
			names := []string{"VSCODE_APPDATA"}
			if s.OS == "linux" {
				names = append(names, "XDG_CONFIG_HOME")
			}
			l.doubt = s.relative(p.Agent, names...)
			for _, other := range s.profiles(user) {
				if !other.UseDefaultFlags.Mcp {
					l.addNotes = append(l.addNotes, fmt.Sprintf("Your profile %q has a file of its own. To use Graphvein in it, add the same lines to %s.", other.Name, s.native(other.folder+"/mcp.json")))
				}
			}
		}
	}
	switch {
	case !known:
		l.doubt = doubt{why: "Graphvein could not find out which version of " + e.name + " is installed", everywhere: true}
		l.addNotes = append(l.addNotes, fmt.Sprintf("This file needs VS Code %s or newer. In an older one, run MCP: Open User Configuration and add the server there.", copilotHome))
	case !b.reads(profileFile):
		l.doubt = doubt{why: fmt.Sprintf("%s %s is installed, and only %s and newer read this file", e.name, b.version, profileFile), advice: "Update " + e.name + ", then run this command again."}
	case access != "" && access != "all":
		l.doubt = doubt{why: fmt.Sprintf("the setting chat.mcp.access in %s is %q, which can keep %s from starting this server", s.native(user+"/settings.json"), access, e.name), advice: "Set it to \"all\", then run this command again.", everywhere: true}
	}
	return l
}

// extensionLayout is where Cline and Kilo Code keep servers.
func (s System) extensionLayout(p *Plan) jsonLayout {
	x, in := extensions[p.Agent.ID], p.Agent.in
	servers := [][]string{{"mcpServers"}}
	l := jsonLayout{sources: []jsonSource{{path: in.storage + "/settings/" + x.settings, places: servers, cwd: true, noMark: true}},
		parent: servers[0], fields: commandAndArgs, entry: commandAndArgs, strict: true}
	if in.known && in.version.before(x.old) {
		return l
	}
	if !in.known {
		l.doubt.why = "Graphvein could not find out which version of " + p.Agent.Name + " is installed"
		l.addNotes = []string{fmt.Sprintf("This file needs %s %s or newer.", p.Agent.Name, x.current)}
	} else if in.version.before(x.current) {
		l.doubt = doubt{why: fmt.Sprintf("%s %s is installed, and only %s and newer are certain to read this file", p.Agent.Name, in.version, x.current), advice: "Update " + p.Agent.Name + ", then run this command again."}
	}
	moved := []string{"CLINE_MCP_SETTINGS_PATH", "CLINE_DATA_DIR", "CLINE_DIR"}
	if p.Agent.ID == "kilo-code" {
		moved = []string{"XDG_CONFIG_HOME"}
	}
	if d := s.relative(p.Agent, moved...); d.why != "" && l.doubt.why == "" {
		l.doubt = d
	}
	if p.Agent.ID == "cline" {
		l.sources[0].path = s.env("CLINE_MCP_SETTINGS_PATH", s.folders(p.Agent)[0]+"/cline_mcp_settings.json")
		l.notes = []string{"From version 4.1.21, Cline reads this file in every editor and in its command line program, so the change applies to all of them."}
		return l
	}
	l.notes = []string{"From version 7.0.28, Kilo Code reads this file in every editor and in its command line program, so the change applies to all of them."}
	l.parent = []string{"mcp"}
	l.fields = func(command []string) []field {
		return []field{{"type", "local"}, {"command", command}}
	}
	l.entry = l.fields
	l.sources, l.into = s.kiloSources(p)
	return l
}

// kiloSources are the files Kilo Code joins, the strongest first, and the one
// it adds servers to itself (packages/opencode/src/config of Kilo-Org/kilocode).
func (s System) kiloSources(p *Plan) (out []jsonSource, into int) {
	folderKnown := p.Agent.in.known && !p.Agent.in.version.before(kiloFolder)
	add := func(project bool, folder string, names ...string) {
		for _, name := range names {
			at := jsonSource{path: folder + "/" + name, places: [][]string{{"mcp"}}, lenient: true, cwd: folderKnown, project: project}
			if !slices.ContainsFunc(out, func(o jsonSource) bool { return o.path == at.path }) {
				out = append(out, at)
			}
		}
	}
	home, config := s.slash(s.Home), s.folders(p.Agent)[0]
	inFolder := []string{"opencode.json", "opencode.jsonc", "kilo.json", "kilo.jsonc"}
	if dir := s.env("KILO_CONFIG_DIR", ""); dir != "" {
		add(false, dir, inFolder...)
	}
	add(false, home+"/.kilo", inFolder...)
	add(false, home+"/.kilocode", inFolder...)
	dirs := s.upwards(p.Target)
	if p.Target.Project {
		dirs = nil // no folder to open
	}
	for _, dir := range slices.Backward(dirs) {
		add(true, dir+"/.kilo", inFolder...)
		add(true, dir+"/.kilocode", inFolder...)
	}
	for _, name := range []string{"opencode", "kilo"} {
		for _, dir := range dirs {
			add(true, dir, name+".jsonc", name+".json")
		}
	}
	if file := s.env("KILO_CONFIG", ""); file != "" {
		add(false, path.Dir(file), path.Base(file))
	}
	add(false, config, "opencode.jsonc", "opencode.json", "kilo.jsonc", "kilo.json", "config.json")
	// The form of older versions, which it still reads.
	older := func(project bool, file string) {
		out = append(out, jsonSource{path: file, places: [][]string{{"mcpServers"}}, project: project, optional: true})
	}
	for _, dir := range dirs[:min(len(dirs), 1)] {
		older(true, dir+"/.kilo/mcp.json")
		older(true, dir+"/.kilocode/mcp.json")
	}
	x := extensions[p.Agent.ID]
	older(false, s.userFolder(editors[0])+"/globalStorage/"+x.id+"/settings/"+x.settings)
	use := config + "/kilo.jsonc"
	for _, name := range []string{"kilo.jsonc", "kilo.json", "opencode.jsonc", "opencode.json", "config.json"} {
		if s.Exists(config + "/" + name) {
			use = config + "/" + name
			break
		}
	}
	return out, slices.IndexFunc(out, func(o jsonSource) bool { return o.path == use })
}
