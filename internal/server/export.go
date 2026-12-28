package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/graphvein/graphvein/internal/export"
	"github.com/graphvein/graphvein/internal/secretclass"
	"github.com/graphvein/graphvein/internal/store"
)

// This file makes the files a user hands on (ADR 0143,
// docs/contract/claims/export.md): POST /api/v0/export and `graphvein export`
// write the same bytes. The reader of a file has neither Graphvein nor the
// repository, so every file starts with a sheet that explains it, and no cell
// holds a value of a secret, a folder of the computer or an editor link.

const exportPath = "/api/v0/export"

// ExportWorkbooks are the names of the files that can be made, in the order
// the command's help lists them.
var ExportWorkbooks = []string{"security", "routes", "tables", "decisions", "links"}

// exportBooks makes the sheets of each workbook.
var exportBooks = map[string]struct {
	title string
	make  func(b *bookBuilder) error
}{
	"security":  {"Security", (*bookBuilder).security},
	"routes":    {"Routes and their callers", (*bookBuilder).routes},
	"tables":    {"Database tables", (*bookBuilder).tables},
	"decisions": {"Decision records", (*bookBuilder).decisions},
	"links":     {"Links between the parts of the project", (*bookBuilder).links},
}

// ExportRequest says what a file holds.
type ExportRequest struct {
	Workbook string `json:"workbook"`
	// Format is xlsx, csv or json, and for the server also preview.
	Format string `json:"format"`
	// Sheet asks for one sheet as a CSV file without a zip around it.
	Sheet string `json:"sheet,omitempty"`
	// Rows are the rows a view shows, by sheet and key; nil for all. A sheet it
	// does not name is left out, unless it lists what belongs to rows of
	// another sheet.
	Rows map[string][]string `json:"rows,omitempty"`
	// Tests and Docs add what stands in tests and in documentation examples.
	Tests bool `json:"tests,omitempty"`
	Docs  bool `json:"docs,omitempty"`
}

// ExportFile is a file as it is saved.
type ExportFile struct {
	Name string
	Type string
	Data []byte
	// Note is what a user reads before the file is saved, "" when there is
	// nothing to say.
	Note string
}

const formatPreview = "preview"

// maxExportBody bounds a request: the keys of every row of a large project.
const maxExportBody = 16 << 20

// previewRows is the number of rows of each sheet a preview shows.
const previewRows = 7

type exportPreview struct {
	APIVersion int    `json:"api_version"`
	Workbook   string `json:"workbook"`
	Title      string `json:"title"`
	Note       string `json:"note"`
	// Names are the names of the file by format.
	Names  map[export.Format]string `json:"names"`
	Sheets []exportSheet            `json:"sheets"`
}

type exportSheet struct {
	Key     string         `json:"key"`
	Title   string         `json:"title"`
	Columns []exportColumn `json:"columns"`
	Total   int            `json:"total"`
	// Rows are the first rows, every cell as text.
	Rows [][]string `json:"rows"`
}

type exportColumn struct {
	Key   string `json:"key"`
	Title string `json:"title"`
}

// Export makes one file for the command line. repository names a member when
// opt serves a project.
func Export(ctx context.Context, opt Options, repository string, req ExportRequest) (ExportFile, error) {
	if opt.Project != nil {
		member, ok := newProjectState(opt).members[repository]
		if !ok {
			return ExportFile{}, fmt.Errorf("repository %q is not a member of project %s", repository, opt.Project.current().Name)
		}
		opt = member
	}
	if err := req.check(false); err != nil {
		return ExportFile{}, err
	}
	b, err := buildExport(ctx, opt, req)
	if err != nil {
		return ExportFile{}, err
	}
	return b.file()
}

func (r ExportRequest) check(server bool) error {
	if _, ok := exportBooks[r.Workbook]; !ok {
		return badRequest("workbook must be one of %s, not %q", strings.Join(ExportWorkbooks, ", "), r.Workbook)
	}
	if server && r.Format == formatPreview {
		return nil
	}
	f, err := export.ParseFormat(r.Format)
	if err != nil {
		return badRequest("%v", err)
	}
	if r.Sheet != "" && f != export.CSV {
		return badRequest("one sheet alone is a CSV file; leave sheet out for %s", f)
	}
	return nil
}

type exportHandler struct{ opt Options }

