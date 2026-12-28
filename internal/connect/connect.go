// Package connect tells coding agents how to start graphvein mcp. It works
// out the change one agent needs for one repository on this computer, shows
// it, and makes it when the user has said yes. It opens no network
// connection, never writes into the repository, and changes only Graphvein's
// own entry of a settings file (ADR 0129).
package connect

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"reflect"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// CheckPath refuses a folder whose name cannot be shown, written or quoted
// for certain.
func CheckPath(p, goos string) error {
	if !utf8.ValidString(p) || strings.ContainsFunc(p, unicode.IsControl) {
		return fmt.Errorf("the folder name %q holds a control character or is not valid UTF-8; rename the folder to connect it", p)
	}
	if goos == "windows" && strings.ContainsAny(p, runInDouble) && strings.ContainsAny(p, endSingle) {
		return fmt.Errorf("the folder name %q holds quotes and other characters that a terminal reads as a command; rename the folder to connect it", p)
	}
	return nil
}

// Agent is a coding agent Graphvein knows how to connect.
type Agent struct {
	ID      string // the name on the command line
	Name    string // the name users read
	Program string // its command, "" when it has none that lists servers
	Check   string // how to see that it is connected
	aliases []string
}

// Agents are the agents in the order graphvein connect lists them.
var Agents = []Agent{
	{ID: "claude-code", Name: "Claude Code", Program: "claude", Check: "claude mcp list", aliases: []string{"claude"}},
	{ID: "codex", Name: "Codex", Program: "codex", Check: "/mcp in Codex"},
	{ID: "opencode", Name: "OpenCode", Program: "opencode", Check: "opencode mcp list"},
	{ID: "t3-code", Name: "T3 Code", Check: "Settings, Tools in T3 Code", aliases: []string{"t3code", "t3"}},
	{ID: "antigravity", Name: "Google Antigravity", Program: "agy", Check: "agy mcp list, or Plugins, Installed, MCP Servers in the app", aliases: []string{"agy"}},
}

// Find returns the agent with this ID or alias.
func Find(name string) (Agent, bool) {
	for _, a := range Agents {
		if a.ID == name || slices.Contains(a.aliases, name) {
			return a, true
		}
	}
	return Agent{}, false
}

// System is what a plan needs to know about this computer. Tests describe
// other systems with it.
type System struct {
	OS         string // runtime.GOOS
	Home       string
	Executable string // the running graphvein
	Getenv     func(string) string
	ReadFile   func(string) ([]byte, error)
	Exists     func(string) bool
	// Abs makes a relative path of the environment a full one.
	Abs func(string) string
	// SameFile reports whether two paths name one file or folder that exists.
	SameFile func(a, b string) bool
	// Locked says why a settings file must not be written by this user, ""
	// when it may be.
	Locked func(file string) string
	// IndexVariables names the environment variables without which graphvein
	// mcp would not find the index of a folder.
	IndexVariables func(folder string) []string
	Resolve        func(string) string                  // a path without symbolic links
	LookPath       func(string) (string, error)         // finds a program
	Version        func(program string) (string, error) // what "program --version" prints
}

// Target is the index an agent is connected to.
type Target struct {
	Path    string // absolute folder of the repository or of the project manifest
	Project bool
	Members []string // the folders of a project's repositories
}

// State says what a plan would do.
type State int

const (
	Add       State = iota // the entry is new
	Change                 // the entry starts a graphvein that is gone, or one through npx
	Remove                 // the entry is taken out
	Connected              // nothing to do: it is there
	Absent                 // nothing to remove
)

// Plan is one change for one agent: After replaces Before in File, or, when
// Commands is set, the agent's own program changes File. Manual says why
// Graphvein does not make the change itself.
type Plan struct {
	Agent    Agent
	Target   Target
	State    State
	Name     string   // the server's name in the agent's settings
	Names    []string // with Remove: every entry that is taken out
	Off      bool     // the entry is there but switched off
	Pending  bool     // Claude Code waits for the user to approve it
	Files    []string // the files that were read
	Unread   []string // files of the repository that could not be read
	File     string
	New      bool // the file does not exist yet
	Before   []byte
	After    []byte
	Snippet  string     // what the user would write by hand
	Commands [][]string // run in Target.Path
	Manual   string
	Notes    []string
	Unclear  []fileEntry // entries that may be Graphvein's for this target
	Stays    []string    // with Remove: what else still starts Graphvein
	os       string      // System.OS, for the paths the user reads
	Install  bool        // Graphvein must be installed before the agent can start it
	again    string      // the command that adds a removed entry again
	missing  string      // that the agent was not found
	maybe    bool        // Manual is that an unclear entry may be the one
	everyDir bool
}

// shown writes a path of the plan the way its system shows it.
func (p Plan) shown(file string) string { return nativePath(p.os, file) }

// fileEntry names an entry and the file it stands in.
type fileEntry struct {
	Name, File string
	holds      bool // its text holds the target's path
}

