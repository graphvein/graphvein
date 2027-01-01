package pages

import (
	"cmp"
	"hash/fnv"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/secretplaces"
	"github.com/graphvein/graphvein/internal/mentions"
)

// The shares of the documents, in characters.
const (
	readmeShare   = 2500
	documentShare = 1500
	// maxDocumentBytes and maxDocumentFiles bound what is read from disk.
	maxDocumentBytes = 1 << 20
	maxDocumentFiles = 3000
)

// disk reads files of the checkout once, as lines with credentials masked.
type disk struct {
	root  string // "" without a checkout
	lines map[string][]string
}

func newDisk(root string) *disk { return &disk{root: root, lines: map[string][]string{}} }

// read returns the lines of a file, nil when it cannot be read. The root
// keeps a symbolic link from leading out of the repository.
func (d *disk) read(file string) []string {
	if lines, ok := d.lines[file]; ok {
		return lines
	}
	d.lines[file] = nil
	if d.root == "" {
		return nil
	}
	// Opened for each file: a folder held open cannot be renamed on Windows.
	root, err := os.OpenRoot(d.root)
	if err != nil {
		return nil
	}
	defer root.Close()
	name := filepath.FromSlash(file)
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxDocumentBytes {
		return nil
	}
	data, err := root.ReadFile(name)
	if err != nil || !utf8.Valid(data) {
		return nil
	}
	text := strings.TrimPrefix(strings.ReplaceAll(strings.ReplaceAll(string(data), "\r\n", "\n"), "\r", "\n"), "\ufeff")
	lines := strings.Split(text, "\n")
	d.lines[file] = secretplaces.HideLines(file, lines, 1, len(lines))
	return d.lines[file]
}

var documentEndings = map[string]bool{".md": true, ".markdown": true, ".mdx": true, ".rst": true, ".adoc": true, ".asciidoc": true, ".txt": true}

var (
	readme = regexp.MustCompile(`(?i)^readme(?:\.[a-z]+)?$`)
	// forAgents are files with instructions for agents: they tell a model
	// what to do and do not describe the repository to a reader.
	forAgents = regexp.MustCompile(`(?i)^(?:agents?|claude|gemini|copilot|codex|cursor|skills?|llms(?:-full)?)(?:[-_.](?:local|instructions|override|rules))*\.(?:md|mdx|txt|markdown)$|instructions\.md$|\.prompt\.md$`)
	leftOut   = regexp.MustCompile(`(?i)^(?:change-?_?log|changes|history|news|releases?(?:[-_ ]?notes)?|licen[cs]es?|copying|notice|third[-_]?party.*|authors|contributors)(?:[-_.].*)?$`)
	// toolLists are text files that tools read.
	toolLists = regexp.MustCompile(`(?i)^(?:requirements|constraints|robots|humans|cmakelists).*\.txt$`)
	template  = regexp.MustCompile(`(?i)(?:^|[-_./])templates?(?:$|[-_./])`)
	madeFile  = regexp.MustCompile(`(?i)(?:\.gen(?:erated)?\.|[._-]generated\.|\.pb\.|\.g\.dart$|\.min\.|^generated/|/generated/|/gen/|^gen/)`)
	madeText  = regexp.MustCompile(`(?i)\b(?:auto-?generated|generated (?:by|from|file)|do not edit)\b`)
	asideDirs = map[string]bool{
		"example": true, "examples": true, "sample": true, "samples": true, "demo": true, "demos": true, "fixture": true, "fixtures": true, "__fixtures__": true,
		"vendor": true, "vendored": true, "third_party": true, "third-party": true, "thirdparty": true, "node_modules": true,
		"e2e": true,
	}
)

func generated(file string) bool { return madeFile.MatchString(file) }

