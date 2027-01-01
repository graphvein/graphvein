package secretplaces

import (
	"regexp"
	"strings"
)

// What a script prints to the terminal (SO-6): an example in its help gives
// nothing a value.

var (
	printCommand = regexp.MustCompile(`^(?:(?:then|do|else|elif|if|!|\{|\()\s*)*(?:builtin\s+|command\s+)?(?:echo|printf)\s`)
	// toTerminal is a redirection that stays on the terminal.
	toTerminal = regexp.MustCompile(`[0-9]?>{1,2}\s*(?:&[12]|/dev/(?:stdout|stderr|tty))`)
	// blockTaken is the end of a block whose output goes elsewhere, and
	// outputTaken sends all that follows into a file.
	blockTaken  = regexp.MustCompile(`^(\s*)(?:\}|\)|done|fi|esac)(?:[\s;>|&0-9].*?)?(?:>|\|)`)
	blockOpens  = regexp.MustCompile(`^(\s*)(?:(?:for|while|until|if|case|select)\b|(?:.*[\s(])?[{(]\s*$)`)
	outputTaken = regexp.MustCompile(`(?m)^[ \t]*exec\s[^\n]*>`)
	shellFunc   = regexp.MustCompile(`^(?:function\s+)?([A-Za-z_][A-Za-z0-9_-]*)\s*(?:\(\)\s*)?[{(]\s*$|^(?:function\s+)?([A-Za-z_][A-Za-z0-9_-]*)\s*\(\)`)
)

// printed has the lines of a script whose text goes to the terminal alone:
// echo or printf, without a file or a program behind it, in no block and no
// function whose output is taken. In doubt a line is none of them.
func printed(source string) map[int]bool {
	out := map[int]bool{}
	if !strings.Contains(source, "echo") && !strings.Contains(source, "printf") {
		return out
	}
	// An || is no pipe.
	rest := strings.ReplaceAll(toTerminal.ReplaceAllString(source, ""), "||", "&&")
	if outputTaken.MatchString(rest) {
		return out
	}
	lines := strings.Split(rest, "\n")
	inBlock := map[int]bool{}
	for end, line := range lines {
		m := blockTaken.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		// Up to the line that opens it, as far left as it ends; to the top of
		// the file without one.
		for i := end - 1; i >= 0; i-- {
			inBlock[i] = true
			if o := blockOpens.FindStringSubmatch(lines[i]); o != nil && o[1] == m[1] {
				break
			}
		}
	}
	taken := map[string]bool{}
	function := ""
	open := false // the line before goes on here
	for i, line := range strings.Split(source, "\n") {
		text := strings.TrimSpace(line)
		if m := shellFunc.FindStringSubmatch(text); m != nil && !open {
			if function = m[1]; function == "" {
				function = m[2]
			}
			if _, ok := taken[function]; !ok {
				taken[function] = outputUsed(rest, function)
			}
		} else if strings.HasPrefix(line, "}") || strings.HasPrefix(line, ")") {
			function = ""
		}
		alone, goesOn := onlyPrints(text)
		if !open && alone && !taken[function] && !inBlock[i] {
			out[i+1] = true
		}
		open = goesOn
	}
	return out
}

// outputUsed reports a function that is called where its output is kept: in
// $(...), before a pipe or with a redirection.
func outputUsed(source, name string) bool {
	q := regexp.QuoteMeta(name)
	return regexp.MustCompile("(?m)(?:\\$\\(|`)[^\\n]*\\b" + q + "\\b|\\b" + q + "\\b[^\\n]*(?:>|\\|[^|]|\\|$)").MatchString(source)
}

// onlyPrints reports a line whose every command that prints does so to the
// terminal, and a line that ends inside a text or is continued.
func onlyPrints(line string) (alone, goesOn bool) {
	line = toTerminal.ReplaceAllString(line, "")
	quote := byte(0)
	from := 0
	prints, other := false, false
	part := func(to int) {
		switch text := strings.TrimSpace(line[from:to]); {
		case text == "":
		case printCommand.MatchString(text + " "):
			prints = true
		case strings.Contains(text, "="):
			other = true // it may give a value itself
		}
	}
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case c == '\\' && quote != '\'':
			if i == len(line)-1 {
				return false, true
			}
			i++
		case quote != 0:
			if c == quote {
				quote = 0
			} else if quote == '"' && (c == '`' || c == '$' && i+1 < len(line) && line[i+1] == '(') {
				return false, false // a command inside the text
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '>' || c == '<' || c == '`' || c == '$' && i+1 < len(line) && line[i+1] == '(':
			return false, false
		case c == '|' && i+1 < len(line) && line[i+1] == '|', c == '&' && i+1 < len(line) && line[i+1] == '&':
			part(i)
			i++
			from = i + 1
		case c == '|':
			return false, strings.TrimSpace(line[i+1:]) == ""
		case c == ';' || c == '&':
			part(i)
			from = i + 1
		}
	}
	if quote != 0 {
		return false, true
	}
	part(len(line))
	return prints && !other, false
}

// barePair is a printed text that is a line of a settings file and nothing
// else. Another program may take it from there, so it stays a place.
var barePair = regexp.MustCompile(`\b(?:echo|printf)\s+(?:-[neE]+\s+)?["']?[A-Za-z_][A-Za-z0-9_]*=(?:"[^"]*"|'[^']*'|[^\s"']*)(?:\\n)?["']?\s*(?:[;&|}].*)?$`)
