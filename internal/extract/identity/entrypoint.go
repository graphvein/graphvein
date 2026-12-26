package identity

import (
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/gateway"
)

// The entrypoint reader (rows EP of docs/extract/service-identity.md)
// follows a shell script that prepares an nginx container and starts
// nginx. It reads a closed list of statements and refuses the script at
// the first other one. A condition the repository does not decide takes
// both ways, so the result is every file system the script may leave; the
// caller uses it only when they all give nginx the same routing.

// epWritten is a file the script wrote outside nginx's configuration: the
// container files its content comes from, or Unknown.
type epWritten struct {
	From    []string
	Unknown bool
}

// epWorld is one possible state of the container while the script runs.
type epWorld struct {
	// files are the files whose content is known, by container path.
	files map[string]gateway.NginxFile
	// written are the paths the script wrote or removed.
	written map[string]epWritten
	vars    map[string]string
	started bool
}

func (w *epWorld) clone() *epWorld {
	c := &epWorld{files: make(map[string]gateway.NginxFile, len(w.files)), written: map[string]epWritten{}, vars: map[string]string{}, started: w.started}
	for k, v := range w.files {
		c.files[k] = v
	}
	for k, v := range w.written {
		c.written[k] = v
	}
	for k, v := range w.vars {
		c.vars[k] = v
	}
	return c
}

// maxWorlds bounds the states of one script.
const maxWorlds = 64

type epReader struct {
	args []string
	// served reports a container path the pages may be served from.
	served func(string) bool
	// render substitutes a template: the variables of list, or every one
	// when list is nil (envsubst without a SHELL-FORMAT).
	render func(text string, list map[string]bool) (string, map[int][]string)
	// assigned are the names the script sets, substituted those a
	// template uses, templates the repository files rendered.
	assigned, substituted map[string]bool
	templates             map[string]bool
	stop                  string
	line                  int
}

func (r *epReader) refuse(what string) {
	if r.stop == "" {
		r.stop = what + " at line " + strconv.Itoa(r.line)
	}
}

// Shell syntax.

type shPart struct {
	kind string // "text", "var", "command" or "other"
	text string
	// quoted marks a part inside quotes: it is one word whatever it holds.
	quoted bool
}

type shWord []shPart

type shToken struct {
	op   string // an operator, "" for a word
	word shWord
	line int
	// body is the text of a here-document (op "<<").
	body string
}

