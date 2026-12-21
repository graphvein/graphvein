// Package shellcmd reads committed shell text into simple commands, as
// row FS-4 of docs/extract/routes.md ("Command lines", T092 Revision 4)
// describes: quotes, comments and escapes as the shell reads them, the
// split at operators, command positions and a literal relative `cd`. The
// FastAPI command-line starts and the deploy reader's compose file names
// (T096, docs/extract/deploy.md) share it. It runs nothing.
package shellcmd

import (
	"path"
	"strings"
)

// Word is one shell word: its text after quote removal, and whether
// the shell would change it (an expansion, substitution or glob).
type Word struct {
	Text    string
	Expands bool
}

// Command is one simple command a command source holds.
type Command struct {
	File string
	// Bases are the candidate working directories (repository-relative)
	// before any `cd`; Cwd is the relative directory `cd` moved to, and
	// Lost reports a `cd` the reading cannot follow.
	Bases []string
	Cwd   string
	Lost  bool
	Words []Word
	// Position reports a command position: a command that runs whenever
	// its line does (see Commands).
	Position bool
	// Nested counts the `sh -c` levels read.
	Nested int
	// Line is the 1-based line of the text where the command's first word
	// starts (for a Makefile recipe, the line of the file).
	Line int
}

// MakefileCommands reads the recipes of a Makefile; a command inside a
// make conditional, or on a line holding a `$`, is in no command
// position. Without `.ONESHELL` each recipe line runs in its own shell,
// so a `cd` moves only the later commands of its line. With `.ONESHELL`
// (GNU make: anywhere in the makefile) the lines of one recipe run in one
// shell: the recipe is read as one shell text, so a `cd` moves the later
// lines of the recipe too. When it is not known which reading make uses
// (the makefile includes another, which may set `.ONESHELL`, or is a
// `.mk` file another includes; a conditional inside a one-shell recipe), the two readings are compared
// and every command they place differently is Lost.
func MakefileCommands(file string, bases []string, text string) []Command {
	mode := makefileMode(text)
	if mode == oneShellOff && strings.HasSuffix(file, ".mk") {
		// A `.mk` file is made to be included: the makefile that includes
		// it may set `.ONESHELL`.
		mode = oneShellUnknown
	}
	var out []Command
	for _, r := range makefileRecipes(text) {
		perLine := r.perLine(file, bases)
		if mode == oneShellOff {
			out = append(out, perLine...)
			continue
		}
		joined := r.oneShell(file, bases)
		if mode == oneShellOn && !r.conditional {
			out = append(out, joined...)
			continue
		}
		// Not known which lines share a shell (an include, a shell
		// setting, or a conditional inside a one-shell recipe): keep the
		// commands both readings place alike, Lost elsewhere; with a
		// conditional (lines make may leave out) any difference makes
		// the whole recipe Lost.
		differ := len(joined) != len(perLine)
		for i := range perLine {
			if !differ && (joined[i].Line != perLine[i].Line || joined[i].Cwd != perLine[i].Cwd || joined[i].Lost != perLine[i].Lost) {
				perLine[i].Lost = true
				differ = differ || r.conditional
			}
		}
		if differ {
			for i := range perLine {
				perLine[i].Lost = true
			}
		}
		out = append(out, perLine...)
	}
	return out
}

// Makefile shell modes.
const (
	oneShellOff = iota
	oneShellOn
	oneShellUnknown
)

// makefileMode reads whether the makefile's recipes run one shell per
// line (off), one shell per recipe (`.ONESHELL`), or either (an include:
// the included file may set `.ONESHELL`).
func makefileMode(text string) int {
	mode := oneShellOff
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "\t") {
			continue
		}
		t := strings.TrimSpace(line)
		fields := strings.Fields(t + " x")
		switch {
		case strings.HasPrefix(t, ".ONESHELL") && strings.HasPrefix(strings.TrimSpace(strings.TrimPrefix(t, ".ONESHELL")), ":"):
			return oneShellOn
		case fields[0] == "include" || fields[0] == "-include" || fields[0] == "sinclude":
			mode = oneShellUnknown
		}
	}
	return mode
}

