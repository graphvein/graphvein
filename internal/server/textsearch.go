package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"regexp"
	"regexp/syntax"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/generated"
	"github.com/graphvein/graphvein/internal/secretclass"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/testscope"
)

// This file searches the text of the indexed files (ADR 0127): the MCP
// server's search_text tool and graphvein search. It keeps no index of its
// own. The files are read as the source view reads them (readConfined), and
// the search runs on the lines as the source view shows them, with every
// recognised credential as "*". Whether a line matches therefore never
// depends on the credential in it, so no search can confirm one.

// Bounds of a text search.
const (
	// MaxTextPattern is the longest text or expression, in bytes.
	MaxTextPattern = 1000
	// MaxTextLine is how much of one line is searched, in bytes. Longer
	// lines are minified code and data; TextAnswer.LongLines counts them.
	MaxTextLine = MaxLineBytes
	// maskedLine is how much of a long line the masking reads, so that a
	// credential cut by MaxTextLine is still recognised.
	maskedLine = 2 * MaxTextLine
	// maxShownLine is the length of a line in the answer, in runes: a
	// longer one is cut around the match.
	maxShownLine = 200
	// MaxTextContext bounds the lines around a match.
	MaxTextContext = 5
	// TextSearchBudget is the time after which a search stops and says
	// which files it did not reach.
	TextSearchBudget = 10 * time.Second
)

// Categories of a searched file. The first that applies counts: generated
// files, then test code, then documentation; the rest is production.
const (
	TextProduction    = "production"
	TextTest          = "test"
	TextDocumentation = "documentation"
	TextGenerated     = "generated"
	// TextAll is the scope of every category.
	TextAll = "all"
)

// TextCategories are the categories in the order an answer lists them.
var TextCategories = []string{TextProduction, TextTest, TextDocumentation, TextGenerated}

// TextQuery is one text search of one repository.
type TextQuery struct {
	Pattern string
	// Regexp reads Pattern as a Go regular expression instead of a text.
	Regexp bool
	// CaseSensitive tells upper and lower case apart.
	CaseSensitive bool
	// Path keeps the files at or below a repository-relative path, or, when
	// it holds *, ? or [, the files a pattern in graphvein.yaml's syntax
	// matches (web/**/*.ts, *.sql).
	Path string
	// Scope is a category of TextCategories or TextAll; "" is production.
	Scope string
	// Context is the number of lines shown around a match.
	Context int
	// Offset and Limit select the matching lines returned.
	Offset, Limit int
	// Budget replaces TextSearchBudget unless it is 0. A negative one is used
	// up: no file is searched, and every one is counted as not reached.
	Budget time.Duration
	// DotFoldersLast lists the files in folders whose name starts with a
	// dot (.github) after the others; both parts stay in path order.
	DotFoldersLast bool
}

// TextCount counts matching lines and the files that hold them.
type TextCount struct {
	Lines int `json:"lines"`
	Files int `json:"files"`
}

// TextMatch is one matching line. Text is the line as the source view shows
// it, without its indentation and cut around the match when long.
type TextMatch struct {
	Line int    `json:"line"`
	Text string `json:"text"`
	// Ranges are the matched parts of Text, start and end (exclusive) in
	// UTF-16 units, what a browser slices. Column is the byte column of the
	// first one in the file's own line, 0 where the masking changed the
	// bytes before it.
	Ranges [][2]int `json:"-"`
	Column int      `json:"-"`
	// Before and After are the lines around the match, on request.
	Before []string `json:"before,omitempty"`
	After  []string `json:"after,omitempty"`
}

// TextGroup is the matches that follow each other in one stored node.
type TextGroup struct {
	File string `json:"file"`
	// Node is the innermost stored function, route, command, class or table
	// around the matches, or the file's own node when none is. In a file that
	// changed since the index a node counts only while its text still stands
	// at its place.
	Node      *contract.Node `json:"-"`
	Category  string         `json:"-"`
	FileState string         `json:"-"`
	// FileID is the identity of the file's stored node, "" without one, and
	// FileLines the number of matching lines in the whole file.
	FileID    string `json:"-"`
	FileLines int    `json:"-"`
	// TestCode marks a match inside test code of a production file.
	TestCode bool        `json:"-"`
	Matches  []TextMatch `json:"matches"`
}