var shName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*`)

// shTokens splits a script. ok is false for syntax the reader does not
// know.
func shTokens(src string) (out []shToken, line int, ok bool) {
	line = 1
	var word shWord
	inWord := false
	flush := func() {
		if inWord {
			out = append(out, shToken{word: word, line: line})
		}
		word, inWord = nil, false
	}
	add := func(kind, text string, quoted bool) {
		inWord = true
		if n := len(word); kind == "text" && n > 0 && word[n-1].kind == "text" && word[n-1].quoted == quoted {
			word[n-1].text += text
			return
		}
		word = append(word, shPart{kind, text, quoted})
	}
	// dollar reads an expansion at i (src[i] is '$') and returns the next
	// index.
	dollar := func(i int, quoted bool) (int, bool) {
		rest := src[i+1:]
		switch {
		case strings.HasPrefix(rest, "(("):
			return 0, false
		case strings.HasPrefix(rest, "("):
			depth, q := 0, byte(0)
			for j := i + 1; j < len(src); j++ {
				c := src[j]
				switch {
				case q != 0:
					if c == '\\' && q == '"' {
						j++
					} else if c == q {
						q = 0
					}
				case c == '\'' || c == '"':
					q = c
				case c == '(':
					depth++
				case c == ')':
					depth--
					if depth == 0 {
						add("command", src[i+2:j], quoted)
						line += strings.Count(src[i:j], "\n")
						return j + 1, true
					}
				}
			}
			return 0, false
		case strings.HasPrefix(rest, "{"):
			end := strings.IndexByte(rest, '}')
			if end < 0 {
				return 0, false
			}
			name := rest[1:end]
			if shName.FindString(name) == name {
				add("var", name, quoted)
			} else if _, err := strconv.Atoi(name); err == nil {
				add("var", name, quoted)
			} else {
				add("other", rest[:end+1], quoted)
			}
			return i + 1 + end + 1, true
		case rest != "" && (rest[0] >= '0' && rest[0] <= '9' || rest[0] == '@' || rest[0] == '*' || rest[0] == '#' || rest[0] == '?' || rest[0] == '$'):
			add("var", rest[:1], quoted)
			return i + 2, true
		}
		if name := shName.FindString(rest); name != "" {
			add("var", name, quoted)
			return i + 1 + len(name), true
		}
		add("text", "$", quoted)
		return i + 1, true
	}
	var heredocs []int
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == '\\' && i+1 < len(src) && src[i+1] == '\n':
			line++
			i += 2
		case c == '\\' && i+1 < len(src):
			add("text", src[i+1:i+2], true)
			i += 2
		case c == '\'':
			end := strings.IndexByte(src[i+1:], '\'')
			if end < 0 {
				return nil, line, false
			}
			text := src[i+1 : i+1+end]
			add("text", text, true)
			line += strings.Count(text, "\n")
			i += end + 2
		case c == '"':
			inWord = true
			add("text", "", true)
			i++
			for {
				if i >= len(src) {
					return nil, line, false
				}
				if src[i] == '"' {
					i++
					break
				}
				switch {
				case src[i] == '\\' && i+1 < len(src) && strings.IndexByte("\"\\$`\n", src[i+1]) >= 0:
					if src[i+1] == '\n' {
						line++
					} else {
						add("text", src[i+1:i+2], true)
					}
					i += 2
				case src[i] == '`':
					return nil, line, false
				case src[i] == '$':
					next, good := dollar(i, true)
					if !good {
						return nil, line, false
					}
					i = next
				default:
					if src[i] == '\n' {
						line++
					}
					add("text", src[i:i+1], true)
					i++
				}
			}
		case c == '`':
			return nil, line, false
		case c == '$':
			next, good := dollar(i, false)
			if !good {
				return nil, line, false
			}
			i = next
		case c == '#' && !inWord:
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case c == ' ' || c == '\t' || c == '\r':
			flush()
			i++
		case c == '\n':
			flush()
			out = append(out, shToken{op: "\n", line: line})
			line++
			i++
			// The bodies of the line's here-documents follow.
			for _, h := range heredocs {
				if h+1 >= len(out) || out[h+1].op != "" {
					return nil, line, false
				}
				tag := ""
				for _, p := range out[h+1].word {
					if p.kind != "text" || p.quoted {
						// A quoted tag changes how the body expands.
						return nil, line, false
					}
					tag += p.text
				}
				body := ""
				for {
					if i >= len(src) {
						return nil, line, false
					}
					end := strings.IndexByte(src[i:], '\n')
					if end < 0 {
						end = len(src) - i
					}
					l := src[i : i+end]
					i = min(i+end+1, len(src))
					line++
					if l == tag {
						break
					}
					body += l + "\n"
				}
				out[h].body = body
			}
			heredocs = nil
		default:
			op := ""
			for _, o := range []string{"2>&1", ">&2", "1>&2", "<<-", "<<<", "&&", "||", ";;", ">>", "<<", "&>", ">", "<", "|", ";", "&", "(", ")"} {
				if strings.HasPrefix(src[i:], o) {
					op = o
					break
				}
			}
			if op == "" || (op == "2>&1" || op == "1>&2") && inWord {
				add("text", src[i:i+1], false)
				i++
				continue
			}
			if inWord && (op == ">" || op == "<" || op == ">>") && len(word) == 1 && word[0].kind == "text" && !word[0].quoted {
				if _, err := strconv.Atoi(word[0].text); err == nil {
					// A numbered redirection (2>/dev/null).
					if word[0].text != "2" || op != ">" {
						return nil, line, false
					}
					word, inWord = nil, false
					op = "2>"
					i--
				}
			}
			flush()
			if op == "2>" {
				out = append(out, shToken{op: op, line: line})
				i += 2
				continue
			}
			if op == "<<" {
				heredocs = append(heredocs, len(out))
			}
			out = append(out, shToken{op: op, line: line})
			i += len(op)
		}
	}
	flush()
	return append(out, shToken{op: "\n", line: line}), line, len(heredocs) == 0
}