// settingsVariable names the variable that moves an agent's settings.
var settingsVariable = map[string]string{"claude-code": "CLAUDE_CONFIG_DIR", "codex": "CODEX_HOME", "opencode": "XDG_CONFIG_HOME", "t3-code": "T3CODE_HOME"}

// slash writes a Windows path with forward slashes, which every Windows
// program and shell takes and which JSON, TOML and Git Bash do not escape.
func (s System) slash(p string) string {
	if s.OS == "windows" {
		return strings.ReplaceAll(p, `\`, "/")
	}
	return p
}

// clean is path.Clean for full paths, which on Windows start with a drive or
// with the two slashes of a network folder.
func (s System) clean(p string) string {
	p = s.slash(p)
	c := path.Clean(p)
	switch {
	case s.OS != "windows":
	case strings.HasPrefix(p, "//") && len(c) > 1:
		return "/" + c
	case len(c) == 2 && c[1] == ':':
		return c + "/" // "C:" alone means the current folder of that drive
	}
	return c
}

// parent is the folder above dir, and dir itself at the top.
// path.Dir would go on to "." there, which names the current folder.
func (s System) parent(dir string) string {
	dir = s.clean(dir)
	if s.OS == "windows" && (strings.HasSuffix(dir, ":/") || strings.LastIndex(dir, "/") == 1) {
		return dir // a drive, or the computer of a network folder
	}
	return s.clean(dir[:max(strings.LastIndex(dir, "/"), 1)])
}

// native writes a path the way this system shows it. Paths are compared and
// written to settings with forward slashes (slash); what the user reads never
// has them on Windows, so one folder looks the same in every line.
func (s System) native(p string) string { return nativePath(s.OS, p) }

func nativePath(goos, p string) string {
	if goos == "windows" {
		return strings.ReplaceAll(p, "/", `\`)
	}
	return p
}

// typed is a path in a command for the user's terminal: as this system shows
// it, but with forward slashes where a shell would change the backslashes: at
// the start of a network path and at the end of a drive (D:/).
func (s System) typed(p string) string {
	n := s.native(p)
	if s.OS == "windows" && (strings.HasPrefix(n, `\\`) || strings.HasSuffix(n, `\`)) {
		return s.slash(p)
	}
	return n
}

// Launch is the command that starts this graphvein again: its own path, or
// the package runner when it runs from a runner's cache, which is emptied.
func (s System) Launch() []string {
	exe := s.slash(s.Executable)
	packaged := strings.Contains(exe, "/node_modules/@graphvein/")
	switch {
	case packaged && strings.Contains(exe, "/_npx/"):
		return []string{"npx", "-y", "graphvein"}
	case packaged && strings.Contains(exe, "/bunx-"):
		return []string{"bunx", "graphvein"}
	case packaged && (strings.Contains(exe, "/dlx/") || strings.Contains(exe, "/dlx-")):
		return []string{"pnpm", "dlx", "graphvein"}
	case strings.Contains(exe, "/.pnpm/") || strings.Contains(exe, "/pnpm/") && strings.Contains(exe, "/node_modules/"):
		// pnpm keeps each version in a folder of its own.
		if _, err := s.LookPath("graphvein"); err == nil {
			return []string{"graphvein"}
		}
	}
	return []string{exe}
}

func (s System) args(t Target) []string {
	if t.Project {
		return []string{"mcp", "--project", s.slash(t.Path)}
	}
	return []string{"mcp", s.slash(t.Path)}
}

// freeName is the name of a new entry: graphvein, or with the folder's name
// when that is taken.
func (s System) freeName(entries []entry, t Target) string {
	taken := func(name string) bool {
		return slices.ContainsFunc(entries, func(e entry) bool { return e.name == name })
	}
	if !taken("graphvein") {
		return "graphvein"
	}
	name := "graphvein-" + slug(path.Base(s.slash(t.Path)))
	for n := 2; taken(name); n++ {
		name = fmt.Sprintf("graphvein-%s-%d", slug(path.Base(s.slash(t.Path))), n)
	}
	return name
}

// slug keeps to the characters every agent takes in a server's name.
func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else if b.Len() > 0 && !strings.HasSuffix(b.String(), "-") {
			b.WriteByte('-')
		}
		if b.Len() >= 30 {
			break
		}
	}
	if out := strings.Trim(b.String(), "-"); out != "" {
		return out
	}
	return "2"
}

// Installed reports whether the agent was found: its command, or the folder
// it keeps its settings in.
func (s System) Installed(a Agent) bool {
	if a.Program != "" {
		if _, err := s.LookPath(a.Program); err == nil {
			return true
		}
	}
	if a.ID == "opencode" { // version 2 while it is a beta
		if _, err := s.LookPath("opencode2"); err == nil {
			return true
		}
	}
	for _, dir := range s.folders(a) {
		if s.Exists(dir) {
			return true
		}
	}
	return false
}

func (s System) env(name, otherwise string) string {
	if v := s.Getenv(name); v != "" {
		if !s.absolute(v) {
			v = s.Abs(v)
		}
		return strings.TrimSuffix(s.slash(v), "/")
	}
	return otherwise
}

func (s System) folders(a Agent) []string {
	home := s.slash(s.Home)
	switch a.ID {
	case "claude-code":
		return []string{s.env("CLAUDE_CONFIG_DIR", home+"/.claude")}
	case "codex":
		return []string{s.env("CODEX_HOME", home+"/.codex")}
	case "opencode":
		return []string{s.env("XDG_CONFIG_HOME", home+"/.config") + "/opencode"}
	case "t3-code":
		return []string{s.env("T3CODE_HOME", home+"/.t3") + "/userdata"}
	case "antigravity":
		// ~/.gemini alone may belong to Gemini CLI.
		return []string{home + "/.gemini/config", home + "/.gemini/antigravity", home + "/.gemini/antigravity-cli"}
	}
	return nil
}

// Make works out the change that connects a to t, or with remove the one
// that takes the connection out again. A settings file that cannot be read
// for certain gives a plan with Manual set, not an error.
func (s System) Make(a Agent, t Target, remove bool) (Plan, error) {
	p := Plan{Agent: a, Target: t, os: s.OS, everyDir: a.ID != "claude-code" || t.Project}
	if remove {
		p.State = Remove // also when the file then cannot be read
	}
	var err error
	switch a.ID {
	case "claude-code":
		err = s.claude(&p, remove)
	case "codex":
		err = s.codex(&p, remove)
	default:
		err = s.jsonFile(&p, remove)
	}
	if err != nil {
		return p, err
	}
	if p.State == Connected || p.State == Absent {
		return p, nil
	}
	if !remove {
		s.notes(&p)
		if launch := s.Launch(); s.OS == "windows" && len(launch) > 1 {
			p.Install, p.Manual, p.Commands, p.After = true, "", nil, nil
			return p, nil
		}
	}
	switch {
	case p.Manual != "":
	case s.inside(p.File, t) != "":
		p.Manual = s.inside(p.File, t)
	case s.Locked(p.File) != "":
		p.Manual = s.Locked(p.File)
	case p.State == Add && len(p.holding()) > 0:
		p.Manual = entriesText(p.holding()) + " may connect this index already"
		p.maybe = true
	}
	return p, nil
}

func (s System) notes(p *Plan) {
	if !s.Installed(p.Agent) {
		note := p.Agent.Name + " was not found on this computer."
		if name := settingsVariable[p.Agent.ID]; name != "" {
			note += fmt.Sprintf(" If it keeps its settings in another folder, set %s to that folder and run this command again.", name)
		}
		p.missing = note
	}
	if launch := s.Launch(); len(launch) > 1 {
		p.Notes = append(p.Notes, fmt.Sprintf("%s starts Graphvein through %s, which takes longer. For a faster start, run npm install -g graphvein and then graphvein connect %s.", p.Agent.Name, launch[0], p.Agent.ID))
	}
	names := s.IndexVariables(p.Target.Path)
	if len(names) > 0 {
		p.Notes = append(p.Notes, fmt.Sprintf("Graphvein finds this index through %s. Set it where %s starts too; its value is not written to the settings.", strings.Join(names, " and "), p.Agent.Name))
	}
	for _, name := range names {
		if name != "GRAPHVEIN_POSTGRES_URL" && !s.absolute(s.Getenv(name)) {
			p.Notes = append(p.Notes, fmt.Sprintf("%s holds a relative path. %s starts Graphvein in another folder, so give the full path there.", name, p.Agent.Name))
		}
	}
}

// inside says that file stands in the target's repository, or in one of the
// project's, "" when it does not.
func (s System) inside(file string, t Target) string {
	in := func(file, top string) bool {
		for dir := s.parent(file); ; dir = s.parent(dir) {
			if s.samePath(dir, top) {
				return true
			}
			if dir == s.parent(dir) {
				return false
			}
		}
	}
	for _, dir := range append([]string{t.Path}, t.Members...) {
		if top := s.top(dir); in(file, top) || in(s.Resolve(file), top) {
			what := s.native(top)
			if s.Exists(top + "/.git") {
				what = "the Git repository " + what
			}
			return fmt.Sprintf("%s is inside %s, where Graphvein writes nothing", s.native(file), what)
		}
	}
	return ""
}

// upwards are the folders from the target up to the top of its repository.
func (s System) upwards(t Target) []string {
	top := s.top(t.Path)
	var out []string
	for dir := s.clean(t.Path); ; dir = s.parent(dir) {
		out = append(out, dir)
		if dir == top || dir == s.parent(dir) {
			return out
		}
	}
}

// projectFile reads a settings file of the repository; nil when there is none.
// The user's own file can stand there too and is not one of them.
func (s System) projectFile(p *Plan, file string, own []string) []byte {
	if slices.ContainsFunc(own, func(f string) bool { return s.samePath(f, file) }) {
		return nil
	}
	text, err := s.ReadFile(file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		p.Unread = append(p.Unread, file)
		return nil
	}
	p.Files = append(p.Files, file)
	return text
}

func (p *Plan) unread(file string) {
	p.Unread = append(p.Unread, file)
	p.Files = slices.DeleteFunc(p.Files, func(f string) bool { return f == file })
}

// leaveProject takes the entries in files of the repository out of a removal
// and names them. With no other entry left, the plan is to show them only.
func (s System) leaveProject(p *Plan, found []entry) []entry {
	var own, shared []entry
	for _, e := range found {
		if e.scope == "project" {
			shared = append(shared, e)
		} else {
			own = append(own, e)
		}
	}
	if len(own) == 0 {
		first := shared[0]
		p.Name, p.Names, p.File, p.Manual, shared = first.name, []string{first.name}, first.file, s.inside(first.file, p.Target), shared[1:]
	} else {
		p.Name = own[0].name
	}
	for _, e := range shared {
		p.Stays = append(p.Stays, fmt.Sprintf("The entry %q in %s is for this index too. The file belongs to the repository, so Graphvein does not change it.", e.name, s.native(e.file)))
	}
	return own
}

// top is the nearest folder from dir upwards that holds .git, else dir.
func (s System) top(dir string) string {
	dir = s.clean(dir)
	for at := dir; ; at = s.parent(at) {
		if s.Exists(at + "/.git") {
			return at
		}
		if at == s.parent(at) {
			return dir
		}
	}
}

// mainCheckout is the main checkout of the Git worktree top is, or the bare
// repository it belongs to, else top. Claude Code files its servers there.
func (s System) mainCheckout(top string) string {
	link, err := s.ReadFile(top + "/.git") // a file in a linked worktree
	folder, ok := strings.CutPrefix(strings.TrimSpace(string(link)), "gitdir:")
	if err != nil || !ok {
		return top
	}
	full := func(p, from string) string {
		if p = s.slash(strings.TrimSpace(p)); !s.absolute(p) {
			p = path.Join(from, p)
		}
		return path.Clean(p)
	}
	folder = full(folder, top)
	common, err := s.ReadFile(folder + "/commondir")
	if err != nil {
		return top
	}
	git := full(string(common), folder)
	switch {
	case CheckPath(git, s.OS) != nil:
		return top
	case path.Base(git) == ".git":
		return path.Dir(git)
	}
	return git // a bare repository has no main checkout
}

// read returns a settings file; a missing one is an empty new file.
func (s System) read(p *Plan, file string) error {
	p.File, p.Before, p.New = file, nil, false
	data, err := s.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		p.New = true
		return nil
	}
	p.Files = append(p.Files, file)
	if err != nil {
		return fmt.Errorf("reading %s: %w", s.native(file), err)
	}
	p.Before = data
	return nil
}

// manual records that the file could not be read for certain; any other
// error is returned.
func (p *Plan) manual(err error) error {
	if !errors.Is(err, errNotReadable) {
		return err
	}
	p.Manual = fmt.Sprintf("Graphvein could not read %s (%s)", p.shown(p.File), strings.TrimSuffix(err.Error(), ": "+errNotReadable.Error()))
	return nil
}

// claude uses Claude Code's own command: it keeps servers in ~/.claude.json,
// which a running Claude Code writes to all the time.
func (s System) claude(p *Plan, remove bool) error {
	state := s.env("CLAUDE_CONFIG_DIR", s.slash(s.Home)) + "/.claude.json"
	scope := "local"
	if p.Target.Project {
		scope = "user"
	}
	if err := s.read(p, state); err != nil {
		return err
	}
	add := func(name string, args []string) []string {
		return slices.Concat([]string{"claude", "mcp", "add", "--scope", scope, name, "--"}, s.Launch(), args)
	}
	entries, err := s.claudeEntries(p, state)
	if err != nil {
		if p.Name = "graphvein"; !remove {
			p.Commands = [][]string{add(p.Name, s.args(p.Target))}
		}
		return p.manual(err)
	}
	found := s.settle(p, entries, remove)
	switch p.State {
	case Add:
		p.Commands = [][]string{add(p.Name, s.args(p.Target))}
		if main := s.mainCheckout(s.top(p.Target.Path)); !p.everyDir && main != s.top(p.Target.Path) {
			p.Notes = append(p.Notes, fmt.Sprintf("Claude Code keeps one list of servers for %s and its Git worktrees, so it offers this index in all of them.", s.native(main)))
		}
	case Change:
		e := found[0]
		scope, p.everyDir = e.scope, e.scope == "user"
		_, args := s.launchOf(e.command)
		if len(e.more) > 0 {
			// claude mcp add would write an entry without them.
			p.Manual = fmt.Sprintf("the command claude mcp add would drop other settings of this entry (%s)", strings.Join(e.more, ", "))
			launch := s.Launch()
			p.Snippet = fmt.Sprintf("%q: %s\n", p.Name, renderJSON([]field{{"command", launch[0]}, {"args", append(slices.Clone(launch[1:]), args...)}}, "", "  ", "\n"))
			return nil
		}
		p.Commands = [][]string{{"claude", "mcp", "remove", "--scope", scope, p.Name}, add(p.Name, args)}
		p.again = s.shell(p.Commands[1])
	case Remove:
		if found = s.leaveProject(p, found); len(found) == 0 {
			return nil
		}
		for _, e := range found {
			p.Names = append(p.Names, e.name)
			p.Commands = append(p.Commands, []string{"claude", "mcp", "remove", "--scope", e.scope, e.name})
		}
	default:
		return nil
	}
	program, err := s.LookPath("claude")
	switch lower := strings.ToLower(program); {
	case err != nil:
		p.Manual = "the command claude was not found on the PATH"
	case strings.HasSuffix(lower, ".cmd") || strings.HasSuffix(lower, ".bat"):
		// A batch file reads these characters itself.
		if strings.ContainsAny(strings.Join(slices.Concat(p.Commands...), " "), "&|<>^%\"!") {
			p.Manual = "the path has a character that claude.cmd would change"
		}
	}
	return nil
}

// claudeEntries are the servers Claude Code reads for the target's folder:
// its local scope, which it files under the top folder of the Git repository
// (see mainCheckout), the .mcp.json files of the repository, and the user
// scope. Of two with one name it uses the first in this order; one of
// .mcp.json only when the user has approved it.
func (s System) claudeEntries(p *Plan, state string) ([]entry, error) {
	root := &jsonValue{}
	if len(strings.TrimSpace(string(p.Before))) > 0 {
		var err error
		if root, err = parseJSON(p.Before, false); err != nil {
			return nil, err
		}
	}
	top := s.top(p.Target.Path)
	main := s.mainCheckout(top)
	record := &jsonValue{}
	if projects := root.member("projects"); projects != nil {
		for _, m := range projects.value.members {
			if s.samePath(m.key, main) {
				record = m.value
			}
		}
	}
	// The user's answers to .mcp.json stand in the project's record or in
	// their settings; what the repository itself allows does not count.
	settings := []*jsonValue{record}
	for _, file := range []string{s.folders(p.Agent)[0] + "/settings.json", main + "/.claude/settings.local.json", top + "/.claude/settings.local.json"} {
		if text, err := s.ReadFile(file); err == nil {
			if v, err := parseJSON(text, false); err == nil {
				settings = append(settings, v)
			}
		}
	}
	listed := func(key, name string) bool {
		return slices.ContainsFunc(settings, func(v *jsonValue) bool {
			m := v.member(key)
			if m == nil {
				return false
			}
			list, _ := stringsOf(m.value.decoded)
			return m.value.decoded == true || slices.Contains(list, name)
		})
	}
	var out []entry
	add := func(more []entry, scope, file string) {
		for _, e := range more {
			e.scope, e.file = scope, file
			e.hidden = slices.ContainsFunc(out, func(x entry) bool {
				return x.name == e.name && (x.scope != "project" || !x.pending && !x.off)
			})
			if scope == "project" {
				e.off = listed("disabledMcpjsonServers", e.name)
				e.pending = !e.off && !listed("enabledMcpjsonServers", e.name) && !listed("enableAllProjectMcpServers", e.name)
				// Graphvein cannot update this file; an entry that does
				// not start is no connection.
				e.hidden = e.hidden || s.whose(e, p.Target) == ours && !s.starts(e)
			}
			out = append(out, e)
		}
	}
	add(jsonEntries(record.at([]string{"mcpServers"})), "local", state)
	for _, dir := range s.upwards(p.Target) {
		file := dir + "/.mcp.json"
		text := s.projectFile(p, file, nil)
		if text == nil {
			continue
		}
		shared, err := parseJSON(text, false)
		if err != nil {
			p.unread(file)
			continue
		}
		add(jsonEntries(shared.at([]string{"mcpServers"})), "project", file)
	}
	add(jsonEntries(root.at([]string{"mcpServers"})), "user", state)
	if m := record.member("disabledMcpServers"); m != nil {
		names, _ := stringsOf(m.value.decoded)
		for i := range out {
			out[i].off = out[i].off || slices.Contains(names, out[i].name)
		}
	}
	return out, nil
}

// jsonEntries lists the servers of one object.
func jsonEntries(servers *jsonValue) []entry {
	var out []entry
	for _, m := range servers.members {
		e := entry{name: m.key}
		if fields, ok := m.value.decoded.(map[string]any); ok {
			e.text = fmt.Sprint(fields)
			command, args := fields["command"], fields["args"]
			program, one := command.(string)
			if command != nil {
				e.has = append(e.has, "command")
			}
			if one && args != nil || !one && command != nil {
				e.has = append(e.has, "args")
			}
			if !one {
				args = command
			}
			var read bool
			if e.args, read = stringsOf(args); !read {
				e.raw = fmt.Sprint(command, " ", fields["args"])
			}
			switch {
			case one:
				e.program = program
			case len(e.args) > 0:
				e.program, e.args = e.args[0], e.args[1:]
			}
			if e.join(); e.program == "" {
				e.command = nil
			}
			if on, ok := fields["enabled"].(bool); ok {
				e.off, e.has = !on, append(e.has, "enabled")
			} else if fields["disabled"] == true {
				e.off, e.has = true, append(e.has, "enabled")
			}
			for _, f := range m.value.members {
				env, _ := f.value.decoded.(map[string]any)
				switch {
				case f.key == "command", f.key == "args", f.key == "type" && f.value.decoded == "stdio", f.key == "env" && f.value.object && len(env) == 0:
				default:
					e.more = append(e.more, f.key)
				}
			}
		}
		out = append(out, e)
	}
	return out
}

// stringsOf is a list of strings; false when something else stands in it.
func stringsOf(v any) ([]string, bool) {
	list, ok := v.([]any)
	var out []string
	for _, item := range list {
		s, isString := item.(string)
		if !isString {
			return nil, false
		}
		out = append(out, s)
	}
	return out, ok || v == nil
}

func (s System) codex(p *Plan, remove bool) error {
	const servers = "mcp_servers"
	file := s.folders(p.Agent)[0] + "/config.toml"
	if err := s.read(p, file); err != nil {
		return err
	}
	launch := s.Launch()
	fields := func(args []string) []field {
		return []field{{"command", launch[0]}, {"args", append(slices.Clone(launch[1:]), args...)}}
	}
	// Codex passes on only the variables a server names.
	variables := s.IndexVariables(p.Target.Path)
	added := fields(s.args(p.Target))
	if len(variables) > 0 {
		added = append(added, field{"env_vars", variables})
	}
	p.Name, p.Snippet = "graphvein", renderTOML([]string{servers, "graphvein"}, added, "\n")
	sections, err := tomlEntries(p.Before, servers)
	if err != nil {
		return p.manual(err)
	}
	entries := s.codexProject(p, file)
	for i := range sections {
		entries = append(entries, codexEntry(&sections[i], file))
	}
	if !remove {
		entries = s.merge(entries)
	}
	found := s.settle(p, entries, remove)
	table := []string{servers, p.Name}
	switch p.State {
	case Add:
		p.Snippet = renderTOML(table, added, "\n")
		p.After = addTOML(p.Before, table, added)
	case Change:
		section := &sections[slices.IndexFunc(sections, func(e tomlEntry) bool { return e.name == p.Name })]
		_, args := s.launchOf(found[0].command)
		changed := fields(args)
		var named []string
		if has := section.get("env_vars"); has != nil {
			var ok bool
			if named, ok = tomlStrings(has.value); !ok && len(variables) > 0 {
				p.Snippet = renderTOML(table, changed, "\n")
				p.Manual = fmt.Sprintf("env_vars of this entry is not a plain list of names, and it must also name %s", strings.Join(variables, " and "))
				return nil
			}
		}
		if missing := slices.DeleteFunc(slices.Clone(variables), func(v string) bool { return slices.Contains(named, v) }); len(missing) > 0 {
			changed = append(changed, field{"env_vars", append(named, missing...)})
		}
		p.Snippet = renderTOML(table, changed, "\n")
		p.After = setTOML(p.Before, section, changed)
	case Remove:
		if found = s.leaveProject(p, found); len(found) == 0 {
			return nil
		}
		p.After = p.Before
		for i, e := range found {
			p.Names = append(p.Names, e.name)
			left, err := tomlEntries(p.After, servers)
			if err != nil {
				return p.manualIf(err)
			}
			at := slices.IndexFunc(left, func(x tomlEntry) bool { return x.name == e.name })
			if p.After, err = removeTOML(p.After, &left[at]); err == nil {
				err = checkTOML(p.After, servers, e.name, false, len(sections)-i)
			}
			if err != nil {
				return p.manualIf(err)
			}
		}
		return nil
	default:
		return nil
	}
	return p.manualIf(checkTOML(p.After, servers, p.Name, true, len(sections)))
}

// codexProject are the entries in the .codex/config.toml files of the
// repository, the nearest first. Codex reads them only in a folder the user
// trusts; the entries of others are hidden.
func (s System) codexProject(p *Plan, own string) []entry {
	const servers = "mcp_servers"
	levels := map[string]string{}
	if statements, err := parseTOML(p.Before); err == nil {
		for _, st := range statements {
			if name := append(slices.Clone(st.table), st.key...); len(name) == 3 && name[0] == "projects" && name[2] == "trust_level" {
				levels[name[1]], _ = tomlString(st.value)
			}
		}
	}
	trusted := func(dir string) bool {
		top := s.top(dir)
		for _, at := range []string{dir, top, s.mainCheckout(top)} {
			for folder, level := range levels {
				if s.samePath(folder, at) {
					return level == "trusted"
				}
			}
		}
		return false
	}
	var out []entry
	for _, dir := range s.upwards(p.Target) {
		file := dir + "/.codex/config.toml"
		text := s.projectFile(p, file, []string{own})
		if text == nil {
			continue
		}
		sections, err := tomlEntries(text, servers)
		if err != nil {
			p.unread(file)
			continue
		}
		for i := range sections {
			e := codexEntry(&sections[i], file)
			e.scope, e.hidden = "project", !trusted(dir)
			out = append(out, e)
		}
	}
	return out
}

func codexEntry(section *tomlEntry, file string) entry {
	e := entry{name: section.name, file: file}
	for _, key := range []string{"command", "args", "cwd", "enabled"} {
		st := section.get(key)
		if st == nil {
			continue
		}
		e.has = append(e.has, key)
		ok := true
		switch key {
		case "command":
			e.program, ok = tomlString(st.value)
		case "args":
			e.args, ok = tomlStrings(st.value)
		case "cwd":
			e.cwd, _ = tomlString(st.value)
		case "enabled":
			e.off = st.value == "false"
		}
		if !ok {
			e.raw = " "
		}
	}
	if e.raw != "" {
		for _, key := range e.has {
			e.raw += section.get(key).value + " "
		}
	}
	e.join()
	e.text = strings.Join(append(e.command, e.cwd, e.raw), " ")
	return e
}

func (p *Plan) manualIf(err error) error {
	if err == nil {
		return nil
	}
	p.After = nil
	return p.manual(err)
}

// checkTOML reads the changed file again: the entry is there (or gone) and no
// other entry came or went.
func checkTOML(after []byte, parent, name string, want bool, before int) error {
	sections, err := tomlEntries(after, parent)
	if err != nil {
		return err
	}
	has := slices.ContainsFunc(sections, func(e tomlEntry) bool { return e.name == name })
	if has != want || len(sections) > before+1 || len(sections) < before-1 {
		return fmt.Errorf("the change could not be checked: %w", errNotReadable)
	}
	return nil
}

// settingsFile is one JSON file of an agent.
type settingsFile struct {
	path    string
	text    []byte
	missing bool
}

// jsonFile plans the agents that keep servers in a JSON file.
func (s System) jsonFile(p *Plan, remove bool) error {
	dir := s.folders(p.Agent)[0]
	parent, places, lenient := []string{"mcpServers"}, [][]string{{"mcpServers"}}, false
	launch := s.Launch()
	fields := func(args []string) []field {
		return []field{{"command", launch[0]}, {"args", append(slices.Clone(launch[1:]), args...)}}
	}
	files := []string{dir + "/settings.json"}
	old, unknown := false, false
	switch p.Agent.ID {
	case "antigravity":
		files = []string{dir + "/mcp_config.json"}
	case "opencode":
		// OpenCode joins these files; the .jsonc file wins over the others.
		files, lenient = []string{dir + "/opencode.json", dir + "/config.json"}, true
		if s.Exists(dir + "/opencode.jsonc") {
			files = slices.Insert(files, 0, dir+"/opencode.jsonc")
		}
		// "servers" is OpenCode 2's place, which 1.19.6 reads too. Older ones
		// know only the place above it. An entry may stand in either.
		places = [][]string{{"mcp", "servers"}, {"mcp"}}
		parent = places[0]
		if !remove {
			var known bool
			old, known = s.oldOpenCode()
			if unknown = !known; old {
				parent = places[1]
			}
		}
		fields = func(args []string) []field {
			return []field{{"type", "local"}, {"command", append(slices.Clone(launch), args...)}}
		}
	}
	var read []settingsFile
	for i, file := range files {
		if err := s.read(p, file); err != nil {
			return err
		}
		if i == 0 || !p.New {
			read = append(read, settingsFile{file, p.Before, p.New})
		}
	}
	use := func(f settingsFile) { p.File, p.Before, p.New = f.path, f.text, f.missing }
	use(read[0])
	snippet := func(name string, args []string) string {
		value := any([]field{{name, fields(args)}})
		for i := len(parent) - 1; i >= 0; i-- {
			value = []field{{parent[i], value}}
		}
		lines := strings.Split(renderJSON(value, "", "  ", "\n"), "\n")
		for i := range lines {
			lines[i] = strings.TrimPrefix(lines[i], "  ")
		}
		return strings.Join(lines[1:len(lines)-1], "\n") + "\n"
	}
	p.Name, p.Snippet = "graphvein", snippet("graphvein", s.args(p.Target))
	entriesOf := func(root *jsonValue, file, scope string) (out []entry) {
		// Of two places in a file, OpenCode 1.19.6 uses the upper one.
		for _, place := range slices.Backward(places) {
			for _, e := range jsonEntries(root.at(place)) {
				if len(place) == 1 && place[0] == "mcp" && e.name == "servers" {
					continue // the other place, not a server
				}
				e.file, e.parent, e.scope = file, place, scope
				e.hidden = old && len(place) == 2 // not read before 1.19.6
				out = append(out, e)
			}
		}
		return out
	}
	var entries []entry
	if p.Agent.ID == "opencode" {
		entries = s.openCodeProject(p, files, entriesOf)
	}
	for _, f := range read {
		if len(strings.TrimSpace(string(f.text))) == 0 {
			continue
		}
		root, err := parseJSON(f.text, lenient)
		if err != nil {
			use(f)
			return p.manual(err)
		}
		entries = append(entries, entriesOf(root, f.path, "")...)
	}
	if !remove {
		// The upper place wins, in whichever file it stands.
		slices.SortStableFunc(entries, func(a, b entry) int { return len(a.parent) - len(b.parent) })
		entries = s.merge(entries)
	}
	found := s.settle(p, entries, remove)
	if p.State == Remove {
		if found = s.leaveProject(p, found); len(found) == 0 {
			return nil
		}
	}
	if len(found) > 0 && found[0].scope != "project" {
		parent = found[0].parent
		use(read[slices.IndexFunc(read, func(f settingsFile) bool { return f.path == found[0].file })])
	}
	at := append(slices.Clone(parent), p.Name)
	var err error
	switch p.State {
	case Add:
		if unknown {
			p.Manual = "Graphvein could not find out which version of OpenCode is installed"
			p.Notes = append(p.Notes, `This form needs OpenCode 1.19.6 or newer. In an older one, the entry stands directly under "mcp", without "servers".`)
		}
		p.Snippet = snippet(p.Name, s.args(p.Target))
		p.After, err = setJSON(p.Before, lenient, at, fields(s.args(p.Target)))
	case Change:
		_, args := s.launchOf(found[0].command)
		p.Snippet, p.After = snippet(p.Name, args), p.Before
		for _, f := range fields(args) {
			if err == nil {
				p.After, err = setJSON(p.After, lenient, append(slices.Clone(at), f.key), f.value)
			}
		}
	case Remove:
		p.After = p.Before
		for _, e := range found {
			if e.file != p.File {
				p.Stays = append(p.Stays, fmt.Sprintf("The entry %q in %s is for this index too. Run this command again to remove it.", e.name, s.native(e.file)))
				continue
			}
			p.Names = append(p.Names, e.name)
			before, at := p.After, append(slices.Clone(e.parent), e.name)
			if p.After, _, err = removeJSON(before, lenient, at); err == nil {
				err = checkJSON(before, p.After, lenient, at, false)
			}
			if err != nil {
				break
			}
		}
		return p.manualIf(err)
	default:
		return nil
	}
	if err == nil {
		err = checkJSON(p.Before, p.After, lenient, at, true)
	}
	return p.manualIf(err)
}

// openCodeProject are the entries in the OpenCode files of the repository, the
// strongest first: the .opencode folders from the top down, then opencode.json
// and opencode.jsonc from the target up, the .jsonc file first.
func (s System) openCodeProject(p *Plan, own []string, entriesOf func(*jsonValue, string, string) []entry) []entry {
	var files []string
	dirs := s.upwards(p.Target)
	for _, dir := range slices.Backward(dirs) {
		files = append(files, dir+"/.opencode/opencode.jsonc", dir+"/.opencode/opencode.json")
	}
	for _, dir := range dirs {
		files = append(files, dir+"/opencode.jsonc", dir+"/opencode.json")
	}
	var out []entry
	for _, file := range files {
		text := s.projectFile(p, file, own)
		if len(strings.TrimSpace(string(text))) == 0 {
			continue
		}
		root, err := parseJSON(text, true)
		if err != nil {
			p.unread(file)
			continue
		}
		out = append(out, entriesOf(root, file, "project")...)
	}
	return out
}

// checkJSON reads the changed file again: apart from the entry at path, both
// texts must say the same.
func checkJSON(before, after []byte, lenient bool, at []string, want bool) error {
	value := map[string]any{}
	if len(strings.TrimSpace(string(before))) > 0 {
		root, err := parseJSON(before, lenient)
		if err != nil {
			return err
		}
		value = root.decoded.(map[string]any)
	}
	root, err := parseJSON(after, lenient)
	if err != nil {
		return err
	}
	changed := root.decoded.(map[string]any)
	// cut takes the entry out, and with it the objects that are empty then.
	cut := func(root map[string]any) (has bool) {
		chain := []map[string]any{root}
		for _, key := range at[:len(at)-1] {
			next, ok := chain[len(chain)-1][key].(map[string]any)
			if !ok {
				break
			}
			chain = append(chain, next)
		}
		if len(chain) == len(at) {
			_, has = chain[len(chain)-1][at[len(at)-1]]
			delete(chain[len(chain)-1], at[len(at)-1])
		}
		for i := len(chain) - 1; i > 0 && len(chain[i]) == 0; i-- {
			delete(chain[i-1], at[i-1])
		}
		return has
	}
	cut(value)
	if cut(changed) != want || !reflect.DeepEqual(value, changed) {
		return fmt.Errorf("the change could not be checked: %w", errNotReadable)
	}
	return nil
}

// oldOpenCode reports whether the installed OpenCode is older than 1.19.6;
// known is false when its version cannot be read. OpenCode 2 is the program
// opencode2, with a version 0.0.0, while it is a beta.
func (s System) oldOpenCode() (old, known bool) {
	if _, err := s.LookPath("opencode"); err != nil {
		_, err := s.LookPath("opencode2")
		return false, err == nil
	}
	text, err := s.Version("opencode")
	if err != nil {
		return false, false
	}
	for _, word := range strings.Fields(text) {
		var v [3]int
		if n, _ := fmt.Sscanf(strings.TrimPrefix(word, "v"), "%d.%d.%d", &v[0], &v[1], &v[2]); n == 3 {
			return v[0] > 0 && slices.Compare(v[:], []int{1, 19, 6}) < 0, true
		}
	}
	return false, false
}