// TextAnswer is the answer to one TextQuery. Counts are exact for the files
// searched.
type TextAnswer struct {
	// Total counts the matches of the asked scope, ByCategory all of them.
	Total      TextCount
	ByCategory map[string]TextCount
	Groups     []TextGroup
	// Searched counts the files read, NotReached those left when the time
	// was up, and Unreadable names those the index holds and that could not
	// be read now (deleted, too large, no longer text).
	Searched, NotReached int
	Unreadable           []string
	// LongLines counts lines longer than MaxTextLine: the rest of such a
	// line was not searched.
	LongLines int
	// PathFiles is the number of indexed files Path keeps.
	PathFiles int
	Elapsed   time.Duration
}

// TextPatternError is a query that cannot be run; its text says why.
type TextPatternError struct{ Message string }

func (e *TextPatternError) Error() string { return e.Message }

func patternError(format string, args ...any) error {
	return &TextPatternError{fmt.Sprintf(format, args...)}
}

// ErrTextChanged reports a file saved between the search and the reading of
// the lines to show: the lines found are no longer the file's.
var ErrTextChanged = errors.New("a file changed while it was searched: call again")

// textPiece is a text without which a line cannot match.
type textPiece struct {
	text string
	// fold compares it without regard to ASCII case; text is then in lower
	// case.
	fold bool
}

// textPattern is a compiled query: the expression that decides, and the
// pieces of which every matching line holds one. No pieces means that only
// the expression can tell.
type textPattern struct {
	re     *regexp.Regexp
	pieces []textPiece
}

func compileText(q TextQuery) (textPattern, error) {
	var out textPattern
	switch {
	case strings.TrimSpace(q.Pattern) == "":
		return out, patternError("the text to search for is empty")
	case len(q.Pattern) > MaxTextPattern:
		return out, patternError("the text to search for is longer than %d bytes", MaxTextPattern)
	case !utf8.ValidString(q.Pattern):
		return out, patternError("the text to search for is not valid UTF-8")
	case !q.Regexp && strings.ContainsAny(q.Pattern, "\r\n"):
		return out, patternError("the search reads one line at a time: search for one line of the text")
	}
	expression := q.Pattern
	if !q.Regexp {
		expression = regexp.QuoteMeta(expression)
	}
	if _, err := syntax.Parse(expression, syntax.Perl); err != nil {
		reason := err.Error()
		var se *syntax.Error
		if errors.As(err, &se) {
			reason = se.Code.String() + ": " + se.Expr
		}
		return out, patternError("%q is not a regular expression Go can read (%s); look-around and back-references are not supported", q.Pattern, reason)
	}
	if !q.CaseSensitive {
		expression = "(?i:" + expression + ")"
	}
	re, err := regexp.Compile(expression)
	if err != nil {
		return out, patternError("%q is not a regular expression Go can read: %v", q.Pattern, err)
	}
	if re.MatchString("") {
		return out, patternError("%q matches an empty line, so it would match everything", q.Pattern)
	}
	tree, err := syntax.Parse(expression, syntax.Perl)
	if err != nil {
		return out, patternError("%q is not a regular expression Go can read", q.Pattern)
	}
	return textPattern{re: re, pieces: piecesOf(tree)}, nil
}

