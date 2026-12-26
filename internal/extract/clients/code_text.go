package clients

import (
	"sort"
	"strings"
)

// codeText is the masked text of a file (maskCode), or a piece of one, with
// what the readings of value_flow.go, follow.go and the axios audit ask of it
// again and again: the brackets, the long blank runs, and where each name
// stands. A question about one occurrence is then answered from the index and
// not by a walk over the file.
//
// steps counts what is still walked. The steps of a file are bounded by its
// size (stepsPerByte): a file that takes more is given up, and is a place the
// audit could not follow (row AX-U1). So the work on a file grows with its
// size and no faster, whatever the file holds.
type codeText struct {
	code  string
	steps *stepCount

	indexed bool
	// at are the offsets of the brackets, mate the index of the bracket that
	// closes or opens each (-1: none), top that of the innermost bracket
	// open after it (-1: none). As everywhere in these readings, the kinds
	// of brackets are not told apart.
	at, mate, top []int32
	// blanks are the runs of at least longBlank blank bytes.
	blanks [][2]int32

	// asked counts the names looked for before their index is built.
	asked int
	names map[string][][2]int

	// statements keeps statementsOf.
	statements []importStatement
	imported   bool
	// lines are the offsets of the line ends.
	lines []int32

	functions map[string]*functionReading
	// loaded keeps what following a name that holds a loaded module gives
	// (follower.followLoaded).
	loaded map[loadedName]*loadedReading
	// written keeps writesAddress.
	written *bool
}

// functionReading is functionText of one name, with what the audit asks of
// the function's text.
type functionReading struct {
	text  string
	ok    bool
	names []string
	named bool
	// writes keeps rewrites.
	writes *bool
}

// function is functionText, read once per name.
func (c *codeText) function(name string) *functionReading {
	f, ok := c.functions[name]
	if !ok {
		f = &functionReading{}
		f.text, f.ok = findFunction(c, name)
		c.spend(len(f.text))
		if c.functions == nil {
			c.functions = map[string]*functionReading{}
		}
		c.functions[name] = f
	}
	return f
}

func (f *functionReading) rewrites(c *codeText) bool {
	if f.writes == nil {
		writes := textWritesAddress(c.part(f.text), f.text)
		f.writes = &writes
	}
	return *f.writes
}

func (f *functionReading) calledNames(c *codeText) []string {
	if !f.named {
		f.named, f.names = true, c.part(f.text).namesBy(calledName)
	}
	return f.names
}

type stepCount struct{ used, limit int }

const (
	// stepsPerByte bounds the steps of a file, freeSteps those of a small
	// one. The files of the repositories measured so far take at most a fifth
	// of that (docs/adr/0112-client-url-recall-wave-2.md).
	stepsPerByte = 400
	freeSteps    = 4 << 20
	longBlank    = 64
	// expressionSteps is the cost of a byte read by a regular expression.
	expressionSteps = 8
	// occurrenceSteps is the cost of an occurrence whose value is followed,
	// beside what is walked for it.
	occurrenceSteps = 50
)

func newCodeText(code string) *codeText {
	return &codeText{code: code, steps: &stepCount{limit: freeSteps + stepsPerByte*len(code)}}
}

// part is a piece of the text, read as a text of its own on the file's steps.
func (c *codeText) part(s string) *codeText { return &codeText{code: s, steps: c.steps} }

func (c *codeText) spend(n int) { c.steps.used += n }

// spent reports a file given up: what was read of it since the last check
// does not count.
func (c *codeText) spent() bool { return c.steps.used > c.steps.limit }

func isBlank(b byte) bool { return b == ' ' || b == '\t' || b == '\r' || b == '\n' }

func (c *codeText) index() {
	if c.indexed {
		return
	}
	c.indexed = true
	c.spend(len(c.code))
	n := 0
	for i := 0; i < len(c.code); i++ {
		switch c.code[i] {
		case '(', '[', '{', ')', ']', '}':
			n++
		}
	}
	c.at, c.mate, c.top = make([]int32, 0, n), make([]int32, 0, n), make([]int32, 0, n)
	var open []int32
	blank := 0
	for i := 0; i <= len(c.code); i++ {
		if i == len(c.code) || !isBlank(c.code[i]) {
			if i-blank >= longBlank {
				c.blanks = append(c.blanks, [2]int32{int32(blank), int32(i)})
			}
			blank = i + 1
		}
		if i == len(c.code) {
			break
		}
		if c.code[i] == '\n' {
			c.lines = append(c.lines, int32(i))
			continue
		}
		k := int32(len(c.at))
		switch c.code[i] {
		case '(', '[', '{':
			open = append(open, k)
			c.mate = append(c.mate, -1)
		case ')', ']', '}':
			mate := int32(-1)
			if len(open) > 0 {
				mate = open[len(open)-1]
				open = open[:len(open)-1]
				c.mate[mate] = k
			}
			c.mate = append(c.mate, mate)
		default:
			continue
		}
		c.at = append(c.at, int32(i))
		top := int32(-1)
		if len(open) > 0 {
			top = open[len(open)-1]
		}
		c.top = append(c.top, top)
	}
}

// bracket returns the index of the first bracket at or after offset i.
func (c *codeText) bracket(i int) int {
	c.index()
	c.spend(1)
	return sort.Search(len(c.at), func(k int) bool { return int(c.at[k]) >= i })
}

func (c *codeText) mateOf(i int) (int, bool) {
	k := c.bracket(i)
	if k == len(c.at) || int(c.at[k]) != i || c.mate[k] < 0 {
		return 0, false
	}
	return int(c.at[c.mate[k]]), true
}