// plain is a word's text when it is one unquoted literal (a keyword or a
// command name).
func (w shWord) plain() string {
	if len(w) == 1 && w[0].kind == "text" && !w[0].quoted {
		return w[0].text
	}
	return ""
}

// Statements.

type shStatement struct {
	line int
	// words, redirects and heredoc are a simple command's.
	words    []shWord
	stdin    *shWord
	stdout   *shWord
	document *string
	// guard is the test before `&&`.
	guard *shStatement
	// next is the command a pipe feeds.
	next *shStatement
	// condition, then and otherwise are an if statement's.
	condition       *shStatement
	then, otherwise []shStatement
}

type shParser struct {
	tokens []shToken
	at     int
	bad    int // the line of the first statement not parsed
}

func (p *shParser) peek() shToken {
	if p.at < len(p.tokens) {
		return p.tokens[p.at]
	}
	return shToken{op: "end"}
}

func (p *shParser) fail() bool {
	if p.bad == 0 {
		p.bad = p.peek().line
		if p.bad == 0 {
			p.bad = 1
		}
	}
	return false
}

func (p *shParser) skip() {
	for p.peek().op == "\n" || p.peek().op == ";" {
		p.at++
	}
}

// list parses statements until one of the words of end.
func (p *shParser) list(end ...string) ([]shStatement, string, bool) {
	var out []shStatement
	for {
		p.skip()
		t := p.peek()
		if t.op == "end" {
			return out, "", len(end) == 0 || p.fail()
		}
		if t.op != "" {
			return nil, "", p.fail()
		}
		for _, e := range end {
			if t.word.plain() == e {
				p.at++
				return out, e, true
			}
		}
		s, ok := p.statement()
		if !ok {
			return nil, "", false
		}
		out = append(out, s)
	}
}

func (p *shParser) statement() (shStatement, bool) {
	line := p.peek().line
	if p.peek().word.plain() == "if" {
		p.at++
		return p.branch(line)
	}
	s, ok := p.pipeline()
	if !ok {
		return s, false
	}
	if p.peek().op == "&&" {
		p.at++
		for p.peek().op == "\n" {
			p.at++
		}
		c, ok := p.pipeline()
		if !ok {
			return s, false
		}
		guard := s
		c.guard = &guard
		s = c
	}
	if op := p.peek().op; op != "\n" && op != ";" {
		return s, p.fail()
	}
	return s, true
}

// branch parses an if statement after its `if` or `elif`.
func (p *shParser) branch(line int) (shStatement, bool) {
	c, ok := p.pipeline()
	if !ok {
		return c, false
	}
	p.skip()
	if p.peek().word.plain() != "then" {
		return c, p.fail()
	}
	p.at++
	s := shStatement{line: line, condition: &c}
	then, end, ok := p.list("else", "elif", "fi")
	if !ok {
		return s, false
	}
	s.then = then
	switch end {
	case "else":
		if s.otherwise, _, ok = p.list("fi"); !ok {
			return s, false
		}
	case "elif":
		inner, ok := p.branch(p.peek().line)
		if !ok {
			return s, false
		}
		s.otherwise = []shStatement{inner}
		return s, true
	}
	return s, true
}

func (p *shParser) pipeline() (shStatement, bool) {
	s := shStatement{line: p.peek().line}
	for {
		t := p.peek()
		switch t.op {
		case "":
			s.words = append(s.words, t.word)
		case "2>&1", ">&2", "1>&2":
		case "2>":
			p.at++
			if w := p.peek(); w.op != "" || w.word.plain() != "/dev/null" {
				return s, p.fail()
			}
		case ">", "<", "<<":
			p.at++
			w := p.peek()
			if w.op != "" {
				return s, p.fail()
			}
			switch {
			case t.op == ">" && s.stdout == nil:
				s.stdout = &w.word
			case t.op == "<" && s.stdin == nil:
				s.stdin = &w.word
			case t.op == "<<" && s.document == nil:
				body := t.body
				s.document = &body
			default:
				return s, p.fail()
			}
		case "|":
			p.at++
			next, ok := p.pipeline()
			if !ok {
				return s, false
			}
			s.next = &next
			return s, len(s.words) > 0 || p.fail()
		default:
			return s, len(s.words) > 0 || p.fail()
		}
		p.at++
	}
}