// makeRecipe is one rule's recipe: its tab-indented lines with their
// line numbers in the file and whether each is inside a make conditional.
type makeRecipe struct {
	lines   []string
	at      []int
	guarded []bool
	// conditional reports a conditional line between the recipe's lines.
	conditional bool
}

// makefileRecipes splits a makefile into recipes: runs of tab-indented
// lines (continuations included) between other lines. Blank lines and
// comment lines do not end a recipe; a conditional line inside one marks
// it; any other line ends it (a continued line with its continuations).
func makefileRecipes(text string) []makeRecipe {
	lines := strings.Split(text, "\n")
	var out []makeRecipe
	var cur *makeRecipe
	depth := 0
	flush := func() {
		if cur != nil {
			out = append(out, *cur)
			cur = nil
		}
	}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if strings.HasPrefix(line, "\t") {
			if cur == nil {
				cur = &makeRecipe{}
			}
			for {
				cur.lines = append(cur.lines, lines[i])
				cur.at = append(cur.at, i+1)
				cur.guarded = append(cur.guarded, depth > 0)
				if !strings.HasSuffix(lines[i], "\\") || i+1 >= len(lines) {
					break
				}
				i++
			}
			continue
		}
		for strings.HasSuffix(lines[i], "\\") && i+1 < len(lines) {
			i++
		}
		t := strings.TrimSpace(line)
		switch word := strings.Fields(line + " x")[0]; word {
		case "ifdef", "ifndef", "ifeq", "ifneq", "else", "endif":
			switch {
			case word == "endif" && depth > 0:
				depth--
			case word != "endif" && word != "else":
				depth++
			}
			if cur != nil {
				cur.conditional = true
			}
			continue
		}
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		flush()
	}
	flush()
	return out
}

// recipeText is a recipe line as make gives it to the shell: the leading
// tab and the prefix characters `@`, `-`, `+` removed (GNU make removes
// them from every line of a `.ONESHELL` recipe when the shell is a POSIX
// shell).
func recipeText(line string) string {
	return strings.TrimLeft(strings.TrimPrefix(line, "\t"), "@-+ \t")
}

// perLine reads each logical line of the recipe as its own shell.
func (r makeRecipe) perLine(file string, bases []string) []Command {
	var out []Command
	for i := 0; i < len(r.lines); i++ {
		start := i
		logical := r.lines[i]
		for strings.HasSuffix(r.lines[i], "\\") && i+1 < len(r.lines) {
			i++
			logical += "\n" + r.lines[i]
		}
		recipe := recipeText(logical)
		cmds := Commands(file, bases, recipe)
		for j := range cmds {
			if cmds[j].Line > 0 {
				cmds[j].Line += r.at[start] - 1
			}
			if r.guarded[start] || strings.Contains(recipe, "$") {
				cmds[j].Position = false
			}
		}
		out = append(out, cmds...)
	}
	return out
}

// oneShell reads the whole recipe as one shell text (`.ONESHELL`).
func (r makeRecipe) oneShell(file string, bases []string) []Command {
	parts := make([]string, len(r.lines))
	for i, l := range r.lines {
		if i > 0 && strings.HasSuffix(r.lines[i-1], "\\") {
			// A continuation line keeps its text (make removes only a
			// leading recipe tab).
			parts[i] = strings.TrimPrefix(l, "\t")
			continue
		}
		parts[i] = recipeText(l)
	}
	cmds := Commands(file, bases, strings.Join(parts, "\n"))
	for j := range cmds {
		if cmds[j].Line > 0 && cmds[j].Line <= len(r.at) {
			idx := cmds[j].Line - 1
			cmds[j].Line = r.at[idx]
			if r.guarded[idx] || strings.Contains(parts[idx], "$") {
				cmds[j].Position = false
			}
		}
	}
	return cmds
}

// shellToken is a word or an operator of shell text, with the byte
// offset where a word starts.
type shellToken struct {
	word  Word
	op    string
	start int
}