// piecesOf returns texts of which every match holds at least one, nil when
// there are none. A piece never holds "*", so a masked line holds it only
// where the file's own line does.
func piecesOf(re *syntax.Regexp) []textPiece {
	switch re.Op {
	case syntax.OpLiteral:
		fold := re.Flags&syntax.FoldCase != 0
		best := ""
		for _, part := range strings.FieldsFunc(string(re.Rune), func(r rune) bool { return r == '*' || fold && r >= utf8.RuneSelf }) {
			if len(part) > len(best) {
				best = part
			}
		}
		if best == "" {
			return nil
		}
		if fold {
			best = strings.ToLower(best)
		}
		return []textPiece{{best, fold}}
	case syntax.OpCapture, syntax.OpPlus:
		return piecesOf(re.Sub[0])
	case syntax.OpRepeat:
		if re.Min > 0 {
			return piecesOf(re.Sub[0])
		}
	case syntax.OpConcat:
		// The part whose shortest piece is longest rules out most lines.
		var best []textPiece
		for _, sub := range re.Sub {
			if p := piecesOf(sub); p != nil && (best == nil || shortest(p) > shortest(best)) {
				best = p
			}
		}
		return best
	case syntax.OpAlternate:
		var all []textPiece
		for _, sub := range re.Sub {
			p := piecesOf(sub)
			if p == nil {
				return nil
			}
			all = append(all, p...)
		}
		return all
	}
	return nil
}

func shortest(pieces []textPiece) int {
	n := len(pieces[0].text)
	for _, p := range pieces {
		n = min(n, len(p.text))
	}
	return n
}

// lowerLetters is data with the letters A to Z in lower case, offsets kept.
func lowerLetters(data []byte) []byte {
	out := make([]byte, len(data))
	for i, c := range data {
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		out[i] = c
	}
	return out
}

// foldsToASCII are the two letters outside ASCII that Go's case folding
// makes equal to s and k.
var foldsToASCII = [][]byte{[]byte("\u017f"), []byte("\u212a")}

// possibleLines returns the numbers of the lines that hold a piece of the
// pattern, ascending, or all of them when no piece can tell. It reads the
// file's own text, never saying which lines match.
func (p textPattern) possibleLines(data []byte) []int {
	every := p.pieces == nil
	var lower []byte
	for _, piece := range p.pieces {
		if piece.fold && lower == nil {
			lower = lowerLetters(data)
			for _, letter := range foldsToASCII {
				every = every || bytes.Contains(data, letter)
			}
		}
	}
	if every {
		n := bytes.Count(data, []byte("\n"))
		if len(data) > 0 && data[len(data)-1] != '\n' {
			n++
		}
		out := make([]int, n)
		for i := range out {
			out[i] = i + 1
		}
		return out
	}
	var out []int
	for _, piece := range p.pieces {
		text := data
		if piece.fold {
			text = lower
		}
		want := []byte(piece.text)
		line, counted := 1, 0
		for at := 0; at < len(text); {
			k := bytes.Index(text[at:], want)
			if k < 0 {
				break
			}
			k += at
			line += bytes.Count(text[counted:k], []byte("\n"))
			counted = k
			out = append(out, line)
			end := bytes.IndexByte(text[k:], '\n')
			if end < 0 {
				break
			}
			at = k + end + 1
		}
	}
	if len(p.pieces) > 1 {
		sort.Ints(out)
		kept := out[:0]
		for i, n := range out {
			if i == 0 || n != out[i-1] {
				kept = append(kept, n)
			}
		}
		out = kept
	}
	return out
}

// textLines are the lines of a file as the search masks them: without a
// byte order mark and cut at maskedLine.
func textLines(data []byte) []string {
	text := strings.TrimSuffix(strings.TrimPrefix(string(data), bom), "\n")
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if len(l) > maskedLine {
			lines[i] = cutBytes(l, maskedLine)
		}
	}
	return lines
}

func cutBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// find returns the numbers of the matching lines of a file and their masked
// texts.
func (p textPattern) find(ctx context.Context, file string, data []byte) (at []int, texts []string) {
	possible := p.possibleLines(data)
	if len(possible) == 0 {
		return nil, nil
	}
	lines := textLines(data)
	for len(possible) > 0 && possible[len(possible)-1] > len(lines) {
		possible = possible[:len(possible)-1]
	}
	const batch = 2000
	if len(possible) <= batch {
		for i, text := range secretclass.HideLinesAt(file, lines, possible) {
			if text = cutBytes(text, MaxTextLine); p.re.MatchString(text) {
				at, texts = append(at, possible[i]), append(texts, text)
			}
		}
		return at, texts
	}
	// Many lines of one file: the time limit is looked at in between.
	for from := 0; from < len(possible) && ctx.Err() == nil; from += batch {
		part := possible[from:min(from+batch, len(possible))]
		for i, text := range secretclass.HideLinesAt(file, lines, part) {
			if text = cutBytes(text, MaxTextLine); p.re.MatchString(text) {
				at, texts = append(at, part[i]), append(texts, text)
			}
		}
	}
	return at, texts
}