// Running.

// value expands a word; known is false when a part has no value the
// repository gives.
func (r *epReader) value(w *epWorld, word shWord) (string, bool) {
	out := ""
	for _, p := range word {
		switch p.kind {
		case "text":
			if !p.quoted && strings.ContainsAny(p.text, "*?[~{") {
				return "", false
			}
			out += p.text
		case "var":
			if n, err := strconv.Atoi(p.text); err == nil {
				if n < 1 {
					return "", false
				}
				if n <= len(r.args) {
					if !p.quoted && strings.ContainsAny(r.args[n-1], " \t\n*?[") {
						return "", false
					}
					out += r.args[n-1]
				}
				continue
			}
			v, ok := w.vars[p.text]
			if !ok || !p.quoted && strings.ContainsAny(v, " \t\n*?[") {
				return "", false
			}
			out += v
		default:
			return "", false
		}
	}
	return out, true
}

// path expands a word to an absolute container path.
func (r *epReader) path(w *epWorld, word shWord) (string, bool) {
	v, ok := r.value(w, word)
	if !ok || !strings.HasPrefix(v, "/") {
		return "", false
	}
	if strings.HasSuffix(v, "/") && v != "/" {
		return path.Clean(v) + "/", true
	}
	return path.Clean(v), true
}

func (r *epReader) list(worlds []*epWorld, list []shStatement) []*epWorld {
	for _, s := range list {
		var next []*epWorld
		for _, w := range worlds {
			if r.stop != "" {
				return nil
			}
			if w.started {
				// `exec` replaced the shell.
				next = append(next, w)
				continue
			}
			next = append(next, r.statement(w, s)...)
		}
		if len(next) > maxWorlds {
			r.line = s.line
			r.refuse("too many branches")
			return nil
		}
		worlds = next
	}
	return worlds
}

func (r *epReader) statement(w *epWorld, s shStatement) []*epWorld {
	r.line = s.line
	if s.condition != nil {
		yes, decided := r.test(w, *s.condition)
		if r.stop != "" {
			return nil
		}
		tag("EP-3")
		if decided {
			if yes {
				return r.list([]*epWorld{w}, s.then)
			}
			return r.list([]*epWorld{w}, s.otherwise)
		}
		other := w.clone()
		return append(r.list([]*epWorld{w}, s.then), r.list([]*epWorld{other}, s.otherwise)...)
	}
	if s.guard != nil {
		yes, decided := r.test(w, *s.guard)
		if r.stop != "" {
			return nil
		}
		tag("EP-3")
		s.guard = nil
		if decided {
			if yes {
				return r.statement(w, s)
			}
			return []*epWorld{w}
		}
		other := w.clone()
		return append(r.statement(w, s), other)
	}
	if s.next != nil {
		r.refuse("a pipeline")
		return nil
	}
	r.command(w, s)
	return []*epWorld{w}
}

// test reads a condition: `[ ... ]` or `[[ ... ]]`, which changes no
// file. Only a test of the script's own arguments is decided.
func (r *epReader) test(w *epWorld, s shStatement) (yes, decided bool) {
	n := len(s.words)
	if n < 3 || s.next != nil || s.stdout != nil || s.stdin != nil || s.document != nil ||
		!(s.words[0].plain() == "[" && s.words[n-1].plain() == "]" || s.words[0].plain() == "[[" && s.words[n-1].plain() == "]]") {
		r.refuse("a condition")
		return false, false
	}
	for _, word := range s.words {
		for _, p := range word {
			if p.kind == "command" && !r.readOnly(p.text) {
				r.refuse("a condition's command")
				return false, false
			}
		}
	}
	if n == 4 && len(s.words[2]) > 0 {
		word := s.words[2]
		argument := false
		for _, p := range word {
			if p.kind == "text" && p.text == "" {
				continue
			}
			// Without quotes `[ -n $1 ]` with no argument is `[ -n ]`,
			// which is true.
			i, err := strconv.Atoi(p.text)
			argument = p.kind == "var" && err == nil && i > 0 && (p.quoted || s.words[0].plain() == "[[")
			if !argument {
				break
			}
		}
		if op := s.words[1].plain(); argument && (op == "-n" || op == "-z") {
			v, _ := r.value(w, word)
			return (v != "") == (op == "-n"), true
		}
	}
	return false, false
}

