package javabuild

import "strings"

// This file is the Gradle build script lexer of row FN-M7 (review finding
// F5, T124): the comments and string literals of the Groovy DSL
// (build.gradle) and the Kotlin DSL (build.gradle.kts), so that a
// dependency line is read only when it is code. The script is text, never
// evaluated.
//
// GradleLexForms is the audit of the lexical forms the two languages give
// comments and strings (Groovy 4 language specification, "Syntax":
// comments, shebang line, strings; Kotlin 2 grammar: comments, shebang,
// string and character literals). Every form is handled by exactly one
// branch of MaskGradle; TestGradleLexForms checks each form with a case.
var GradleLexForms = []GradleLexForm{
	{"GL-1", "both", "line comment `//` to the end of the line"},
	{"GL-2", "groovy", "block comment `/* ... */` (also `/** ... */`), not nested: it ends at the first `*/`"},
	{"GL-3", "kotlin", "block comment `/* ... */`, nested: each `/*` inside needs its own `*/`"},
	{"GL-4", "both", "shebang line `#!` at the start of the file"},
	{"GL-5", "both", "single-line string `\"...\"` with backslash escapes and `${...}` templates (a GString in Groovy), ending on its line"},
	{"GL-6", "groovy", "single-quoted string `'...'` with backslash escapes, ending on its line"},
	{"GL-7", "kotlin", "character literal `'x'` with backslash escapes, ending on its line"},
	{"GL-8", "both", "triple-quoted string `\"\"\"...\"\"\"`, may span lines (Groovy: escapes and templates; Kotlin: raw, templates)"},
	{"GL-9", "groovy", "triple single-quoted string `'''...'''`, may span lines, backslash escapes"},
	{"GL-10", "groovy", "slashy string `/.../` where an operand may start (after `(`, `,`, `=`, `[`, `{`, `:`, `;`, an operator, or at a line start), backslash-escaped `/`, may span lines"},
	{"GL-11", "groovy", "dollar-slashy string `$/.../$`, escapes `$$` and `$/`, may span lines"},
}

// GradleLexForm is one audited lexical form: its id, the DSL it belongs to
// (groovy, kotlin or both) and the form.
type GradleLexForm struct {
	ID, Language, Form string
}

// LexTag is a test-only hook: every lexer branch reports its GL row.
var LexTag func(id string)

// lexTag reports a lexer branch to the claim hook (TestGradleLexForms).
func lexTag(id string) {
	if LexTag != nil {
		LexTag(id)
	}
}

// MaskGradle returns the script with every comment replaced by spaces and
// every multi-line or slashy string replaced by '#', byte for byte, line
// breaks kept: what is left on a line is code and single-line string
// literals. complete is false when a string or a comment does not close
// (a script Groovy or Kotlin would refuse); the masked text then ends at
// the start of the line where the unclosed form opened, and the rest of
// the script is not read.
func MaskGradle(source string, kotlin bool) (masked string, complete bool) {
	l := &gradleLexer{src: source, out: []byte(source), kotlin: kotlin}
	if strings.HasPrefix(source, "#!") {
		lexTag("GL-4")
		l.blankTo(l.lineEnd(0), ' ')
	}
	if !l.code(false) {
		return l.truncated(), false
	}
	return string(l.out), true
}

type gradleLexer struct {
	src    string
	out    []byte
	i      int
	kotlin bool
	// failAt is the offset of the form that did not close.
	failAt int
	// prev is the last code byte that is not a space (0 at a line start),
	// for the slashy string rule (GL-10).
	prev byte
}

func (l *gradleLexer) lineEnd(from int) int {
	if j := strings.IndexByte(l.src[from:], '\n'); j >= 0 {
		return from + j
	}
	return len(l.src)
}

// blankTo replaces src[l.i:end] with fill, keeping line breaks, and moves
// to end.
func (l *gradleLexer) blankTo(end int, fill byte) {
	for k := l.i; k < end && k < len(l.out); k++ {
		if l.out[k] != '\n' && l.out[k] != '\r' {
			l.out[k] = fill
		}
	}
	l.i = end
}

func (l *gradleLexer) fail(at int) bool {
	l.failAt = at
	return false
}

// truncated is the masked text up to the line where the unclosed form
// opened.
func (l *gradleLexer) truncated() string {
	start := strings.LastIndexByte(l.src[:l.failAt], '\n') + 1
	return string(l.out[:start])
}

