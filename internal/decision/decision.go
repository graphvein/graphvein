// Package decision reads the decision records a repository holds: ADRs, RFCs
// and enhancement proposals written as Markdown or AsciiDoc files. It says
// which files are records, what each states about itself (title, status, date,
// the records it replaces) and which files, routes and services it names.
//
// Everything comes from the text by the fixed rows of
// docs/contract/claims/decision-records.md, without a model. What no row reads
// stays "not read", with the reason. A status is kept as it is written: it is
// a sentence as often as a word, so it gets a meaning only where its form
// leaves one reading.
package decision

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/graphvein/graphvein/internal/mentions"
	"github.com/graphvein/graphvein/internal/scan"
)

// Row names one row of the claim contract and the test that covers it.
type Row struct{ ID, Topic, Test string }

// Rows are the rows of docs/contract/claims/decision-records.md, in its order.
var Rows = []Row{
	{"DR-F1", "record folder at any depth", "TestFiles"},
	{"DR-F2", "record folder in a fixed place", "TestFiles"},
	{"DR-F3", "folder text", "TestFiles"},
	{"DR-F4", "kep.yaml", "TestFiles"},
	{"DR-F5", "number or date first", "TestFiles"},
	{"DR-F6", "folder of one record", "TestFiles"},
	{"DR-F7", "other file name", "TestFiles"},
	{"DR-F8", "template", "TestFiles"},
	{"DR-F9", "index file", "TestFiles"},
	{"DR-F10", "translated copy", "TestTranslations"},
	{"DR-F11", "test data", "TestFiles"},
	{"DR-F12", "document among records", "TestDocuments"},
	{"DR-F13", "other text format", "TestFiles"},
	{"DR-F14", "file or time limit", "TestLimits"},
	{"DR-T1", "title in the front matter", "TestTitle"},
	{"DR-T2", "title item", "TestTitle"},
	{"DR-T3", "level-1 heading", "TestTitle"},
	{"DR-T4", "level-2 heading", "TestTitle"},
	{"DR-T5", "no title", "TestTitle"},
	{"DR-S1", "status in the front matter", "TestStatus"},
	{"DR-S2", "status item", "TestStatus"},
	{"DR-S3", "status line", "TestStatus"},
	{"DR-S4", "status table row", "TestStatus"},
	{"DR-S5", "status section", "TestStatus"},
	{"DR-S6", "status in kep.yaml", "TestStatus"},
	{"DR-S7", "status not filled in", "TestStatus"},
	{"DR-S8", "no status", "TestStatus"},
	{"DR-S9", "YAML that does not parse", "TestStatus"},
	{"DR-M1", "status word alone", "TestMeaning"},
	{"DR-M2", "status word with a date or a reference", "TestMeaning"},
	{"DR-M3", "status section with more lines", "TestStatus"},
	{"DR-M4", "any other status", "TestMeaning"},
	{"DR-M5", "several statuses", "TestStatus"},
	{"DR-D1", "date in the front matter", "TestDate"},
	{"DR-D2", "date item", "TestDate"},
	{"DR-D3", "date line", "TestDate"},
	{"DR-D4", "date in kep.yaml", "TestDate"},
	{"DR-D5", "date in the file name", "TestDate"},
	{"DR-D6", "date in another form", "TestDate"},
	{"DR-D7", "no date", "TestDate"},
	{"DR-R1", "replacement in the status", "TestRelations"},
	{"DR-R2", "replacement in a field", "TestRelations"},
	{"DR-R3", "reference by link", "TestRelations"},
	{"DR-R4", "reference by file name", "TestRelations"},
	{"DR-R5", "reference by number", "TestRelations"},
	{"DR-R6", "reference not followed", "TestRelations"},
	{"DR-R7", "replacement in part", "TestRelations"},
	{"DR-R8", "statement of a record that is not accepted", "TestNotInForce"},
	{"DR-N1", "file by path", "TestMentions"},
	{"DR-N2", "file by the end of its path", "TestMentions"},
	{"DR-N3", "file that is not there", "TestMentions"},
	{"DR-N4", "other record", "TestMentions"},
	{"DR-N5", "route by method and path", "TestMentions"},
	{"DR-N6", "route by path", "TestMentions"},
	{"DR-N7", "service", "TestMentions"},
	{"DR-A1", "declared folder", "TestDeclared"},
	{"DR-A2", "own status under a declared folder", "TestDeclared"},
	{"DR-A3", "declared folder without a record", "TestDeclared"},
	{"DR-A4", "status mentioned in another form", "TestDeclared"},
	{"D", "everything else", "TestDefault"},
}

// Meaning is what a status means where its form leaves one reading.
type Meaning string

// The agreed meanings. Draft is a proposal, approved an acceptance.
const (
	Proposed   Meaning = "proposed"
	Accepted   Meaning = "accepted"
	Rejected   Meaning = "rejected"
	Deprecated Meaning = "deprecated"
	Superseded Meaning = "superseded"
)