// readCommands are the commands of a command substitution (row EP-5),
// each writing nothing but its output, with the options that keep it so.
var readCommands = map[string]*regexp.Regexp{
	"echo": regexp.MustCompile(``), "printf": regexp.MustCompile(``), "cat": regexp.MustCompile(``), "hostname": regexp.MustCompile(`^$`),
	"date": regexp.MustCompile(`^\+`), "cut": regexp.MustCompile(``), "tr": regexp.MustCompile(``), "head": regexp.MustCompile(``),
	"tail": regexp.MustCompile(`^[^-]|^-[nc]`), "wc": regexp.MustCompile(``), "grep": regexp.MustCompile(``), "egrep": regexp.MustCompile(``),
	"curl": regexp.MustCompile(`^(-[kvsSLfI]+|--silent|--show-error|--fail|--location|--insecure|--connect-timeout|--max-time|-m|[^-].*)$`),
}

// readOnly reports a command substitution that changes no file.
func (r *epReader) readOnly(src string) bool {
	tokens, _, ok := shTokens(src)
	if !ok {
		return false
	}
	p := &shParser{tokens: tokens}
	list, _, ok := p.list()
	if !ok || len(list) != 1 {
		return false
	}
	for s := &list[0]; s != nil; s = s.next {
		if s.condition != nil || s.guard != nil || s.stdout != nil || s.document != nil || len(s.words) == 0 {
			return false
		}
		allowed := readCommands[s.words[0].plain()]
		if allowed == nil {
			return false
		}
		for _, word := range s.words[1:] {
			text := ""
			for _, part := range word {
				if part.kind == "command" || part.kind == "other" {
					return false
				}
				if part.kind == "var" && !part.quoted {
					// It could split into options.
					return false
				}
				if part.kind == "var" {
					text += "x"
				} else {
					text += part.text
				}
			}
			if !allowed.MatchString(text) {
				return false
			}
		}
	}
	return true
}

var (
	assignment = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)=`)
	setOption  = regexp.MustCompile(`^-[euxo]+$`)
	fileMode   = regexp.MustCompile(`^(0?[67][0-7][4-7]|a?\+[rx]+|u\+x|ug?o?\+x)$`)
	sedDelete  = regexp.MustCompile(`^([1-9][0-9]*)(?:,([1-9][0-9]*))?d$`)
)

func (r *epReader) assign(w *epWorld, word shWord) bool {
	if len(word) == 0 || word[0].kind != "text" || word[0].quoted {
		return false
	}
	m := assignment.FindStringSubmatch(word[0].text)
	if m == nil {
		return false
	}
	rest := append(shWord{{kind: "text", text: word[0].text[len(m[0]):]}}, word[1:]...)
	for _, p := range rest {
		if p.kind == "command" {
			if !r.readOnly(p.text) {
				r.refuse("a command substitution")
				return true
			}
			tag("EP-5")
		}
	}
	r.assigned[m[1]] = true
	if v, ok := r.value(w, rest); ok {
		w.vars[m[1]] = v
	} else {
		delete(w.vars, m[1])
	}
	return true
}

func (r *epReader) command(w *epWorld, s shStatement) {
	if len(s.words) == 0 {
		r.refuse("a redirection without a command")
		return
	}
	redirected := s.stdin != nil || s.stdout != nil || s.document != nil
	if r.assign(w, s.words[0]) {
		for _, word := range s.words[1:] {
			if r.stop == "" && !r.assign(w, word) {
				r.refuse("a command with its own variables")
			}
		}
		if redirected {
			r.refuse("a redirection")
		}
		tag("EP-2")
		return
	}
	name, ok := r.value(w, s.words[0])
	if !ok {
		r.refuse("a command that is not literal")
		return
	}
	args := s.words[1:]
	unread := func() { r.refuse("`" + strings.ReplaceAll(name, "`", "'") + "`") }
	if redirected && name != "echo" && name != "envsubst" && name != "cat" {
		unread()
		return
	}
	switch name {
	case "set":
		for i, a := range args {
			v := a.plain()
			if !setOption.MatchString(v) && !(v == "pipefail" && i > 0) {
				unread()
				return
			}
		}
		tag("EP-1")
	case "export":
		for _, a := range args {
			if a.plain() != "" && shName.FindString(a.plain()) == a.plain() {
				continue
			}
			if !r.assign(w, a) {
				unread()
				return
			}
		}
		tag("EP-2")
	case "echo":
		for _, a := range args {
			for _, p := range a {
				if p.kind == "command" && !r.readOnly(p.text) {
					unread()
					return
				}
			}
		}
		if s.stdin != nil || s.document != nil {
			unread()
			return
		}
		tag("EP-4")
		if s.stdout != nil {
			r.write(w, *s.stdout, gateway.NginxFile{}, false, nil)
		}
	case "cp", "mv":
		r.copy(w, args, name == "mv")
	case "chmod":
		if len(args) < 2 || !fileMode.MatchString(args[0].plain()) {
			unread()
			return
		}
		for _, a := range args[1:] {
			if _, ok := r.path(w, a); !ok {
				unread()
				return
			}
		}
		tag("EP-7")
	case "mkdir":
		if len(args) != 2 || args[0].plain() != "-p" {
			unread()
			return
		}
		if _, ok := r.path(w, args[1]); !ok {
			unread()
			return
		}
		tag("EP-7")
	case "envsubst":
		r.envsubst(w, s, args)
	case "sed":
		r.sed(w, args)
	case "cat":
		r.prepend(w, s, args)
	case "exec":
		if len(args) == 1 && len(args[0]) > 0 {
			var parts shWord
			for _, p := range args[0] {
				if p.kind != "text" || p.text != "" {
					parts = append(parts, p)
				}
			}
			if len(parts) == 1 && parts[0].kind == "var" && parts[0].text == "@" && parts[0].quoted {
				r.start(w, r.args)
				return
			}
		}
		r.startWords(w, args)
	case "nginx", "nginx-debug":
		r.startWords(w, s.words)
	default:
		unread()
	}
}