// shellTokens reads shell text into words and operators (`;`, `&`, `&&`,
// `|`, `||`, `(`, `)`, `<`, `>`, newline as `;`). A heredoc ends the text;
// an unterminated quote gives ok false. With shell false, operator
// characters are word characters (compose's split).
func shellTokens(s string, shell bool) ([]shellToken, bool) {
	var out []shellToken
	var cur strings.Builder
	in, expands := false, false
	start := -1
	flush := func() {
		if in {
			out = append(out, shellToken{word: Word{Text: cur.String(), Expands: expands}, start: start})
		}
		cur.Reset()
		in, expands = false, false
		start = -1
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if start < 0 && c != ' ' && c != '\t' && !(shell && strings.IndexByte(";&|()<>\n#", c) >= 0) && !(c == '\n' && !shell) {
			start = i
		}
		switch {
		case c == '\'':
			j := strings.IndexByte(s[i+1:], '\'')
			if j < 0 {
				return nil, false
			}
			cur.WriteString(s[i+1 : i+1+j])
			i += j + 1
			in = true
		case c == '"':
			in = true
			i++
			for ; i < len(s) && s[i] != '"'; i++ {
				if s[i] == '\\' && i+1 < len(s) && strings.IndexByte("\"\\$`\n", s[i+1]) >= 0 {
					i++
					if s[i] != '\n' {
						cur.WriteByte(s[i])
					}
					continue
				}
				if s[i] == '$' || s[i] == '`' {
					expands = true
				}
				cur.WriteByte(s[i])
			}
			if i >= len(s) {
				return nil, false
			}
		case c == '\\':
			if i+1 < len(s) {
				i++
				if s[i] != '\n' {
					cur.WriteByte(s[i])
					in = true
				}
			}
		case c == ' ' || c == '\t' || (c == '\n' && !shell):
			flush()
		case c == '#' && !in && shell:
			for i < len(s) && s[i] != '\n' {
				i++
			}
			i--
		case c == '$' && shell:
			expands, in = true, true
			cur.WriteByte(c)
			if i+1 < len(s) && (s[i+1] == '(' || s[i+1] == '{') {
				open, close := s[i+1], byte(')')
				if open == '{' {
					close = '}'
				}
				depth := 0
				for i++; i < len(s); i++ {
					cur.WriteByte(s[i])
					if s[i] == open {
						depth++
					} else if s[i] == close {
						depth--
						if depth == 0 {
							break
						}
					}
				}
			}
		case c == '`' && shell:
			j := strings.IndexByte(s[i+1:], '`')
			if j < 0 {
				return nil, false
			}
			cur.WriteString(s[i : i+2+j])
			i += j + 1
			expands, in = true, true
		case shell && strings.IndexByte(";&|()<>\n", c) >= 0:
			flush()
			op := string(c)
			if c == '\n' {
				op = ";"
			}
			if i+1 < len(s) && (c == '&' || c == '|' || c == '<' || c == '>') && s[i+1] == c {
				op += string(c)
				i++
			}
			if op == "<<" {
				out = append(out, shellToken{op: op})
				return out, true
			}
			out = append(out, shellToken{op: op})
		default:
			if !in && c == '~' {
				expands = true
			}
			if shell && strings.IndexByte("*?[{", c) >= 0 {
				expands = true
			}
			if !shell && c == '$' {
				expands = true
			}
			cur.WriteByte(c)
			in = true
		}
	}
	flush()
	return out, true
}

// SplitWords splits text into words only (no operators).
func SplitWords(s string, shell bool) ([]Word, bool) {
	tokens, ok := shellTokens(s, shell)
	var out []Word
	for _, t := range tokens {
		if t.op == "" {
			out = append(out, t.word)
		}
	}
	return out, ok
}