// longLines counts the lines longer than MaxTextLine.
func longLines(data []byte) int {
	n := 0
	for len(data) > MaxTextLine {
		k := bytes.LastIndexByte(data[:MaxTextLine+1], '\n')
		if k >= 0 {
			data = data[k+1:]
			continue
		}
		n++
		if k = bytes.IndexByte(data, '\n'); k < 0 {
			break
		}
		data = data[k+1:]
	}
	return n
}

// normalized is a file's text with every line end as LF, the form lines,
// spans and content hashes are measured on.
func normalized(data []byte) []byte {
	if bytes.IndexByte(data, '\r') < 0 {
		return data
	}
	return bytes.ReplaceAll(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), []byte("\r"), []byte("\n"))
}

// prose finds documents written for readers, wherever they are.
var prose = regexp.MustCompile(`(?i)\.(?:md|mdx|markdown|rst|adoc)$`)

// textFilter returns the filter of TextQuery.Path.
func textFilter(p string) (func(file string) bool, error) {
	p = strings.TrimPrefix(p, "./")
	if p == "" || p == "." {
		return func(string) bool { return true }, nil
	}
	if strings.HasPrefix(p, "/") || strings.Contains(p, "\\") {
		return nil, patternError("path must be relative to the repository and use forward slashes, not %q", p)
	}
	if !strings.ContainsAny(p, "*?[") {
		p = strings.TrimSuffix(p, "/")
		return func(file string) bool { return file == p || strings.HasPrefix(file, p+"/") }, nil
	}
	rules, err := testscope.Compile([]string{p}, nil)
	if err != nil {
		return nil, patternError("%q is not a path pattern: use *, ?, [..] and ** as in web/**/*.ts", p)
	}
	return func(file string) bool { in, _ := rules.Match(file); return in }, nil
}

// fileMatches are the matches of one file.
type fileMatches struct {
	file, category, hash string
	lines                []int
}

// SearchText runs q over the indexed files of one repository: root is its
// checkout, s its store.
func SearchText(ctx context.Context, root, repository string, s store.Store, q TextQuery) (TextAnswer, error) {
	started := time.Now()
	pattern, err := compileText(q)
	if err != nil {
		return TextAnswer{}, err
	}
	h := &apiHandler{opt: Options{Root: root, Repository: repository, Store: s}}
	return searchText(ctx, h, pattern, q, started, nil)
}

// searchText is SearchText for a compiled pattern. finish, when set, reads
// what else an answer needs inside the same consistency check.
func searchText(ctx context.Context, h *apiHandler, pattern textPattern, q TextQuery, started time.Time, finish func(rd *reader, runs []store.Run, hashes map[string]string, out TextAnswer) error) (TextAnswer, error) {
	root := h.opt.Root
	keep, err := textFilter(q.Path)
	if err != nil {
		return TextAnswer{}, err
	}
	scope := q.Scope
	if scope == "" {
		scope = TextProduction
	}
	body, err := h.consistent(ctx, func(ctx context.Context, rd *reader, runs []store.Run) (any, error) {
		hashes, err := rd.fileHashes()
		if err != nil {
			return nil, err
		}
		var files []string
		for f := range hashes {
			if keep(f) && contract.ValidPath(f, false) {
				files = append(files, f)
			}
		}
		sort.Slice(files, func(i, j int) bool {
			if q.DotFoldersLast {
				if a, b := inDotFolder(files[i]), inDotFolder(files[j]); a != b {
					return b
				}
			}
			return files[i] < files[j]
		})
		budget := q.Budget
		if budget == 0 {
			budget = TextSearchBudget
		}
		limited, cancel := context.WithDeadline(ctx, started.Add(budget))
		defer cancel()
		out, found, err := scanText(limited, root, files, pattern)
		if err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := categorize(rd, root, found); err != nil {
			return nil, err
		}
		kept := found[:0]
		for _, f := range found {
			c := out.ByCategory[f.category]
			c.Lines, c.Files = c.Lines+len(f.lines), c.Files+1
			out.ByCategory[f.category] = c
			if scope == TextAll || scope == f.category {
				out.Total.Lines, out.Total.Files = out.Total.Lines+len(f.lines), out.Total.Files+1
				kept = append(kept, f)
			}
		}
		if out.Groups, err = textGroups(rd, root, hashes, kept, pattern, q); err == nil && finish != nil {
			err = finish(rd, runs, hashes, out)
		}
		return out, err
	})
	if err != nil {
		return TextAnswer{}, err
	}
	out := body.(TextAnswer)
	out.Elapsed = time.Since(started)
	return out, nil
}