func (r *epReader) startWords(w *epWorld, words []shWord) {
	var args []string
	for _, a := range words {
		v, ok := r.value(w, a)
		if !ok {
			r.refuse("the command that starts nginx")
			return
		}
		args = append(args, v)
	}
	r.start(w, args)
}

// start reads the command that runs nginx (row EP-11): in the foreground,
// with its default configuration path.
func (r *epReader) start(w *epWorld, args []string) {
	if len(args) != 3 || path.Base(args[0]) != "nginx" && path.Base(args[0]) != "nginx-debug" || args[1] != "-g" || strings.TrimSpace(args[2]) != "daemon off;" {
		r.refuse("the command that starts nginx")
		return
	}
	tag("EP-11")
	w.started = true
}

// watched reports a container path that decides what nginx answers.
func (r *epReader) watched(p string) bool {
	return p == "/etc/nginx" || strings.HasPrefix(p, "/etc/nginx/") || r.served(p)
}

// write stores a file: its content when known, else only the container
// files it comes from.
func (r *epReader) write(w *epWorld, target shWord, f gateway.NginxFile, known bool, from []string) {
	p, ok := r.path(w, target)
	if !ok || strings.HasSuffix(p, "/") {
		r.refuse("a written path")
		return
	}
	r.store(w, p, f, known, from)
}

func (r *epReader) store(w *epWorld, p string, f gateway.NginxFile, known bool, from []string) {
	if strings.HasPrefix(p, "/etc/nginx/") && !known {
		r.refuse("the content of " + p)
		return
	}
	if p == "/dev/null" || p == "/dev/stdout" || p == "/dev/stderr" {
		return
	}
	if known {
		w.files[p] = f
	} else {
		delete(w.files, p)
	}
	w.written[p] = epWritten{From: from, Unknown: !known && len(from) == 0}
}

// origins are the container files a path's content comes from.
func (w *epWorld) origins(p string) []string {
	if o, ok := w.written[p]; ok {
		return o.From
	}
	if _, ok := w.files[p]; ok {
		return []string{p}
	}
	return nil
}