// isDocument says whether a file may stand in the package (T165 overview
// page, "Documents", point 3).
func (f *facts) isDocument(file string) bool {
	dir, base := path.Split(file)
	ext := path.Ext(base)
	if !documentEndings[strings.ToLower(ext)] && !(ext == "" && readme.MatchString(base)) {
		return false
	}
	if forAgents.MatchString(base) || toolLists.MatchString(base) || leftOut.MatchString(strings.TrimSuffix(base, ext)) || template.MatchString(file) || generated(file) || f.test(file) {
		return false
	}
	for _, s := range strings.Split(strings.TrimSuffix(dir, "/"), "/") {
		low := strings.ToLower(s)
		// Hidden folders hold settings and rules of tools.
		if strings.HasPrefix(s, ".") || asideDirs[low] || mentions.Translated(s) {
			return false
		}
	}
	stem := strings.TrimSuffix(base, ext)
	for _, sep := range []string{".", "_", "-"} {
		if i := strings.LastIndex(stem, sep); i > 0 && mentions.Translated(stem[i+1:]) {
			return false
		}
		// README.zh-CN.md: the language itself holds the separator.
		if i := strings.Index(stem, sep); i > 0 && mentions.Translated(stem[i+1:]) {
			return false
		}
	}
	return true
}

// documents picks the excerpts: the README nearest the root, then the
// documents that mention the most different places of shown. total counts all
// of these.
func (f *facts) documents(shown []*Place) (excerpts []Place, total int) {
	var files []string
	for _, file := range f.files {
		if f.isDocument(file.Path) {
			files = append(files, file.Path)
		}
	}
	slices.SortFunc(files, func(a, b string) int {
		return cmp.Or(cmp.Compare(strings.Count(a, "/"), strings.Count(b, "/")), cmp.Compare(a, b))
	})
	if len(files) > maxDocumentFiles {
		files = files[:maxDocumentFiles]
	}
	var out []Place
	first := ""
	for _, file := range files {
		if readme.MatchString(path.Base(file)) {
			if p := f.excerpt(file, 0, readmeShare); p != nil {
				out, first = append(out, *p), file
				break
			}
		}
	}
	names := mentions.New(f.names(shown))
	type hit struct {
		file   string
		places int
		line   int
	}
	var ranked []hit
	for _, file := range files {
		lines := f.disk.read(file)
		if file == first || lines == nil || madeText.MatchString(strings.Join(lines[:min(5, len(lines))], "\n")) {
			continue
		}
		blank := mentions.Blank(slices.Clone(lines), strings.HasPrefix(strings.ToLower(path.Ext(file)), ".a"))
		different, line := map[string]bool{}, 0
		found, _ := names.Find(file, blank, nil)
		for _, m := range found {
			for _, t := range m.Targets {
				if !different[t] {
					different[t] = true
					line = cmp.Or(line, m.Line)
				}
			}
		}
		if len(different) > 0 {
			ranked = append(ranked, hit{file, len(different), line})
		}
	}
	slices.SortStableFunc(ranked, func(a, b hit) int { return cmp.Compare(b.places, a.places) })
	total = len(out) + len(ranked)
	for _, r := range ranked {
		if len(out) == maxDocuments {
			break
		}
		if p := f.excerpt(r.file, r.line, documentShare); p != nil {
			out = append(out, *p)
		}
	}
	return out, total
}

// names are the shown places as the mentions know them. A name counts for a
// place only where it is the only one in the whole index, so the names of the
// places not shown go in too; their mentions lead to nothing.
func (f *facts) names(shown []*Place) mentions.Input {
	var in mentions.Input
	files, ids := map[string]bool{}, map[string]bool{}
	for _, p := range shown {
		if p.File != "" {
			files[p.File] = true
		}
		for _, a := range p.Anchors {
			ids[a.Identity] = true
		}
		if p.Kind == KindRoute && p.Word == "" && len(p.Anchors) > 0 {
			method, route, _ := strings.Cut(p.Name, " ")
			if strings.HasPrefix(route, "/") {
				in.Routes = append(in.Routes, mentions.Route{Identity: p.Anchors[0].Identity, Method: method, Path: route})
			}
		}
		if p.Kind == KindPart && strings.HasPrefix(p.Key, "part:") && len(p.Anchors) > 0 {
			in.Services = append(in.Services, mentions.Service{Identity: p.Anchors[0].Identity, Name: p.Name, Folder: strings.TrimPrefix(p.Key, "part:")})
		}
	}
	for file := range files {
		in.Files = append(in.Files, file)
	}
	slices.Sort(in.Files)
	tables, symbols := map[string][]contract.Node{}, map[string][]contract.Node{}
	for _, n := range f.nodes {
		if n.Kind == "table" {
			tables[n.Name] = append(tables[n.Name], n)
			continue
		}
		symbols[n.Name] = append(symbols[n.Name], n)
		if n.QualifiedName != "" && n.QualifiedName != n.Name {
			symbols[n.QualifiedName] = append(symbols[n.QualifiedName], n)
		}
	}
	only := func(by map[string][]contract.Node) []mentions.Named {
		var out []mentions.Named
		for name, list := range by {
			if len(list) == 1 && ids[list[0].Identity] {
				out = append(out, mentions.Named{Identity: list[0].Identity, Names: []string{name}})
			}
		}
		return out
	}
	in.Tables, in.Symbols = only(tables), only(symbols)
	return in
}