// Field is one value a record states about itself. Row is the contract row
// that read it; a field that was not read has no Text and says why in Reason.
type Field struct {
	// Text is the value as the file writes it, without markup.
	Text string `json:"text,omitempty"`
	// Label is the file's own name for the value ("Start Date"): a proposal
	// that began on a day was not decided on it.
	Label  string `json:"label,omitempty"`
	File   string `json:"file,omitempty"`
	Line   int    `json:"line,omitempty"`
	Row    string `json:"row"`
	Reason Reason `json:"reason,omitempty"`
}

// Status is a record's status.
type Status struct {
	Field
	// More are the further lines of a status section.
	More []string `json:"more,omitempty"`
	// Meaning is empty when the text has no single agreed meaning.
	Meaning    Meaning `json:"meaning,omitempty"`
	MeaningRow string  `json:"meaning_row,omitempty"`
	// Declared is the graphvein.yaml entry the meaning comes from when the
	// record states no status itself.
	Declared *Declaration `json:"declared,omitempty"`
}

// Date is a record's date.
type Date struct {
	Field
	// Day is the date as 2026-12-27, empty when the text has another form;
	// records are ordered by it only.
	Day string `json:"day,omitempty"`
}

// Declaration says that the records of a folder count as accepted
// (decisions.accepted_folders in graphvein.yaml).
type Declaration struct {
	Folder string `json:"folder"`
	Line   int    `json:"line,omitempty"`
}

// Record is one decision record.
type Record struct {
	Path string `json:"path"`
	// Folder is the record folder the file belongs to: numbers and file
	// names of other records are looked up in it.
	Folder string `json:"folder"`
	// Number is the number the file or folder name starts with, as written.
	Number string `json:"number,omitempty"`
	// Row says what makes the file a record: its name (DR-F5, DR-F7), its
	// folder's name (DR-F6), its items (DR-F3) or its kep.yaml (DR-F4).
	Row       string     `json:"row"`
	Title     Field      `json:"title"`
	Status    Status     `json:"status"`
	Date      Date       `json:"date"`
	Relations []Relation `json:"relations,omitempty"`
	Mentions  []Mention  `json:"mentions,omitempty"`
	// NamesReason is set when the time limit ended the search for names.
	NamesReason Reason `json:"names_reason,omitempty"`
}

// LeftOut is a file of a record folder that is not listed as a record.
type LeftOut struct {
	Path   string `json:"path"`
	Row    string `json:"row"`
	Reason Reason `json:"reason"`
	// Of is the record a translated copy belongs to.
	Of string `json:"of,omitempty"`
}

// Route, Service and Mention are the shared ones of internal/mentions.
type (
	Route   = mentions.Route
	Service = mentions.Service
	Mention = mentions.Mention
)

// AssumptionTexts are the sentences the assumptions of a record's mentions
// are shown with.
var AssumptionTexts = map[string]string{
	mentions.AssumptionFile:    mentions.AssumptionTexts[mentions.AssumptionFile],
	mentions.AssumptionRoute:   mentions.AssumptionTexts[mentions.AssumptionRoute],
	mentions.AssumptionService: mentions.AssumptionTexts[mentions.AssumptionService],
}

// Input is what the reader takes from the index run.
type Input struct {
	Files []scan.File
	// Skipped is scan.Result.Skipped: a file the scanner saw but did not
	// read is not reported as missing.
	Skipped  []string
	Routes   []Route
	Services []Service
	Accepted []Declaration
	// Limit is the time the pass may take; 0 is one minute.
	Limit time.Duration
}

// The limits of the pass (row DR-F14). No record comes near them; a file that
// does must not hold up the index run.
const (
	maxSource = 512 << 10
	maxTime   = time.Minute
)

// Result is what a repository's records say.
type Result struct {
	Records []Record  `json:"records"`
	LeftOut []LeftOut `json:"left_out,omitempty"`
	// Unused are the declared folders that hold no record (row DR-A3).
	Unused []Declaration `json:"unused,omitempty"`
}