// inDotFolder reports whether a folder of a file's path starts with a dot.
func inDotFolder(file string) bool {
	folder := path.Dir(file)
	return folder != "." && (folder[0] == '.' || strings.Contains(folder, "/."))
}

// scanText searches files side by side. A file the time did not reach is
// counted, never reported as without a match.
func scanText(ctx context.Context, root string, files []string, pattern textPattern) (TextAnswer, []fileMatches, error) {
	out := TextAnswer{ByCategory: map[string]TextCount{}, PathFiles: len(files)}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return out, nil, fmt.Errorf("opening the repository folder: %w", err)
	}
	defer dir.Close()
	const (
		notReached = iota
		searched
		unreadable
	)
	type result struct {
		state, long int
		matches     fileMatches
	}
	results := make([]result, len(files))
	var next atomic.Int64
	var wg sync.WaitGroup
	for range max(2, runtime.GOMAXPROCS(0)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := int(next.Add(1)) - 1
				if i >= len(files) || ctx.Err() != nil {
					return
				}
				r := readBelow(dir, files[i])
				if r.state != "" {
					results[i].state = unreadable
					continue
				}
				data := normalized(r.data)
				lines, _ := pattern.find(ctx, files[i], data)
				if ctx.Err() != nil {
					return
				}
				results[i].state, results[i].long = searched, longLines(data)
				if len(lines) > 0 {
					m := fileMatches{file: files[i], lines: lines, hash: contract.ContentHash(data)}
					if generated.Text(files[i], data) {
						m.category = TextGenerated
					}
					results[i].matches = m
				}
			}
		}()
	}
	wg.Wait()
	var found []fileMatches
	for i, r := range results {
		switch r.state {
		case notReached:
			out.NotReached++
		case unreadable:
			out.Unreadable = append(out.Unreadable, files[i])
		default:
			out.Searched++
			out.LongLines += r.long
			if len(r.matches.lines) > 0 {
				found = append(found, r.matches)
			}
		}
	}
	return out, found, nil
}

// categorize sorts the files with matches into production, test and
// documentation by the rules of the other views (testscope); documents
// written for readers count as documentation wherever they are.
func categorize(rd *reader, root string, found []fileMatches) error {
	if len(found) == 0 {
		return nil
	}
	cfg, err := config.Load(root)
	if err != nil {
		return badRequest("reading graphvein.yaml: %v", err)
	}
	var evidence *testscope.DocEvidence
	for i := range found {
		f := &found[i]
		switch {
		case f.category != "":
		case testscope.Classify(f.file, cfg.Tests) == testscope.Test:
			f.category = TextTest
		case prose.MatchString(f.file):
			f.category = TextDocumentation
		case testscope.ClassifyDocs(f.file, cfg.Docs) == testscope.Documentation:
			if evidence == nil {
				var nodes []contract.Node
				for _, kind := range DocEvidenceKinds {
					got, err := rd.nodes(kind)
					if err != nil {
						return err
					}
					nodes = append(nodes, got...)
				}
				e := testscope.DocEvidenceOf(nodes, cfg.Tests)
				evidence = &e
			}
			f.category = TextProduction
			if evidence.Documentation(f.file, nil, cfg.Docs) {
				f.category = TextDocumentation
			}
		default:
			f.category = TextProduction
		}
	}
	return nil
}