// block is a run of lines that is never cut: a paragraph or a block of code.
// Lines are counted from 1, both ends included.
type block struct {
	from, to int
	shown    []string // without what only decorates the page
	heading  bool
	contents bool // a table of contents
}

var (
	fenceLine = regexp.MustCompile("^\\s*(`{3,}|~{3,})")
	decorated = regexp.MustCompile(`^(?:\s|\[?!\[[^\]]*\](?:\([^)]*\)|\[[^\]]*\])(?:\]\([^)]*\)|\]\[[^\]]*\])?|</?[a-zA-Z][^<>]*>|<!--.*?-->|&nbsp;|\|)+$`)
	tag       = regexp.MustCompile(`</?[a-zA-Z][^<>]*>`)
	heading   = regexp.MustCompile(`^(?:#{1,6}\s|={1,6}\s)`)
	underline = regexp.MustCompile(`^\s*(?:=+|-+|~+)\s*$`)
	toItself  = regexp.MustCompile(`^\s*(?:[-*+]|\d+\.)\s+\[[^\]]*\]\(#[^)]*\)\s*$`)
	refTarget = regexp.MustCompile(`^\s*\[[^\]]+\]:\s*\S+`)
)

// blocks splits a document at its empty lines. Front matter, badges, pictures
// and tables of contents are not shown.
func blocks(lines []string) []block {
	var out []block
	i := 0
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		for k := 1; k < len(lines); k++ {
			if strings.TrimSpace(lines[k]) == "---" {
				i = k + 1
				break
			}
		}
	}
	mark, comment := "", false
	var b *block
	end := func() {
		if b != nil && len(b.shown) > 0 {
			out = append(out, *b)
		}
		b = nil
	}
	for ; i < len(lines); i++ {
		t := lines[i]
		if mark == "" && !comment && strings.TrimSpace(t) == "" {
			end()
			continue
		}
		if b == nil {
			b = &block{from: i + 1, contents: true}
		}
		b.to = i + 1
		if m := fenceLine.FindStringSubmatch(t); m != nil && !comment {
			switch {
			case mark == "":
				mark = m[1]
			case strings.HasPrefix(m[1], mark):
				mark = ""
			}
			b.shown, b.contents = append(b.shown, t), false
			continue
		}
		if mark == "" {
			if comment || strings.HasPrefix(strings.TrimSpace(t), "<!--") {
				comment = !strings.Contains(t, "-->")
				continue
			}
			if decorated.MatchString(t) || refTarget.MatchString(t) {
				continue
			}
			if strings.HasPrefix(strings.TrimSpace(t), "<") {
				if t = strings.TrimSpace(tag.ReplaceAllString(t, "")); t == "" {
					continue
				}
			}
		}
		b.contents = b.contents && toItself.MatchString(t)
		if len(b.shown) == 0 {
			b.from = i + 1 // what is not shown before the text is no part of it
		}
		b.shown = append(b.shown, t)
	}
	end()
	for i := range out {
		s := out[i].shown
		out[i].heading = len(s) == 1 && heading.MatchString(s[0]) || len(s) == 2 && underline.MatchString(s[1])
	}
	return out
}

