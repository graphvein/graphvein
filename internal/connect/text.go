package connect

import (
	"fmt"
	"io"
	"strings"
)

// Write prints the plan: what changes where, how to check it and how to undo
// it.
func (p Plan) Write(w io.Writer, s System) {
	what := s.native(p.Target.Path)
	if p.Target.Project {
		what = "the project " + what
	}
	name := p.Agent.Name
	switch p.State {
	case Connected:
		switch {
		case p.Open != "":
			fmt.Fprintf(w, "%s has %s as %q, but it is not certain that %s uses it: %s. %s\n", name, what, p.Name, name, p.Open, p.advice)
		case p.offFile != "":
			fmt.Fprintf(w, "%s has %s as %q, but it is switched off in %s.\n", name, what, p.Name, p.shown(p.offFile))
		case p.Off:
			fmt.Fprintf(w, "%s has %s as %q, but it is switched off there.\n", name, what, p.Name)
		case p.Pending:
			fmt.Fprintf(w, "%s has %s as %q and waits for your approval: run claude in that folder and approve it when asked.\n", name, what, p.Name)
		default:
			fmt.Fprintf(w, "%s is connected to %s as %q.\n", name, what, p.Name)
		}
		for _, n := range p.about {
			fmt.Fprintln(w, n)
		}
		p.writeUnread(w)
		fmt.Fprintf(w, "Check:  %s%s\nUndo:   %s\n", p.Agent.Check, p.Agent.then, s.again(p, true))
		return
	case Absent:
		files, has, certainly := p.shown(p.File), "has", ""
		if len(p.Files) > 0 {
			files = p.shown(list(p.Files))
		}
		if len(p.Files) > 1 {
			has = "have"
		}
		if len(p.Unclear) > 0 {
			certainly = "certainly "
		}
		fmt.Fprintf(w, "%s %s no entry that %sstarts %s.\n", files, has, certainly, s.server(p.Target))
		for _, n := range p.Stays {
			fmt.Fprintln(w, n)
		}
		p.WriteUnclear(w)
		return
	}
	verb := map[State]string{Add: "Connect %s to %s.", Change: "Update the connection of %s to %s.", Remove: "Disconnect %s from %s."}[p.State]
	fmt.Fprintf(w, verb+"\n", name, what)
	if p.State == Remove && p.Manual != "" && len(p.Commands) == 0 {
		return // ByHand says the rest
	}
	fmt.Fprintln(w)
	switch {
	case p.Refused != "":
		fmt.Fprintln(w, p.Refused)
		return
	case p.Install:
		launch, first := s.Launch(), ""
		if len(launch) == 1 {
			launch, first = []string{"pnpm"}, "  pnpm remove -g graphvein\n"
		}
		c := []string{"graphvein", "connect", p.Agent.ID}
		if p.Target.Project {
			c = append(c, "--project")
		}
		fmt.Fprintf(w, "Install Graphvein first:\n\n%s  npm install -g graphvein\n  %s\n\n", first, s.shell(append(c, s.typed(p.Target.Path))))
		fmt.Fprintf(w, "On Windows, not every agent can start Graphvein through %s.\n", launch[0])
		return
	case len(p.Commands) > 0:
		fmt.Fprintf(w, "Run:\n\n  cd %s\n", s.quote(s.typed(p.Target.Path)))
		for _, c := range p.Commands {
			fmt.Fprintf(w, "  %s\n", s.shell(c))
		}
	case p.State == Remove:
		fmt.Fprintf(w, "Remove %s from %s.\n", entriesText(p.Names), p.shown(p.File))
	default:
		does := "Add to"
		if p.State == Change {
			does = "Change in"
		} else if p.New {
			does = "Create"
		}
		fmt.Fprintf(w, "%s %s:\n\n", does, p.shown(p.File))
		snippet := p.Snippet
		if p.New && p.After != nil {
			snippet = string(p.After)
		}
		for _, line := range strings.Split(strings.TrimSuffix(snippet, "\n"), "\n") {
			fmt.Fprintf(w, "  %s\n", line)
		}
	}
	if p.State != Remove || len(p.Notes)+len(p.Stays)+len(p.Unclear)+len(p.Unread) > 0 {
		fmt.Fprintln(w)
	}
	if p.missing != "" {
		fmt.Fprintln(w, p.missing)
	}
	if p.State != Remove {
		top := s.top(p.Target.Path)
		switch {
		case p.offFile != "":
			fmt.Fprintf(w, "The entry is switched off in %s, and this change leaves it switched off.\n", p.shown(p.offFile))
		case p.Off:
			fmt.Fprintf(w, "The entry is switched off there, and this change leaves it switched off.\n")
		case p.everyDir:
			fmt.Fprintf(w, "%s then offers this index in every folder you work in.\n", name)
		case !s.samePath(top, p.Target.Path):
			fmt.Fprintf(w, "%s then offers this index when you work in the Git repository %s. Its files are not changed.\n", name, s.native(top))
		default:
			fmt.Fprintf(w, "%s then offers this index when you work in this repository. Its files are not changed.\n", name)
		}
	}
	for _, n := range append(p.Notes, p.Stays...) {
		fmt.Fprintln(w, n)
	}
	p.WriteUnclear(w)
	if p.State != Remove {
		fmt.Fprintf(w, "Check:  %s, after %s%s\nUndo:   %s\n", p.Agent.Check, p.Agent.reload(), p.Agent.then, s.again(p, true))
	}
}