// DocEvidenceKinds are the stored node kinds row DS-P of the documentation
// scope reads.
var DocEvidenceKinds = []string{"compose_identity", "image_build", "service_listener", "route"}

// textGroups builds the page of matches q asks for: each line with its
// masked text and the stored node around it.
func textGroups(rd *reader, root string, hashes map[string]string, found []fileMatches, pattern textPattern, q TextQuery) ([]TextGroup, error) {
	skip, left := q.Offset, q.Limit
	var out []TextGroup
	var dir *os.Root
	for _, f := range found {
		if left <= 0 {
			break
		}
		if skip >= len(f.lines) {
			skip -= len(f.lines)
			continue
		}
		page := f.lines[skip:min(len(f.lines), skip+left)]
		skip, left = 0, left-len(page)
		if dir == nil {
			var err error
			if dir, err = os.OpenRoot(root); err != nil {
				return nil, fmt.Errorf("opening the repository folder: %w", err)
			}
			defer dir.Close()
		}
		r := readBelow(dir, f.file)
		data := normalized(r.data)
		if r.state != "" || contract.ContentHash(data) != f.hash {
			return nil, ErrTextChanged
		}
		nodes, err := rd.s.Nodes(rd.ctx, rd.repo, store.Query{File: f.file})
		if err != nil {
			return nil, fmt.Errorf("reading the nodes of %s: %w", f.file, err)
		}
		state := "unchanged"
		var changed *sourceText
		if f.hash != hashes[f.file] {
			state = "changed"
			t := newSourceText(data)
			changed = &t
		}
		fileID := ""
		for _, n := range nodes {
			if n.Kind == "file" {
				fileID = n.Identity
			}
		}
		lines := textLines(data)
		texts := secretclass.HideLinesAt(f.file, lines, page)
		for i, line := range page {
			n := textNode(nodes, line, changed)
			masked := cutBytes(texts[i], MaxTextLine)
			m := TextMatch{Line: line}
			at := 0
			m.Text, m.Ranges, at = shownText(masked, pattern.re)
			if own := lines[line-1]; at <= len(own) && own[:at] == masked[:at] {
				m.Column = at
				if line == 1 && strings.HasPrefix(string(data[:min(len(data), len(bom))]), bom) {
					m.Column += len(bom)
				}
			}
			if q.Context > 0 {
				m.Before = around(f.file, lines, max(1, line-q.Context), line-1)
				m.After = around(f.file, lines, line+1, min(len(lines), line+q.Context))
			}
			if k := len(out) - 1; k >= 0 && out[k].File == f.file && sameNode(out[k].Node, n) {
				out[k].Matches = append(out[k].Matches, m)
				continue
			}
			g := TextGroup{File: f.file, Node: n, Category: f.category, FileState: state, FileID: fileID, FileLines: len(f.lines), Matches: []TextMatch{m}}
			g.TestCode = n != nil && n.Attributes["scope"] == "test" && f.category == TextProduction
			out = append(out, g)
		}
	}
	return out, nil
}

func sameNode(a, b *contract.Node) bool {
	return a == nil && b == nil || a != nil && b != nil && a.Identity == b.Identity
}

// around are the masked lines from to to, each cut like a match.
func around(file string, lines []string, from, to int) []string {
	var at []int
	for i := from; i <= to; i++ {
		at = append(at, i)
	}
	out := secretclass.HideLinesAt(file, lines, at)
	for i, l := range out {
		if r := []rune(cutBytes(l, MaxTextLine)); len(r) > maxShownLine {
			out[i] = string(r[:maxShownLine]) + "…"
		}
	}
	return out
}