func (r *epReader) copy(w *epWorld, args []shWord, move bool) {
	name := map[bool]string{true: "`mv`", false: "`cp`"}[move]
	if len(args) == 3 && args[0].plain() == "-f" {
		args = args[1:]
	}
	if len(args) != 2 {
		r.refuse(name)
		return
	}
	from, ok1 := r.path(w, args[0])
	to, ok2 := r.path(w, args[1])
	if !ok1 || !ok2 || strings.HasSuffix(from, "/") {
		r.refuse(name)
		return
	}
	directory := strings.HasSuffix(to, "/") || to == "/etc/nginx" || to == "/etc/nginx/conf.d"
	to = path.Clean(to)
	for p := range w.files {
		if strings.HasPrefix(p, to+"/") {
			directory = true
		}
		if strings.HasPrefix(p, from+"/") {
			r.refuse(name + " of a folder")
			return
		}
	}
	if directory {
		to = path.Join(to, path.Base(from))
	}
	f, known := w.files[from]
	if !known && r.watched(to) && len(w.origins(from)) == 0 {
		r.refuse(name + " of a file the repository does not hold")
		return
	}
	tag("EP-6")
	r.store(w, to, f, known, w.origins(from))
	if move {
		if r.served(from) {
			w.written[from] = epWritten{Unknown: true}
		}
		delete(w.files, from)
	}
}

// envsubst renders a template (row EP-8).
func (r *epReader) envsubst(w *epWorld, s shStatement, args []shWord) {
	if s.stdin == nil || s.stdout == nil || s.document != nil || len(args) > 1 {
		r.refuse("`envsubst`")
		return
	}
	var list map[string]bool
	if len(args) == 1 {
		format := ""
		for _, p := range args[0] {
			if p.kind != "text" {
				r.refuse("`envsubst`")
				return
			}
			format += p.text
		}
		if strings.HasPrefix(format, "-") {
			r.refuse("`envsubst`")
			return
		}
		list = map[string]bool{}
		for _, m := range placeholder.FindAllStringSubmatch(format, -1) {
			list[m[1]+m[2]] = true
		}
	}
	from, ok1 := r.path(w, *s.stdin)
	to, ok2 := r.path(w, *s.stdout)
	f, known := w.files[from]
	if !ok1 || !ok2 || !known || from == to || f.Vars != nil {
		r.refuse("`envsubst`")
		return
	}
	for _, m := range placeholder.FindAllStringSubmatch(string(f.Content), -1) {
		if name := m[1] + m[2]; list == nil || list[name] {
			r.substituted[name] = true
		}
	}
	text, vars := r.render(string(f.Content), list)
	tag("EP-8")
	r.templates[f.Repo] = true
	r.store(w, to, gateway.NginxFile{Repo: f.Repo, Content: []byte(text), Vars: vars}, true, w.origins(from))
}

// routing are the words a deleted configuration line may not hold (row
// EP-9): the lines' own routing would go unseen.
var routing = regexp.MustCompile(`[{}]|\b(server|server_name|listen|location|upstream|root|alias|include|rewrite|return|if|set|map|try_files)\b|proxy_`)

// sed reads `sed -i 'N,Md' file` on a file with known content and
// `sed -i 's|a|b|' file` on a file that is not configuration (row EP-9).
func (r *epReader) sed(w *epWorld, args []shWord) {
	if len(args) != 3 || args[0].plain() != "-i" {
		r.refuse("`sed`")
		return
	}
	file, ok := r.path(w, args[2])
	if !ok || strings.HasSuffix(file, "/") {
		r.refuse("`sed`")
		return
	}
	program, literal := "", true
	for _, p := range args[1] {
		if p.kind == "command" || p.kind == "other" {
			r.refuse("`sed`")
			return
		}
		if p.kind == "var" {
			// The value is not read; it may hold any text but is part of
			// the replacement only if the program stays one `s` command.
			literal = false
			program += "\x00"
			continue
		}
		program += p.text
	}
	f, known := w.files[file]
	if m := sedDelete.FindStringSubmatch(program); m != nil && literal {
		if !known {
			r.refuse("`sed`")
			return
		}
		first, _ := strconv.Atoi(m[1])
		last := first
		if m[2] != "" {
			// GNU sed deletes one line when the range ends before it.
			last, _ = strconv.Atoi(m[2])
			last = max(last, first)
		}
		lines := strings.Split(string(f.Content), "\n")
		for i := first; i <= last && i <= len(lines); i++ {
			if l := strings.TrimSpace(lines[i-1]); !strings.HasPrefix(l, "#") && routing.MatchString(l) {
				r.refuse("`sed` on a routing line")
				return
			}
			// The line stays, empty, so the others keep their numbers.
			lines[i-1] = ""
		}
		tag("EP-9")
		f.Content = []byte(strings.Join(lines, "\n"))
		r.store(w, file, f, true, w.origins(file))
		return
	}
	if len(program) < 4 || program[0] != 's' || strings.HasPrefix(file, "/etc/nginx/") {
		r.refuse("`sed`")
		return
	}
	parts := strings.Split(program[1:], program[1:2])
	if len(parts) != 4 || parts[0] != "" || strings.Contains(program, "\n") || strings.Contains(parts[1], "\x00") || parts[3] != "" && parts[3] != "g" {
		r.refuse("`sed`")
		return
	}
	from := w.origins(file)
	if len(from) == 0 && r.watched(file) {
		r.refuse("`sed`")
		return
	}
	tag("EP-9")
	r.store(w, file, gateway.NginxFile{}, false, from)
}