// Read finds and reads the decision records of a repository.
func Read(in Input) Result {
	limit := in.Limit
	if limit == 0 {
		limit = maxTime
	}
	start := time.Now()
	late := func() bool { return time.Since(start) > limit }
	files := map[string]*scan.File{}
	for i := range in.Files {
		files[in.Files[i].Record.Path] = &in.Files[i]
	}
	found, out := candidates(files)
	docs := make([]*document, 0, len(found))
	for _, c := range found {
		size := len(files[c.path].Source)
		if c.kep != "" {
			size = max(size, len(files[c.kep].Source))
		}
		switch {
		case size > maxSource && c.row != "DR-F3":
			out = append(out, LeftOut{Path: c.path, Row: "DR-F14", Reason: TooLarge})
			continue
		case size > maxSource:
			continue
		case late():
			out = append(out, LeftOut{Path: c.path, Row: "DR-F14", Reason: TimeLimit})
			continue
		}
		d := parse(c.path, files[c.path].Source)
		if c.row == "DR-F3" && !requestForComments(d) {
			continue
		}
		d.candidate = c
		if c.kep != "" {
			var ok bool
			d.kep, ok = yamlFields(files[c.kep].Source, 0)
			d.badYAML = d.badYAML || !ok
		}
		d.title, d.status, d.date = d.readTitle(), d.readStatus(), d.readDate()
		docs = append(docs, d)
	}
	docs, documents := splitDocuments(docs, in.Accepted)
	out = append(out, documents...)
	slices.SortFunc(out, func(a, b LeftOut) int { return cmp.Compare(a.Path, b.Path) })

	x := newLookup(in, docs, out)
	res := Result{Records: make([]Record, 0, len(docs)), LeftOut: out}
	relations := make([][]Relation, len(docs))
	for i, d := range docs {
		relations[i] = x.relations(d)
	}
	res.Unused = declare(docs, relations, in.Accepted)
	for i, d := range docs {
		r := Record{Path: d.path, Folder: d.folder, Number: d.number, Row: d.candidate.row, Title: d.title, Status: d.status, Date: d.date, Relations: relations[i]}
		var all bool
		if r.Mentions, all = x.mentions(d, late); !all {
			r.NamesReason = NamesTimeLimit
		}
		res.Records = append(res.Records, r)
	}
	slices.SortFunc(res.Records, func(a, b Record) int { return cmp.Compare(a.Path, b.Path) })
	return res
}

// splitDocuments takes out the files that are notes beside the records: a
// file with a free name and no status (row DR-F7), and a numbered one without
// a status in a folder where most records state theirs (row DR-F12). In a
// folder that is declared accepted a missing status says nothing.
func splitDocuments(docs []*document, accepted []Declaration) ([]*document, []LeftOut) {
	stated, all := map[string]int{}, map[string]int{}
	for _, d := range docs {
		if d.candidate.row == "DR-F7" {
			continue
		}
		all[d.folder]++
		if !d.unstated() {
			stated[d.folder]++
		}
	}
	var keep []*document
	var out []LeftOut
	for _, d := range docs {
		switch {
		case !d.unstated():
			keep = append(keep, d)
		case d.candidate.row == "DR-F7":
			out = append(out, LeftOut{Path: d.path, Row: "DR-F7", Reason: Document})
		case 2*stated[d.folder] > all[d.folder] && declaredFor(d.path, accepted) == nil:
			out = append(out, LeftOut{Path: d.path, Row: "DR-F12", Reason: Document})
		default:
			keep = append(keep, d)
		}
	}
	return keep, out
}

// unstated says that a file has no status, nor a status label in YAML that
// does not parse.
func (d *document) unstated() bool {
	return d.status.Reason == NoStatus || d.status.Reason == StatusBadYAML && d.frontStatus == 0 && d.kep == nil
}

// declare gives the records of a declared folder that state no status the
// meaning accepted (row DR-A1). A record's own status wins, also one that is
// left empty or not filled in (row DR-A2), and so does everything else a file
// says about its status, and a record that replaces it (row DR-A4). It returns
// the declarations that cover no record.
func declare(docs []*document, relations [][]Relation, accepted []Declaration) []Declaration {
	if len(accepted) == 0 {
		return nil
	}
	replaced := map[string]bool{}
	for i, d := range docs {
		for _, r := range relations[i] {
			switch r.Kind {
			case Replaces:
				replaced[r.Target] = true
			case ReplacedBy:
				replaced[d.path] = true
			}
		}
	}
	used := map[string]bool{}
	for _, d := range docs {
		a := declaredFor(d.path, accepted)
		if a == nil {
			continue
		}
		used[a.Folder] = true
		switch {
		case d.status.Reason != NoStatus:
		case d.speaksOfStatus():
			d.status.Row, d.status.Reason = "DR-A4", StatusElsewhere
		case replaced[d.path]:
			d.status.Row, d.status.Reason = "DR-A4", StatusReplaced
		default:
			d.status.Meaning, d.status.MeaningRow, d.status.Declared = Accepted, "DR-A1", a
		}
	}
	var unused []Declaration
	for _, a := range accepted {
		if !used[a.Folder] {
			unused = append(unused, a)
		}
	}
	return unused
}

// declaredFor is the deepest declared folder that holds a file, or nil.
func declaredFor(file string, accepted []Declaration) *Declaration {
	var best *Declaration
	for i, a := range accepted {
		if (a.Folder == "." || strings.HasPrefix(file, a.Folder+"/")) && (best == nil || len(a.Folder) > len(best.Folder)) {
			best = &accepted[i]
		}
	}
	return best
}