// code lexes code until the end of the script, or, inside a template
// (`${...}`), until its closing brace. It reports false when a form does
// not close.
func (l *gradleLexer) code(template bool) bool {
	depth := 0
	for l.i < len(l.src) {
		c := l.src[l.i]
		rest := l.src[l.i:]
		switch {
		case c == '\n':
			l.prev = 0
			l.i++
		case c == ' ' || c == '\t' || c == '\r':
			l.i++
		case strings.HasPrefix(rest, "//"):
			lexTag("GL-1")
			l.blankTo(l.lineEnd(l.i), ' ')
		case strings.HasPrefix(rest, "/*"):
			if !l.blockComment() {
				return false
			}
		case strings.HasPrefix(rest, `"""`):
			lexTag("GL-8")
			if !l.multiline(`"""`, !l.kotlin) {
				return false
			}
			l.prev = '"'
		case !l.kotlin && strings.HasPrefix(rest, "'''"):
			lexTag("GL-9")
			if !l.multiline("'''", true) {
				return false
			}
			l.prev = '\''
		case c == '"':
			lexTag("GL-5")
			if !l.line('"', true) {
				return false
			}
			l.prev = '"'
		case c == '\'':
			if l.kotlin {
				lexTag("GL-7")
			} else {
				lexTag("GL-6")
			}
			if !l.line('\'', false) {
				return false
			}
			l.prev = '\''
		case !l.kotlin && strings.HasPrefix(rest, "$/"):
			lexTag("GL-11")
			if !l.dollarSlashy() {
				return false
			}
			l.prev = '/'
		case !l.kotlin && c == '/' && operandStart(l.prev):
			lexTag("GL-10")
			if !l.slashy() {
				return false
			}
			l.prev = '/'
		case template && c == '{':
			depth++
			l.prev = c
			l.i++
		case template && c == '}':
			if depth == 0 {
				l.i++
				return true
			}
			depth--
			l.prev = c
			l.i++
		default:
			l.prev = c
			l.i++
		}
	}
	if template {
		return l.fail(l.i)
	}
	return true
}

// operandStart reports a position where Groovy reads `/` as the start of
// a slashy string rather than division: after an opening bracket, a
// separator, an operator, or at a line start.
func operandStart(prev byte) bool {
	return prev == 0 || strings.IndexByte("(,=[{:;!&|?+-*%<>~^", prev) >= 0
}

// blockComment is GL-2 (Groovy, not nested) and GL-3 (Kotlin, nested). An
// unclosed comment is a script the compiler refuses: complete is false.
func (l *gradleLexer) blockComment() bool {
	start := l.i
	j := l.i + 2
	if l.kotlin {
		lexTag("GL-3")
		depth := 1
		for j < len(l.src) && depth > 0 {
			switch {
			case strings.HasPrefix(l.src[j:], "/*"):
				depth++
				j += 2
			case strings.HasPrefix(l.src[j:], "*/"):
				depth--
				j += 2
			default:
				j++
			}
		}
		if depth > 0 {
			return l.fail(start)
		}
	} else {
		lexTag("GL-2")
		k := strings.Index(l.src[j:], "*/")
		if k < 0 {
			return l.fail(start)
		}
		j += k + 2
	}
	l.blankTo(j, ' ')
	return true
}

// line is a string or character literal that ends on its line (GL-5,
// GL-6, GL-7); templates lexes `${...}` as code. Its text is kept: a
// dependency coordinate is one.
func (l *gradleLexer) line(quote byte, templates bool) bool {
	start := l.i
	l.i++
	for l.i < len(l.src) {
		c := l.src[l.i]
		switch {
		case c == '\\':
			if l.i+1 < len(l.src) && l.src[l.i+1] == '\n' {
				return l.fail(start)
			}
			l.i += 2
		case c == '\n':
			return l.fail(start)
		case c == quote:
			l.i++
			return true
		case templates && strings.HasPrefix(l.src[l.i:], "${"):
			l.i += 2
			saved := l.prev
			if !l.code(true) {
				return l.fail(start)
			}
			l.prev = saved
		default:
			l.i++
		}
	}
	return l.fail(start)
}

// multiline is GL-8 and GL-9: masked from its opening to its closing
// delimiter. escapes is false for a Kotlin raw string.
func (l *gradleLexer) multiline(delim string, escapes bool) bool {
	start := l.i
	j := l.i + len(delim)
	for j < len(l.src) {
		switch {
		case escapes && l.src[j] == '\\':
			j += 2
		case strings.HasPrefix(l.src[j:], delim):
			// A run of more quotes ends with the last three.
			j += len(delim)
			for j < len(l.src) && l.src[j] == delim[0] {
				j++
			}
			l.blankTo(j, '#')
			return true
		default:
			j++
		}
	}
	return l.fail(start)
}

// slashy is GL-10: masked to the next `/` that no backslash escapes.
func (l *gradleLexer) slashy() bool {
	start := l.i
	j := l.i + 1
	for j < len(l.src) {
		switch l.src[j] {
		case '\\':
			j += 2
		case '/':
			l.blankTo(j+1, '#')
			return true
		default:
			j++
		}
	}
	return l.fail(start)
}

// dollarSlashy is GL-11: masked to the closing `/$`; `$$` and `$/` are
// escapes.
func (l *gradleLexer) dollarSlashy() bool {
	start := l.i
	j := l.i + 2
	for j < len(l.src) {
		switch {
		case strings.HasPrefix(l.src[j:], "$$"), strings.HasPrefix(l.src[j:], "$/"):
			j += 2
		case strings.HasPrefix(l.src[j:], "/$"):
			l.blankTo(j+2, '#')
			return true
		default:
			j++
		}
	}
	return l.fail(start)
}