// shownText is a matching line without its indentation, cut around the first
// match when it is longer than maxShownLine, with the matched parts of what
// is shown (TextMatch.Ranges) and the byte column of the first in line.
func shownText(line string, re *regexp.Regexp) (string, [][2]int, int) {
	matches := matchedParts(line, re)
	first := 0
	if len(matches) > 0 {
		first = matches[0][0]
	}
	text := strings.TrimSpace(line)
	// from and to bound the shown part, in bytes of line.
	from := strings.Index(line, text)
	to := from + len(text)
	before, after := "", ""
	if r := []rune(text); len(r) > maxShownLine {
		// A third of the room stands before the match.
		start := max(0, utf8.RuneCountInString(line[from:max(from, min(first, to))])-maxShownLine/3)
		start = min(start, len(r)-maxShownLine)
		if start > 0 {
			before = "…"
		}
		if start+maxShownLine < len(r) {
			after = "…"
		}
		from += len(string(r[:start]))
		to = from + len(string(r[start:start+maxShownLine]))
	}
	ranges := [][2]int{}
	for _, m := range matches {
		a, b := max(m[0], from), min(m[1], to)
		if a < b {
			start := utf16Len(before) + utf16Len(line[from:a])
			ranges = append(ranges, [2]int{start, start + utf16Len(line[a:b])})
		}
	}
	return before + line[from:to] + after, ranges, first
}

// matchedParts are the byte ranges of a line that re matches, without empty
// ones.
func matchedParts(line string, re *regexp.Regexp) [][]int {
	var out [][]int
	for _, m := range re.FindAllStringIndex(line, -1) {
		if m[0] < m[1] {
			out = append(out, m)
		}
	}
	return out
}

// textNodeRank orders the node kinds a match can stand in: what runs comes
// before what declares. A kind not listed (a call, an import, a column) is
// no place to go on from.
var textNodeRank = map[string]int{
	"function": 1, "method": 1, "constructor": 1, "macro": 1,
	"route": 2, "cli_command": 2, "mcp_tool": 2, "server_action": 2, "tauri_command": 2, "rpc_procedure": 2, "api_operation": 2, "db_function": 2, "edge_function": 2,
	"class": 3, "interface": 3, "struct": 3, "enum": 3, "trait": 3, "record": 3, "union": 3, "type": 3, "type_alias": 3, "table": 3, "storage_bucket": 3, "constant": 3, "variable": 3,
	"file": 4,
}

// textNode is the stored node around a line: the innermost function or
// route, else the innermost declaration, else the file. In a file that
// changed since the index (changed is its present text) only a node whose
// own text still stands at its place counts.
func textNode(nodes []contract.Node, line int, changed *sourceText) *contract.Node {
	var best *contract.Node
	size := func(n *contract.Node) int { return n.Span.EndLine - n.Span.StartLine }
	group := func(n *contract.Node) int { return max(2, textNodeRank[n.Kind]) }
	for i := range nodes {
		n := &nodes[i]
		rank := textNodeRank[n.Kind]
		if rank == 0 {
			continue
		}
		if n.Kind != "file" {
			if n.Span == nil || line < n.Span.StartLine || line > n.Span.EndLine {
				continue
			}
			if changed != nil && changed.textMatch(*n.Span, n.ContentHash) != "" {
				continue
			}
		}
		if best == nil || group(n) < group(best) {
			best = n
			continue
		}
		if group(n) > group(best) || n.Kind == "file" {
			continue
		}
		if s, b := size(n), size(best); s < b || s == b && (rank < textNodeRank[best.Kind] || rank == textNodeRank[best.Kind] && n.Identity < best.Identity) {
			best = n
		}
	}
	return best
}

// TextPlace reports a node kind a text match may be placed in, the kinds
// that are worth going on from.
func TextPlace(kind string) bool { return textNodeRank[kind] > 0 }

// NodeAtLine is the stored function, route, command or declaration around a
// line of a file as it is now, the file's own node when none is, among nodes
// (the file's stored ones). hash is the file's stored content hash. In a
// file that changed since the index a node counts only while its own text
// still stands at its place; nil when the file cannot be read.
func NodeAtLine(root, file, hash string, nodes []contract.Node, line int) *contract.Node {
	if root == "" || !contract.ValidPath(file, false) {
		return nil
	}
	r := readConfined(root, file)
	if r.state != "" {
		return nil
	}
	data := normalized(r.data)
	if contract.ContentHash(data) == hash {
		return textNode(nodes, line, nil)
	}
	t := newSourceText(data)
	return textNode(nodes, line, &t)
}