var (
	setUp    = regexp.MustCompile(`(?i)^(?:how to )?(?:install|getting started|set[- ]?up|quick ?start|start$|run(?:ning)?\b|build(?:ing)?\b|develop(?:ment|ing)|test(?:s|ing)?\b|contribut|version(?:s|ing)|licen[cs]e|sponsors?|prerequisites|requirements$)`)
	headText = regexp.MustCompile(`^[#=\s]+|[*_` + "`" + `]`)
)

// withoutSetUp leaves out the sections of a README that say how to install,
// build or test, as long as another paragraph stays.
func withoutSetUp(list []block) []block {
	var out []block
	level, text := 0, false // of the heading whose section is left out
	for _, b := range list {
		if b.heading {
			at := len(b.shown[0]) - len(strings.TrimLeft(b.shown[0], "#="))
			if at == 0 {
				at = 2
				if len(b.shown) > 1 && strings.HasPrefix(strings.TrimSpace(b.shown[1]), "=") {
					at = 1
				}
			}
			if level > 0 && at <= level {
				level = 0
			}
			if level == 0 && at > 1 && setUp.MatchString(strings.TrimSpace(headText.ReplaceAllString(b.shown[0], ""))) {
				level = at
			}
		}
		if level == 0 {
			out = append(out, b)
			text = text || !b.heading && !b.contents
		}
	}
	if !text {
		return list
	}
	return out
}

// excerpt cuts whole paragraphs from a document: from the first one that says
// something, or from the one that holds line, with the heading above it. nil
// when nothing remains or the lines stand in the document more than once.
func (f *facts) excerpt(file string, line, share int) *Place {
	lines := f.disk.read(file)
	list := blocks(lines)
	if line == 0 {
		list = withoutSetUp(list)
	}
	start := slices.IndexFunc(list, func(b block) bool {
		if line > 0 {
			return b.to >= line
		}
		return !b.heading && !b.contents
	})
	if start < 0 {
		return nil
	}
	from := start
	if start > 0 && list[start-1].heading && line > 0 {
		from--
	}
	// taken are the blocks as they are shown; a heading is kept only with
	// text below it.
	type part struct {
		text    string
		to      int
		heading bool
	}
	var taken []part
	size := 0
	for i := from; i < len(list); i++ {
		b := list[i]
		if b.to-list[from].from >= maxSpan {
			break
		}
		if b.contents {
			continue
		}
		text := make([]string, len(b.shown))
		for k, t := range b.shown {
			text[k] = strings.TrimRight(visible(t), " ")
		}
		p := part{strings.Join(text, "\n"), b.to, b.heading}
		if n := utf8.RuneCountInString(p.text) + 2; size+n <= share {
			taken, size = append(taken, p), size+n
			continue
		}
		if i == start {
			// The first paragraph alone is longer than the share.
			p.text = sentences(p.text, share-size)
			taken = append(taken, p)
		}
		break
	}
	for len(taken) > 0 && (taken[len(taken)-1].heading || taken[len(taken)-1].text == "") {
		taken = taken[:len(taken)-1]
	}
	if len(taken) == 0 {
		return nil
	}
	to := taken[len(taken)-1].to
	shown := make([]string, len(taken))
	for i, p := range taken {
		shown[i] = p.text
	}
	if to < list[start].from {
		return nil
	}
	first := list[from].from
	run := lines[first-1 : to]
	e := Excerpt{Lines: len(run), Hash: hashLines(run), Roll: rollLines(run), Text: strings.Join(shown, "\n\n")}
	if _, times := findLines(lines, e); times != 1 {
		return nil
	}
	return &Place{Kind: KindDocument, Key: "document:" + file, Name: file, File: file, Line: first,
		Excerpt: &e}
}

// sentences cuts a text after the last full sentence within limit characters;
// a text without one is cut at a word.
func sentences(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	if limit <= 0 {
		return ""
	}
	cut := string(r[:limit])
	best := 0
	for i := 0; i+1 < len(cut); i++ {
		if strings.IndexByte(".!?", cut[i]) >= 0 && (cut[i+1] == ' ' || cut[i+1] == '\n') {
			best = i + 1
		}
	}
	if best == 0 {
		best = max(strings.LastIndexAny(cut, " \n"), 0)
	}
	return strings.TrimSpace(cut[:best])
}