// WriteUnclear names the entries Graphvein is not certain about, and files of
// the repository it could not read. The commands of the entries can hold
// secrets and are not shown.
func (p Plan) WriteUnclear(w io.Writer) {
	for _, e := range p.Unclear {
		fmt.Fprintf(w, "The entry %q in %s may also start Graphvein for this index. Graphvein cannot tell for certain from its command, so it does not change it.\n", e.Name, p.shown(e.File))
	}
	p.writeUnread(w)
}

func (p Plan) writeUnread(w io.Writer) {
	for _, f := range p.Unread {
		fmt.Fprintf(w, "Graphvein could not read %s, which %s may read too.\n", p.shown(f), p.Agent.Name)
	}
}

// ByHand says what the user does when Graphvein does not make the change.
func (p Plan) ByHand(s System) string {
	switch {
	case p.State == Remove && len(p.Commands) == 0:
		what := "the entry that starts " + s.server(p.Target)
		if len(p.Names) > 0 {
			what = entriesText(p.Names)
		}
		return fmt.Sprintf("%s. To disconnect, delete %s yourself.", capital(p.Manual), what)
	}
	if p.advice != "" {
		return capital(p.Manual) + ". " + p.advice
	}
	if p.maybe {
		return fmt.Sprintf("Nothing was changed: %s. If it does not, please make this change yourself.", p.Manual)
	}
	return fmt.Sprintf("%s. Please make this change yourself.", capital(p.Manual))
}

// Done says what the change was, and nothing about files Graphvein did not
// read.
func (p Plan) Done() string {
	switch {
	case p.State != Remove && p.Off:
		in := p.File
		if p.offFile != "" {
			in = p.offFile
		}
		return fmt.Sprintf("Done. The entry %q is still switched off in %s; switch it on to use Graphvein.", p.Name, p.shown(in))
	case p.State != Remove:
		return fmt.Sprintf("Done. %s to use Graphvein.", p.Agent.now())
	case len(p.Stays)+len(p.Unclear) > 0:
		return fmt.Sprintf("Done. Removed %s from %s. The other entries named above are still there.", entriesText(p.Names), p.shown(p.File))
	}
	return fmt.Sprintf("Done. Removed %s from %s. %s to apply it.", entriesText(p.Names), p.shown(p.File), p.Agent.now())
}

// now is what the user does after a change.
func (a Agent) now() string {
	if a.restart != "" {
		return "Run " + a.restart
	}
	return "Restart " + a.Name
}

// holding are the unclear entries whose text holds the target's path: a new
// entry beside one of them would probably be a second for the same index.
func (p Plan) holding() []string {
	var out []string
	for _, e := range p.Unclear {
		if e.holds {
			out = append(out, e.Name)
		}
	}
	return out
}

// entriesText is: the entry "a", or: the entries "a" and "b".
func entriesText(names []string) string {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = fmt.Sprintf("%q", n)
	}
	if len(quoted) == 1 {
		return "the entry " + quoted[0]
	}
	return "the entries " + list(quoted)
}

// list is: a, b and c.
func list(items []string) string {
	last := len(items) - 1
	if last < 1 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:last], ", ") + " and " + items[last]
}

// server is the command an agent runs for this target.
func (s System) server(t Target) string {
	c := append([]string{"graphvein"}, s.args(t)...)
	c[len(c)-1] = s.typed(t.Path)
	return s.shell(c)
}

// Again is the graphvein connect command of this plan.
func (s System) again(p Plan, remove bool) string {
	c := append(s.shown(), "connect", p.Agent.ID)
	if p.Target.Project {
		c = append(c, "--project")
	}
	c = append(c, s.typed(p.Target.Path))
	if remove {
		c = append(c, "--remove")
	}
	return s.shell(c)
}

// Command is what the user types to connect a.
func (s System) Command(a Agent, t Target) string {
	return s.again(Plan{Agent: a, Target: t}, false)
}

// shown is how the user starts graphvein: through the same runner, or by
// name.
func (s System) shown() []string {
	if launch := s.Launch(); len(launch) > 1 {
		return launch
	}
	return []string{"graphvein"}
}

// Shell writes a command for the user's terminal.
func (s System) shell(command []string) string {
	quoted := make([]string, len(command))
	for i, c := range command {
		quoted[i] = s.quote(c)
	}
	return strings.Join(quoted, " ")
}

// In double quotes, Git Bash and PowerShell run what stands behind $ or a
// backtick, and PowerShell takes curly quotes for plain ones.
const (
	runInDouble = "$`!\u201c\u201d\u201e"
	endSingle   = "'\u2018\u2019\u201a\u201b"
)

// quote quotes an argument only when it needs it. On Windows it uses double
// quotes, which work in Git Bash, PowerShell and cmd alike, and single quotes
// for a text that Git Bash or PowerShell would run (CheckPath refuses a folder
// that needs both). PowerShell reads a comma as a list and @ as an operator.
func (s System) quote(arg string) string {
	plain := arg != "" && arg[0] != '@' && strings.IndexFunc(arg, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_-./:@+=", r))
	}) < 0
	switch {
	case plain:
		return arg
	case s.OS == "windows" && strings.ContainsAny(arg, runInDouble):
		return "'" + arg + "'"
	case s.OS != "windows" && strings.ContainsAny(arg, "$`\\\"!"):
		return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
	}
	return `"` + arg + `"`
}

// Quote writes a path for the user's terminal.
func (s System) Quote(arg string) string { return s.quote(s.typed(arg)) }

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