func (h exportHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	req, err := readExportRequest(w, r)
	if err != nil {
		answer(w, r, h.opt, nil, err)
		return
	}
	b, err := buildExport(r.Context(), h.opt, req)
	if err != nil {
		answer(w, r, h.opt, nil, err)
		return
	}
	if req.Format == formatPreview {
		body, err := b.preview()
		answer(w, r, h.opt, body, err)
		return
	}
	file, err := b.file()
	if err != nil {
		answer(w, r, h.opt, nil, err)
		return
	}
	w.Header().Set("Content-Type", file.Type)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": file.Name}))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(file.Data)
}

func readExportRequest(w http.ResponseWriter, r *http.Request) (ExportRequest, error) {
	var req ExportRequest
	if r.Method != http.MethodPost {
		return req, &apiError{http.StatusMethodNotAllowed, "method_not_allowed", "POST " + exportPath + " makes a file"}
	}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		return req, &apiError{http.StatusUnsupportedMediaType, "unsupported_media_type", "POST " + exportPath + " needs Content-Type: application/json"}
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxExportBody))
	if err != nil {
		return req, &apiError{http.StatusRequestEntityTooLarge, "too_large", "an export request is at most 16 MiB"}
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.Decode(&struct{}{}) != io.EOF {
		return req, badRequest("invalid body: one JSON object with workbook and format expected")
	}
	return req, req.check(true)
}

// bookBuilder collects the sheets of one workbook and what its first sheet
// says about them.
type bookBuilder struct {
	ctx  context.Context
	h    *apiHandler
	rd   *reader
	runs []store.Run
	last *lastRun
	req  ExportRequest

	sheets []export.Sheet
	// about are the sentences on each sheet, in the order of sheets.
	about []string
	// values explain the words a column uses, notRead what is missing, with
	// the number of places when it is known.
	values, notRead []aboutRow
	// noProof is what an absence in this file does not say.
	noProof string
	assumed sharedTexts
	note    string
}

type aboutRow struct {
	part, name, text string
	rows             any
}

// sharedTexts gives each text that several rows rest on a short id and counts
// the rows.
type sharedTexts struct {
	order []string
	id    map[string]string
	rows  map[string]int
}

// of is the cell of one row: the ids of its texts.
func (s *sharedTexts) of(texts []string) string {
	if s.id == nil {
		s.id, s.rows = map[string]string{}, map[string]int{}
	}
	var ids []string
	for _, t := range texts {
		if t = sentence(t); t == "" || slices.Contains(ids, s.id[t]) {
			continue
		}
		if s.id[t] == "" {
			s.order = append(s.order, t)
			s.id[t] = fmt.Sprintf("A%d", len(s.order))
		}
		s.rows[t]++
		ids = append(ids, s.id[t])
	}
	return strings.Join(ids, ", ")
}

// sentence starts a text with a capital letter and ends it with a full stop.
func sentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if s[0] >= 'a' && s[0] <= 'z' {
		if word, _, _ := strings.Cut(s, " "); strings.IndexFunc(word, func(r rune) bool { return r < 'a' || r > 'z' }) < 0 {
			s = strings.ToUpper(s[:1]) + s[1:]
		}
	}
	if !strings.HasSuffix(s, ".") && !strings.HasSuffix(s, "?") && !strings.HasSuffix(s, "!") {
		s += "."
	}
	return s
}

// buildExport reads everything a workbook needs in one consistent read.
func buildExport(ctx context.Context, opt Options, req ExportRequest) (*bookBuilder, error) {
	h := &apiHandler{opt: opt}
	body, err := h.consistent(ctx, func(ctx context.Context, rd *reader, runs []store.Run) (any, error) {
		b := &bookBuilder{ctx: ctx, h: h, rd: rd, runs: runs, req: req, last: indexOf(runs)}
		if b.last == nil {
			return nil, &apiError{http.StatusConflict, "not_indexed", "repository " + opt.Repository + " is not indexed; run an index, then export"}
		}
		if err := withGitCommit(ctx, rd.s, opt.Repository, runs, b.last); err != nil {
			return nil, err
		}
		if err := exportBooks[req.Workbook].make(b); err != nil {
			return nil, err
		}
		return b, nil
	})
	if err != nil {
		return nil, err
	}
	return body.(*bookBuilder), nil
}