// mainLine is a line a script may put before nginx.conf (row EP-10).
var mainLine = regexp.MustCompile(`^(#.*|(load_module|env)\s+[^\s;{}]+;)?$`)

// prepend reads `cat - file << END > out`.
func (r *epReader) prepend(w *epWorld, s shStatement, args []shWord) {
	if s.stdin != nil || s.stdout == nil || s.document == nil || len(args) != 2 || args[0].plain() != "-" {
		r.refuse("`cat`")
		return
	}
	from, ok := r.path(w, args[1])
	f, known := w.files[from]
	if !ok || !known || strings.ContainsAny(*s.document, "$`\\") {
		r.refuse("`cat`")
		return
	}
	for _, l := range strings.Split(*s.document, "\n") {
		if !mainLine.MatchString(strings.TrimSpace(l)) {
			r.refuse("the line `" + strings.ReplaceAll(strings.TrimSpace(l), "`", "'") + "` before the configuration")
			return
		}
	}
	if f.Repo != "" {
		// The added lines would move the file's line numbers.
		r.refuse("`cat` before a file of the repository")
		return
	}
	tag("EP-10")
	f.Content = append([]byte(*s.document), f.Content...)
	r.write(w, *s.stdout, f, true, w.origins(from))
}

// runEntrypoint follows script from the image's files and returns every
// state in which it starts nginx, or why it is not read.
func runEntrypoint(r *epReader, script string, files map[string]gateway.NginxFile) ([]*epWorld, string) {
	r.assigned, r.substituted, r.templates = map[string]bool{}, map[string]bool{}, map[string]bool{}
	first, _, _ := strings.Cut(script, "\n")
	if !shebang.MatchString(strings.TrimSpace(first)) {
		return nil, "its first line names no shell"
	}
	tokens, line, ok := shTokens(script)
	if !ok {
		return nil, "shell syntax at line " + strconv.Itoa(line)
	}
	p := &shParser{tokens: tokens}
	list, _, ok := p.list()
	if !ok {
		return nil, "shell syntax at line " + strconv.Itoa(p.bad)
	}
	tag("EP-1")
	w := &epWorld{files: map[string]gateway.NginxFile{}, written: map[string]epWritten{}, vars: map[string]string{}}
	for k, v := range files {
		w.files[k] = v
	}
	worlds := r.list([]*epWorld{w}, list)
	if r.stop != "" {
		tag("EP-U")
		return nil, r.stop
	}
	for _, w := range worlds {
		if !w.started {
			return nil, "a way through it does not start nginx"
		}
	}
	var changed []string
	for name := range r.substituted {
		if r.assigned[name] {
			changed = append(changed, name)
		}
	}
	if len(changed) > 0 {
		sort.Strings(changed)
		return nil, "it sets the template variable " + changed[0]
	}
	if len(r.templates) > 1 {
		return nil, "it renders more than one template"
	}
	return worlds, ""
}

var shebang = regexp.MustCompile(`^#!\s*(/usr/bin/env\s+(ba|da|a)?sh|(/usr)?/bin/(ba|da|a)?sh)(\s+-[eux]+)?$`)