// Commands reads shell text into simple commands. A command is in a
// command position when it is outside every compound command, function
// body, brace group and subshell, is not preceded by `||`, `|` or `&`, is
// not followed by `|`, and has no redirection. A top-level literal
// relative `cd D` in a command position moves later commands' working
// directory; any other directory change (T108 B8, changesDirectory) marks
// the later commands of its scope Lost: up to the closing parenthesis of
// a subshell, else the rest of the text (a compound body runs in the
// script's own shell).
func Commands(file string, bases []string, text string) []Command {
	tokens, ok := shellTokens(text, true)
	if !ok {
		return nil
	}
	var out []Command
	// lineAt is the 1-based line of a byte offset of text.
	lineAt := func(offset int) int {
		if offset < 0 {
			return 0
		}
		return 1 + strings.Count(text[:offset], "\n")
	}
	firstAt := -1
	// scopes holds the open subshells ("(", with the state they restore)
	// and compound commands (their opening keyword).
	type scope struct {
		kind string
		cwd  string
		lost bool
	}
	var scopes []scope
	cwd, lost := "", false
	before := ";"
	var words []Word
	redirect := false
	top := func() string {
		if len(scopes) == 0 {
			return ""
		}
		return scopes[len(scopes)-1].kind
	}
	emit := func(after string) {
		defer func() { words, redirect, firstAt = nil, false, -1 }()
		if len(words) == 0 {
			return
		}
		first := words[0].Text
		if words[0].Expands && first != "{" && first != "}" {
			first = ""
		}
		switch first {
		case "if", "while", "until", "{", "case", "for", "select":
			scopes = append(scopes, scope{kind: first})
			// The condition of an if, while or until and the first
			// command of a brace group are commands of the new scope.
			if first != "case" && first != "for" && first != "select" && changesDirectory(words[1:]) {
				lost = true
			}
			return
		case "fi", "esac", "done", "}":
			if t := top(); t != "" && t != "(" {
				scopes = scopes[:len(scopes)-1]
			}
			return
		case "then", "do", "else", "elif":
			words = words[1:]
		}
		if len(words) == 0 {
			return
		}
		position := len(scopes) == 0 && !redirect && before != "||" && before != "|" && before != "&" && before != "(" && after != "|"
		if changesDirectory(words) {
			if !position || words[0].Text != "cd" || len(words) != 2 || words[1].Expands || path.IsAbs(words[1].Text) || words[1].Text == "-" {
				lost = true
				return
			}
			cwd = path.Join(cwd, words[1].Text)
			return
		}
		out = append(out, Command{File: file, Bases: bases, Cwd: cwd, Lost: lost, Words: words, Position: position, Line: lineAt(firstAt)})
	}
	for _, t := range tokens {
		switch t.op {
		case "":
			if len(words) == 0 {
				firstAt = t.start
			}
			words = append(words, t.word)
		case "<", ">", "<<", ">>":
			redirect = true
		case "(":
			emit("(")
			scopes = append(scopes, scope{kind: "(", cwd: cwd, lost: lost})
			before = "("
		case ")":
			emit(")")
			// A `)` ending a case pattern closes no subshell.
			if top() != "case" {
				for i := len(scopes) - 1; i >= 0; i-- {
					if scopes[i].kind == "(" {
						cwd, lost = scopes[i].cwd, scopes[i].lost
						scopes = scopes[:i]
						break
					}
				}
			}
			before = ";"
		default:
			emit(t.op)
			before = t.op
		}
	}
	emit(";")
	return out
}

// changesDirectory reports a simple command that changes the shell's
// working directory: `cd`, `pushd` or `popd`, after any assignments and
// the prefixes `!`, `command`, `builtin` and `time`.
func changesDirectory(words []Word) bool {
	for len(words) > 0 && !words[0].Expands {
		switch w := words[0].Text; {
		case w == "cd" || w == "pushd" || w == "popd":
			return true
		case w == "!" || w == "command" || w == "builtin" || w == "time" || shellAssignmentWord(w):
			words = words[1:]
		default:
			return false
		}
	}
	return false
}

// shellAssignmentWord reports a `NAME=value` word.
func shellAssignmentWord(w string) bool {
	i := strings.IndexByte(w, '=')
	if i <= 0 {
		return false
	}
	for j := 0; j < i; j++ {
		c := w[j]
		if c != '_' && (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') && (j == 0 || c < '0' || c > '9') {
			return false
		}
	}
	return true
}