// view runs the read of another endpoint in this one.
func view[T any](b *bookBuilder, compute func(*apiHandler, url.Values) (readFunc, error), q url.Values) (T, error) {
	var none T
	read, err := compute(b.h, q)
	if err != nil {
		return none, err
	}
	body, err := read(b.ctx, b.rd, b.runs)
	if err != nil {
		return none, err
	}
	out, ok := body.(T)
	if !ok {
		return none, fmt.Errorf("the view answers with %T", body)
	}
	return out, nil
}

// scope is the scope of the API views the request asks for.
func (b *bookBuilder) scope() string {
	switch {
	case b.req.Tests:
		return scopeAll
	case b.req.Docs:
		return scopeWithDocumentation
	}
	return scopeProduction
}

// keep says which rows of a sheet the file has; a nil function says that the
// sheet is left out.
func (b *bookBuilder) keep(sheet string) func(key string) bool {
	if b.req.Rows == nil {
		return func(string) bool { return true }
	}
	list, ok := b.req.Rows[sheet]
	if !ok {
		return nil
	}
	set := setOf(list...)
	return func(key string) bool { return set[key] }
}

func (b *bookBuilder) add(s export.Sheet, about string) {
	if s.Rows == nil {
		s.Rows = [][]any{}
	}
	b.sheets = append(b.sheets, s)
	b.about = append(b.about, about)
}

// value explains a word that some row of the file uses.
func (b *bookBuilder) value(used bool, name, text string) {
	if used {
		b.values = append(b.values, aboutRow{"What the words mean", name, text, nil})
	}
}

// uses reports a word in a column of a sheet that was added.
func (b *bookBuilder) uses(sheet, column, word string) bool {
	for _, s := range b.sheets {
		i := slices.IndexFunc(s.Columns, func(c export.Column) bool { return c.Key == column })
		if s.Key == sheet && i >= 0 && slices.ContainsFunc(s.Rows, func(row []any) bool { return row[i] == word }) {
			return true
		}
	}
	return false
}

// missing adds what was not read under a name that says what it is about; a
// count of zero says nothing.
func (b *bookBuilder) missing(name string, n int, one, many, means string) {
	if n == 0 {
		return
	}
	text := one
	if n != 1 {
		text = fmt.Sprintf(many, n)
	}
	b.notRead = append(b.notRead, aboutRow{"What was not read", name, strings.TrimSpace(text + " " + means), n})
}

var aboutColumns = []export.Column{
	{Key: "part", Title: "Part"},
	{Key: "name", Title: "Name"},
	{Key: "text", Title: "Explanation", Wrap: true},
	{Key: "number", Title: "Number", Number: true},
}

// aboutSheet is the first sheet of every file.
func (b *bookBuilder) aboutSheet() export.Sheet {
	out := export.Sheet{Key: "about", Title: "About", Columns: aboutColumns}
	add := func(rows ...aboutRow) {
		for _, r := range rows {
			out.Rows = append(out.Rows, []any{r.part, r.name, r.text, r.rows})
		}
	}
	const file = "This file"
	project := b.h.opt.Repository
	if ps := b.h.opt.project; ps != nil {
		project += " in the project " + ps.project.Name
	}
	at := b.last.FinishedAt
	if t, err := time.Parse(time.RFC3339Nano, at); err == nil {
		at = t.UTC().Format("2006-01-02 15:04") + " UTC"
	}
	commit := b.last.Commit
	if commit == "" {
		commit = "Not recorded."
	}
	add(aboutRow{file, "Project", project, nil},
		aboutRow{file, "Code read at", at, nil},
		aboutRow{file, "Commit", commit, nil},
		aboutRow{file, "Made by", strings.TrimSpace("Graphvein "+b.h.opt.Version) + ". Graphvein reads the source code of a project and lists what it declares. It does not run the code. Files are named by their path in the project.", nil},
		aboutRow{file, "What a missing entry means", b.noProof, nil})
	if b.req.Rows != nil {
		add(aboutRow{file, "Selection", "This file holds only the rows that were chosen when it was made. The project has more.", nil})
	}
	if b.note != "" {
		add(aboutRow{file, "Before you pass it on", b.note, nil})
	}
	for i, s := range b.sheets {
		add(aboutRow{"Sheets", s.Title, b.about[i], len(s.Rows)})
	}
	add(b.values...)
	for _, t := range b.assumed.order {
		add(aboutRow{"Assumptions", b.assumed.id[t], t, b.assumed.rows[t]})
	}
	if len(b.notRead) == 0 {
		add(aboutRow{"What was not read", "All sheets", "Graphvein noted nothing that it could not read for these sheets.", nil})
	}
	add(b.notRead...)
	return out
}

