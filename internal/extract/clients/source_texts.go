package clients

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
)

// sourceTexts keeps what the text readings of one link derive from a whole
// file, so that every file is masked and its import statements are read once,
// however many calls, objects and audits ask (TestLinkReadsFilesOnce). It
// lives as long as the resolver of the link. A nil one reads anew each time.
type sourceTexts struct {
	// All are keyed by content: a component's script blocks are texts of
	// their own, padded to their place in the file.
	masked   map[string]*codeText
	stripped map[string]stripping
	imports  map[importsKey][]importStatement
	found    map[foundKey][][]int
	// files keeps source.
	files map[string]*fileText
	// given are the files given up (row AX-N3).
	given map[string]bool
	// lines are the offsets of the line ends, by file.
	lines map[string][]int
}

// textRead, when a test sets it, is told every reading of a text.
var textRead func(kind, text string)

func reading(kind, text string) {
	if textRead != nil {
		textRead(kind, text)
	}
}

// filePattern is an expression looked for in whole files. Its matches are
// read through in, which keeps them for the link.
type filePattern struct {
	re *regexp.Regexp
	// sign, when set, is a cheap look for what every match of re holds: a
	// text without it is not searched.
	sign func(code string) bool
}

// holding is the sign of an expression whose every match holds one of the
// words.
func holding(words ...string) func(string) bool {
	return func(code string) bool {
		for _, w := range words {
			if strings.Contains(code, w) {
				return true
			}
		}
		return false
	}
}

// called is the sign of an expression whose every match holds one of the
// words, any white space and an opening parenthesis.
func called(words ...string) func(string) bool {
	return func(code string) bool {
		for _, w := range words {
			for rest := code; ; {
				_, after, ok := strings.Cut(rest, w)
				if !ok {
					break
				}
				if strings.HasPrefix(strings.TrimLeft(after, " \t\n\f\r"), "(") {
					return true
				}
				rest = after
			}
		}
		return false
	}
}

type stripping struct {
	text string
	ok   bool
}

type foundKey struct{ re, code string }

// in returns the submatch indexes of every match in code; the result is
// shared and must not be changed.
func (p filePattern) in(t *sourceTexts, code string) [][]int {
	if p.sign != nil && !p.sign(code) {
		return nil
	}
	if t != nil {
		if list, ok := t.found[foundKey{p.re.String(), code}]; ok {
			return list
		}
	}
	reading(p.re.String(), code)
	list := p.re.FindAllStringSubmatchIndex(code, -1)
	if t != nil {
		t.found[foundKey{p.re.String(), code}] = list
	}
	return list
}

type importsKey struct{ code, src string }

func newSourceTexts() *sourceTexts {
	return &sourceTexts{masked: map[string]*codeText{}, lines: map[string][]int{}, stripped: map[string]stripping{}, imports: map[importsKey][]importStatement{}, found: map[foundKey][][]int{}}
}

// fileText is one source file: its text, the masked text and the import
// statements, each made once.
type fileText struct {
	src        string
	masked     *codeText
	statements []importStatement
	imported   bool
	texts      *sourceTexts
}

// source is the file's text; every reader asks for it here, since making a
// string of the source, or finding it again by its content, takes a walk
// over the file each time.
func (r *resolver) source(file string) *fileText {
	if r.texts == nil {
		return &fileText{src: string(r.sources[file])}
	}
	f, ok := r.texts.files[file]
	if !ok {
		f = &fileText{src: string(r.sources[file]), texts: r.texts}
		if r.texts.files == nil {
			r.texts.files = map[string]*fileText{}
		}
		r.texts.files[file] = f
	}
	return f
}

func (f *fileText) text() *codeText {
	if f.masked == nil {
		f.masked = f.texts.text(f.src)
	}
	return f.masked
}

func (f *fileText) imports() []importStatement {
	if !f.imported {
		f.imported, f.statements = true, f.texts.importsOf(f.text().code, f.src)
	}
	return f.statements
}

// mask is maskCode.
func (t *sourceTexts) mask(src string) string { return t.text(src).code }

// text is maskCode with the index of the masked text.
func (t *sourceTexts) text(src string) *codeText {
	if t == nil {
		return newCodeText(maskCode(src))
	}
	c, ok := t.masked[src]
	if !ok {
		c = newCodeText(maskCode(src))
		t.masked[src] = c
	}
	return c
}

// composed is the index of a masked text made of the script blocks of a file.
func (t *sourceTexts) composed(code string) *codeText {
	if t == nil {
		return newCodeText(code)
	}
	key := "\x00" + code
	c, ok := t.masked[key]
	if !ok {
		c = newCodeText(code)
		t.masked[key] = c
	}
	return c
}

// giveUp records a file whose steps are spent, for its diagnostic.
func (t *sourceTexts) giveUp(file string) {
	woTag("AX-N3")
	if t == nil {
		return
	}
	if t.given == nil {
		t.given = map[string]bool{}
	}
	t.given[file] = true
}

// NotFollowedDiagnostic is the code of the diagnostic on a file given up.
const NotFollowedDiagnostic = "axios_file_not_followed"

// givenUp is one diagnostic per file given up.
func (t *sourceTexts) givenUp() []contract.Diagnostic {
	if t == nil {
		return nil
	}
	var out []contract.Diagnostic
	for _, file := range sortedKeys(t.given) {
		out = append(out, contract.Diagnostic{Type: "diagnostic", File: file, Severity: "info", Code: NotFollowedDiagnostic,
			Message: "Graphvein stopped reading " + file + " for changes to axios requests, because the file is too long to follow completely. Links that depend on this file name it in their assumptions."})
	}
	return out
}

// site is siteAt.
func (t *sourceTexts) site(file, src string, at int) string {
	if t == nil {
		return siteAt(file, src, at)
	}
	lines, ok := t.lines[file]
	if !ok {
		for i := 0; i < len(src); i++ {
			if src[i] == '\n' {
				lines = append(lines, i)
			}
		}
		t.lines[file] = lines
	}
	return file + ":" + strconv.Itoa(sort.SearchInts(lines, at)+1)
}

// strip is stripComments.
func (t *sourceTexts) strip(src string) (string, bool) {
	if t == nil {
		return stripComments(src)
	}
	out, ok := t.stripped[src]
	if !ok {
		out.text, out.ok = stripComments(src)
		t.stripped[src] = out
	}
	return out.text, out.ok
}

// importsOf is importStatements; the result is shared and must not be
// changed.
func (t *sourceTexts) importsOf(code, src string) []importStatement {
	if t == nil {
		return importStatements(code, src)
	}
	key := importsKey{code, src}
	list, ok := t.imports[key]
	if !ok {
		list = importStatements(code, src)
		t.imports[key] = list
	}
	return list
}
