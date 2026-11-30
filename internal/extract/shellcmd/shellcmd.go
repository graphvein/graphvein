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
}

// MakefileCommands reads each recipe line outside make conditionals; a
// `$` makes the line no command position.
func MakefileCommands(file string, bases []string, text string) []Command {
	lines := strings.Split(text, "\n")
	var out []Command
	depth := 0
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		logical := line
		for strings.HasSuffix(lines[i], "\\") && i+1 < len(lines) {
			i++
			logical += "\n" + lines[i]
		}
		if !strings.HasPrefix(line, "\t") {
			switch strings.Fields(line + " x")[0] {
			case "ifdef", "ifndef", "ifeq", "ifneq":
				depth++
			case "endif":
				if depth > 0 {
					depth--
				}
			}
			continue
		}
		recipe := strings.TrimLeft(strings.TrimPrefix(logical, "\t"), "@-+ \t")
		cmds := Commands(file, bases, recipe)
		for j := range cmds {
			if depth > 0 || strings.Contains(recipe, "$") {
				cmds[j].Position = false
			}
		}
		out = append(out, cmds...)
	}
	return out
}

// shellToken is a word or an operator of shell text.
type shellToken struct {
	word Word
	op   string
}

// shellTokens reads shell text into words and operators (`;`, `&`, `&&`,
// `|`, `||`, `(`, `)`, `<`, `>`, newline as `;`). A heredoc ends the text;
// an unterminated quote gives ok false. With shell false, operator
// characters are word characters (compose's split).
func shellTokens(s string, shell bool) ([]shellToken, bool) {
	var out []shellToken
	var cur strings.Builder
	in, expands := false, false
	flush := func() {
		if in {
			out = append(out, shellToken{word: Word{Text: cur.String(), Expands: expands}})
		}
		cur.Reset()
		in, expands = false, false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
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
		defer func() { words, redirect = nil, false }()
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
		out = append(out, Command{File: file, Bases: bases, Cwd: cwd, Lost: lost, Words: words, Position: position})
	}
	for _, t := range tokens {
		switch t.op {
		case "":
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