// book is the finished workbook. Every text passes cleanCell here.
func (b *bookBuilder) book() (*export.Book, error) {
	out := &export.Book{Title: b.h.opt.Repository + ": " + exportBooks[b.req.Workbook].title, Created: b.last.FinishedAt, Sheets: append([]export.Sheet{b.aboutSheet()}, b.sheets...)}
	out.Rewrite(cellCleaner(b.h.opt.Root))
	redacted := false
	for _, s := range out.Sheets {
		for _, row := range s.Rows {
			for _, v := range row {
				t, _ := v.(string)
				redacted = redacted || secretclass.HasRedacted(t)
			}
		}
	}
	if redacted {
		about := &out.Sheets[0]
		about.Rows = append(about.Rows, []any{"What was not read", secretclass.Redacted, "Stands where a text of the code may hold a password or token. The text was left out.", nil})
	}
	out.Trim()
	return out, out.Check()
}

func (b *bookBuilder) file() (ExportFile, error) {
	book, err := b.book()
	if err != nil {
		return ExportFile{}, err
	}
	f := export.Format(b.req.Format)
	if b.req.Sheet != "" {
		var keys []string
		for _, s := range book.Sheets {
			if keys = append(keys, s.Key); s.Key == b.req.Sheet {
				data, err := s.WriteCSV()
				return ExportFile{Name: strings.TrimSuffix(export.FileName(b.h.opt.Repository, s.Key, export.CSV), "-csv.zip") + ".csv", Type: "text/csv; charset=utf-8", Data: append([]byte(export.BOM), data...), Note: b.note}, err
			}
		}
		return ExportFile{}, badRequest("sheet must be one of %s, not %q", strings.Join(keys, ", "), b.req.Sheet)
	}
	data, err := book.Write(f)
	if errors.Is(err, export.ErrTooManyRows) {
		return ExportFile{}, &apiError{http.StatusUnprocessableEntity, "too_many_rows", err.Error() + "; save it as CSV or JSON"}
	}
	return ExportFile{Name: export.FileName(b.h.opt.Repository, b.req.Workbook, f), Type: export.ContentType(f), Data: data, Note: b.note}, err
}

func (b *bookBuilder) preview() (exportPreview, error) {
	book, err := b.book()
	if err != nil {
		return exportPreview{}, err
	}
	out := exportPreview{Workbook: b.req.Workbook, Title: exportBooks[b.req.Workbook].title, Note: b.note, Names: map[export.Format]string{}, Sheets: []exportSheet{}}
	for _, f := range export.Formats {
		out.Names[f] = export.FileName(b.h.opt.Repository, b.req.Workbook, f)
	}
	for _, s := range book.Sheets {
		p := exportSheet{Key: s.Key, Title: s.Title, Total: len(s.Rows), Columns: []exportColumn{}, Rows: [][]string{}}
		for _, c := range s.Columns {
			p.Columns = append(p.Columns, exportColumn{c.Key, c.Title})
		}
		for _, row := range s.Rows[:min(previewRows, len(s.Rows))] {
			cells := make([]string, len(row))
			for i, v := range row {
				cells[i] = export.Text(v)
			}
			p.Rows = append(p.Rows, cells)
		}
		out.Sheets = append(out.Sheets, p)
	}
	return out, nil
}

var (
	// editorLink finds an address that opens a program or a file of the
	// computer.
	editorLink = regexp.MustCompile(`(?i)\b(?:file|vscode|vscode-insiders|vscodium|cursor|windsurf|zed|idea|jetbrains|webstorm|goland|pycharm|subl|sublime|txmt|mvim|emacs|x-[a-z-]+)://[^\s"'<>)\]]*`)
	// homeFolder finds a path below a user's own folder, whose name is the
	// user's.
	homeFolder = regexp.MustCompile("(?:[A-Za-z]:[\\\\/]+(?:Users|Documents and Settings)[\\\\/]+|(?:/mnt/[a-z]|/[a-z])?/(?:home|Users)/|/root/)[^\\s\"'`<>|:;,)\\]]+")
)