// closeOf returns the offset of the bracket closing the one at open.
func (c *codeText) closeOf(open int) (int, bool) {
	at, ok := c.mateOf(open)
	return at, ok && at > open
}

// openOf returns the offset of the bracket opening the one closed at close.
func (c *codeText) openOf(close int) (int, bool) {
	at, ok := c.mateOf(close)
	return at, ok && at < close
}

// enclosingOpen returns the offset of the bracket enclosing offset at, or
// -1 at the top level.
func (c *codeText) enclosingOpen(at int) int {
	k := c.bracket(at) - 1
	if k < 0 || c.top[k] < 0 {
		return -1
	}
	return int(c.at[c.top[k]])
}

// blankEnd returns the end of the blank run holding offset i, and blankStart
// the start of the one ending before i.
func (c *codeText) blankEnd(i int) int {
	for n := 0; i < len(c.code) && isBlank(c.code[i]); i++ {
		if n++; n == longBlank {
			c.index()
			k := sort.Search(len(c.blanks), func(k int) bool { return int(c.blanks[k][1]) > i })
			return int(c.blanks[k][1])
		}
	}
	return i
}

func (c *codeText) blankStart(i int) int {
	for n := 0; i > 0 && isBlank(c.code[i-1]); i-- {
		if n++; n == longBlank {
			c.index()
			k := sort.Search(len(c.blanks), func(k int) bool { return int(c.blanks[k][1]) >= i })
			return int(c.blanks[k][0])
		}
	}
	return i
}

// before is the text before offset i without the blanks at its end, after
// the text from i without those at its start.
func (c *codeText) before(i int) string { return c.code[:c.blankStart(i)] }
func (c *codeText) after(i int) string  { return c.code[c.blankEnd(i):] }

// occurrences returns the extents of the identifier name (not part of a
// longer one: `$` and `_` count as identifier characters, so `api$` is no
// occurrence of `api`).
func (c *codeText) occurrences(name string) [][2]int {
	if c.names == nil {
		if c.asked++; c.asked <= 4 || !plainName(name) {
			c.spend(len(c.code) / 8)
			return nameOccurrences(c.code, name)
		}
		c.spend(8 * len(c.code))
		c.names = map[string][][2]int{}
		for i := 0; i < len(c.code); {
			if !isIdentifierByte(c.code[i]) {
				i++
				continue
			}
			j := i + 1
			for j < len(c.code) && isIdentifierByte(c.code[j]) {
				j++
			}
			c.names[c.code[i:j]] = append(c.names[c.code[i:j]], [2]int{i, j})
			i = j
		}
	}
	if !plainName(name) {
		c.spend(len(c.code) / 8)
		return nameOccurrences(c.code, name)
	}
	out := c.names[name]
	c.spend(len(out))
	return out
}

// statementsOf are the import statements of the text, with the text itself as
// the source: their specifiers are blank.
func (c *codeText) statementsOf(texts *sourceTexts) []importStatement {
	if !c.imported {
		c.imported, c.statements = true, texts.importsOf(c.code, c.code)
	}
	return c.statements
}

// declaredAt reports that one of the words declares the name at offset at.
func (c *codeText) declaredAt(at int, words ...string) bool {
	head := c.before(at)
	if len(head) == at {
		return false
	}
	for _, w := range words {
		if wordBefore(head, w) {
			return !strings.HasSuffix(head[:len(head)-len(w)], ".")
		}
	}
	return false
}

// assignedAt returns the assignment operator after the name at an extent (no
// member of another object), and the offset after it; "" for none.
func (c *codeText) assignedAt(at [2]int) (string, int) {
	if at[0] > 0 && c.code[at[0]-1] == '.' {
		return "", 0
	}
	i := c.blankEnd(at[1])
	for _, op := range []string{"=", "+=", "??=", "||=", "&&="} {
		if strings.HasPrefix(c.code[i:], op) {
			return op, i + len(op)
		}
	}
	return "", 0
}

// lineStart returns the start of the line holding offset i.
func (c *codeText) lineStart(i int) int {
	c.index()
	k := sort.Search(len(c.lines), func(k int) bool { return int(c.lines[k]) >= i })
	if k == 0 {
		return 0
	}
	return int(c.lines[k-1]) + 1
}

// endsStatement is asiBreak for the line end at offset i of the text that
// starts at from.
func (c *codeText) endsStatement(from, i int) bool {
	j := i
	for j > from && (c.code[j-1] == ' ' || c.code[j-1] == '\t' || c.code[j-1] == '\r') {
		j--
	}
	c.spend(i - j)
	return asiBreak(c.code[from:j], c.after(i+1))
}

// leadingName is the identifier s starts with.
func leadingName(s string) string {
	if s == "" || !isIdentifierByte(s[0]) || s[0] >= '0' && s[0] <= '9' {
		return ""
	}
	i := 1
	for i < len(s) && isIdentifierByte(s[i]) {
		i++
	}
	return s[:i]
}

func plainName(name string) bool {
	for i := 0; i < len(name); i++ {
		if !isIdentifierByte(name[i]) {
			return false
		}
	}
	return name != ""
}

func nameOccurrences(code, name string) [][2]int {
	var out [][2]int
	for i := 0; i < len(code); {
		k := strings.Index(code[i:], name)
		if k < 0 {
			break
		}
		a := i + k
		b := a + len(name)
		if (a == 0 || !isIdentifierByte(code[a-1])) && (b == len(code) || !isIdentifierByte(code[b])) {
			out = append(out, [2]int{a, b})
		}
		i = a + 1
	}
	return out
}