func hashLines(lines []string) string { return contract.ContentHash([]byte(strings.Join(lines, "\n"))) }

// maxSpan is the most lines of a document an excerpt goes over, the ones that
// are not shown included.
const maxSpan = 400

const rollBase = 1099511628211

// rollLines is a sum over a run of lines that findLines moves along a
// document without reading a line twice.
func rollLines(lines []string) uint64 {
	var sum uint64
	for _, l := range lines {
		sum = sum*rollBase + lineSum(l)
	}
	return sum
}

func lineSum(l string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(l))
	return h.Sum64()
}

// findLines counts where the lines of an excerpt stand in a document, up to
// two places, and gives the first line of the first.
func findLines(lines []string, e Excerpt) (line, times int) {
	n := e.Lines
	if n < 1 || n > maxSpan || n > len(lines) {
		return 0, 0
	}
	first := uint64(1)
	for range n - 1 {
		first *= rollBase
	}
	sums := make([]uint64, len(lines))
	for i, l := range lines {
		sums[i] = lineSum(l)
	}
	sum := rollLines(lines[:n])
	for i := 0; ; i++ {
		if sum == e.Roll && hashLines(lines[i:i+n]) == e.Hash {
			if times++; times == 2 {
				return line, times
			}
			line = i + 1
		}
		if i+n == len(lines) {
			return line, times
		}
		sum = (sum-sums[i]*first)*rollBase + sums[i+n]
	}
}

var (
	commentLine = regexp.MustCompile(`^\s*(?://[/!]?|#+!?|/\*\*?|\*(?:$|[^/])|--|"""|''')\s?(.*?)(?:\*/|"""|''')?\s*$`)
	directive   = regexp.MustCompile(`(?i)^(?:!|\s*$)|copyright|licen[cs]e|spdx|eslint|prettier|@ts-|ts-(?:ignore|expect|nocheck)|noqa|nolint|pylint|coding[:=]|go:|\+build|type: ignore|region\b|@param|@returns?|^[-=*#\s]+$|<reference|^swagger:`)
)

// note is the first sentence of the comment above a function, or below its
// head in Python, and else of the comment the file begins with. It is what
// the authors say about the code, so it is quoted like a document.
func (f *facts) note(p Place) (text string, ofFile bool) {
	lines := f.disk.read(p.File)
	if lines == nil || p.Line < 1 || p.Line > len(lines) || generated(p.File) {
		return "", false
	}
	from := p.Line - 1
	for from > 0 && commentLine.MatchString(lines[from-1]) {
		from--
	}
	if s := sentence(lines[from : p.Line-1]); s != "" {
		return s, false
	}
	if strings.HasSuffix(p.File, ".py") {
		for i := p.Line - 1; i+1 < min(p.Line+8, len(lines)); i++ {
			if strings.HasSuffix(strings.TrimSpace(lines[i]), ":") {
				if strings.Contains(lines[i+1], `"""`) {
					return sentence(lines[i+1 : i+2]), false
				}
				break
			}
		}
	}
	from = 0
	for from < len(lines) && strings.TrimSpace(lines[from]) == "" {
		from++
	}
	to := from
	for to < len(lines) && commentLine.MatchString(lines[to]) {
		to++
	}
	text = sentence(lines[from:to])
	return text, text != ""
}

// sentence joins comment lines up to the end of the first sentence.
func sentence(lines []string) string {
	var out []string
	for _, l := range lines {
		m := commentLine.FindStringSubmatch(l)
		if m == nil || strings.TrimSpace(m[1]) == "" && len(out) > 0 || directive.MatchString(m[1]) {
			if len(out) > 0 {
				break
			}
			continue
		}
		t, _, marked := strings.Cut(strings.TrimSpace(m[1]), "swagger:")
		if t = strings.TrimSpace(t); marked {
			out = append(out, t)
			break
		}
		if i := strings.Index(t, ". "); i > 0 {
			out = append(out, t[:i+1])
			break
		}
		if out = append(out, t); strings.HasSuffix(t, ".") {
			break
		}
	}
	return field(strings.Join(out, " "))
}