// Words that stand for what a file never holds.
const (
	leftOutPath = "(folder of a computer left out)"
	leftOutLink = "(link left out)"
)

// cellCleaner is what every text of a file passes: it takes out folders of the
// computer, editor links and what is left of a password. The stored facts hold
// none of them; the check stands here so that no new column can bring one in.
func cellCleaner(root string) func(export.Column, string) string {
	var own []string
	home, _ := os.UserHomeDir()
	for _, dir := range []string{root, home} {
		// A folder such as /app says nothing about a user, and a route can have
		// the same name.
		if dir = filepath.Clean(dir); filepath.IsAbs(dir) && strings.Count(filepath.ToSlash(dir), "/") > 1 {
			own = append(own, dir, filepath.ToSlash(dir))
		}
	}
	// A folder name that looks like a token (macOS names its temporary folders
	// so) is masked already in what the index holds.
	for _, dir := range own {
		if masked := secretclass.StoredText(dir); masked != dir {
			own = append(own, masked)
		}
	}
	cutOwn := func(s string) string {
		for _, dir := range own {
			s = cutFolders(s, folderPlaces(s, dir))
		}
		return s
	}
	return func(c export.Column, s string) string {
		if !c.Exact {
			s = cutOwn(s) // before a mask changes a part of the path
		}
		s = secretclass.MaskTokens(secretclass.MaskCalls(secretclass.MaskPair(s)))
		s = editorLink.ReplaceAllString(s, leftOutLink)
		if c.Exact {
			return s
		}
		return cutFolders(cutOwn(s), homeFolder.FindAllStringIndex(s, -1))
	}
}

// folderPlaces are the places where s names dir or something in it.
func folderPlaces(s, dir string) [][]int {
	var out [][]int
	for from := 0; ; {
		i := strings.Index(s[from:], dir)
		if i < 0 {
			return out
		}
		start := from + i
		end := start + len(dir)
		if end == len(s) || !partOfName(s[end]) {
			for end < len(s) && !strings.ContainsRune(" \t\n\"'`<>|:;,)]", rune(s[end])) {
				end++
			}
			out = append(out, []int{start, end})
		}
		from = end
	}
}

// partOfName reports a character that makes a longer name of what stands
// before it, or another path of what stands behind it.
func partOfName(c byte) bool {
	return c == '_' || c == '-' || c == '.' || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// cutFolders replaces the places. One in the middle of a path stays: src/home/a.ts
// is a file of the project.
func cutFolders(s string, places [][]int) string {
	var b strings.Builder
	last := 0
	for _, p := range places {
		if p[0] > 0 && (partOfName(s[p[0]-1]) || s[p[0]-1] == ']' || s[p[0]-1] == '}' || s[p[0]-1] == ')') {
			continue
		}
		b.WriteString(s[last:p[0]] + leftOutPath)
		last = p[1]
	}
	return b.String() + s[last:]
}

// exportRow names a row of the claim contract and its test.
type exportRow struct{ ID, Topic, Test string }

var exportRows = []exportRow{
	{"XL-1", "one source", "TestExportWorkbooks"},
	{"XL-2", "first sheet", "TestExportAbout"},
	{"XL-3", "what was not read", "TestExportAbout"},
	{"XL-4", "never in a file", "TestExportPlanted"},
	{"XL-5", "assumptions", "TestAssumptionTexts"},
	{"XL-6", "chosen rows", "TestExportSelection"},
	{"XL-7", "formats", "TestExportRequests"},
	{"XL-10", "login checks", "TestExportWorkbooks"},
	{"XL-11", "writes of an entry", "TestExportDatabaseNotRead"},
	{"XL-12", "callers", "TestExportSelection"},
	{"XL-20", "passwords", "TestExportWorkbooks"},
	{"XL-21", "ports", "TestExportWorkbooks"},
	{"XL-22", "outside systems", "TestExportOutside"},
	{"XL-23", "routes without a caller", "TestExportOutside"},
	{"XL-30", "tables", "TestExportDatabaseNotRead"},
	{"XL-31", "columns", "TestExportWorkbooks"},
	{"XL-32", "uses", "TestExportWorkbooks"},
	{"XL-40", "decision records", "TestExportWorkbooks"},
	{"XL-41", "names of a record", "TestExportWorkbooks"},
	{"XL-50", "links", "TestExportWorkbooks"},
	{"XL-D", "everything else", "TestExportRequests"},
}
