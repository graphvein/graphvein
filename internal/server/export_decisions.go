package server

import (
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/decision"
	"github.com/graphvein/graphvein/internal/export"
)

// This file makes the workbook of the decision records (rows XL-40 and XL-41 of
// docs/contract/claims/export.md).

// statusWords are the groups of a record's status.
var statusWords = map[string]string{
	string(decision.Proposed): "proposed", string(decision.Accepted): "accepted", string(decision.Rejected): "rejected", string(decision.Deprecated): "deprecated", string(decision.Superseded): "replaced",
	statusAsWritten: "other wording", statusNotRead: "not read",
}

var mentionWords = map[string]string{"file": "file", "record": "decision record", "route": "route", "service": "service", "table": "table", "symbol": "code"}

func (b *bookBuilder) decisions() error {
	keep := b.keep("records")
	if keep == nil {
		return badRequest("rows must name the sheet records")
	}
	if known, _ := decisionsKnown(b.last); !known {
		// An empty table would read as "no records".
		return &apiError{409, "not_known", "this index does not hold decision records; run an index, then export"}
	}
	set, err := readDecisions(b.rd)
	if err != nil {
		return err
	}
	records := export.Sheet{Key: "records", Title: "Decision records", Columns: []export.Column{
		{Key: "number", Title: "Number"},
		{Key: "title", Title: "Title", Wrap: true},
		{Key: "status", Title: "Status"},
		{Key: "status_as_written", Title: "Status as the file writes it", Wrap: true},
		{Key: "date", Title: "Date"},
		{Key: "replaced_by", Title: "Replaced by", Exact: true, Optional: true},
		{Key: "replaces", Title: "Replaces", Exact: true, Optional: true},
		{Key: "changed_by", Title: "Changed in part by", Exact: true, Optional: true},
		{Key: "changes", Title: "Changes in part", Exact: true, Optional: true},
		{Key: "names", Title: "Names in the code", Number: true},
		{Key: "not_found", Title: "Names that were not found", Number: true},
		{Key: "remarks", Title: "Remarks", Wrap: true, Optional: true},
		{Key: "file", Title: "File", Exact: true},
	}}
	named := export.Sheet{Key: "names", Title: "What they name", Columns: append([]export.Column{
		{Key: "record", Title: "Record", Exact: true},
		{Key: "line", Title: "Line", Number: true},
		{Key: "kind", Title: "Kind"},
		{Key: "written", Title: "As the record writes it", Exact: true},
		{Key: "is", Title: "In the project", Exact: true},
		{Key: "is_in_file", Title: "File", Exact: true},
		{Key: "is_at_line", Title: "Line of the file", Number: true},
	}, foundColumns...)}
	present := &presenter{noCheckout: true, p: b.h.newPresenter(nil, nil).p}
	refs := func(list []decisionRef) string {
		var out []string
		for _, r := range list {
			out = append(out, r.Path)
		}
		return strings.Join(out, "; ")
	}
	for _, n := range set.records {
		if !keep(n.File) {
			continue
		}
		r, err := recordOf(n)
		if err != nil {
			return err
		}
		item := set.item(n, r, present)
		title := r.Title.Text
		if title == "" {
			title = n.File[strings.LastIndex(n.File, "/")+1:]
		}
		date := r.Date.Day
		if date == "" {
			date = r.Date.Text
		}
		status, written := statusWords[item.StatusGroup], strings.Join(append([]string{r.Status.Text}, r.Status.More...), "\n")
		if len(item.ReplacedBy) > 0 {
			status = statusWords[string(decision.Superseded)]
		}
		var remarks []string
		if r.Status.Declared != nil {
			remarks = append(remarks, "The file states no status. A person stated in graphvein.yaml that the records of this folder count as accepted.")
		}
		for _, reason := range item.reasons() {
			switch {
			case reason == decision.StatusOwnWords || reason == decision.DateOtherForm:
				// They say how a view groups and sorts.
			case reason == decision.NoStatus && r.Status.Declared != nil:
			case decision.ReasonTexts[reason] != "":
				remarks = append(remarks, decision.ReasonTexts[reason])
			}
		}
		code := 0
		for kind, count := range item.Names {
			if kind != "missing" && kind != "record" {
				code += count
			}
		}
		records.Rows = append(records.Rows, []any{r.Number, title, status, strings.TrimSpace(written), date, refs(item.ReplacedBy), refs(item.Replaces), refs(item.AmendedBy), refs(item.Amends), code, item.Names["missing"], strings.Join(remarks, "\n"), n.File})
		if err := b.mentions(&named, n.File, r); err != nil {
			return err
		}
	}
	left, err := b.rd.nodes(decision.KindLeftOut)
	if err != nil {
		return err
	}
	by := map[decision.Reason]int{}
	for _, n := range left {
		by[decision.Reason(asString(n.Attributes, "reason"))]++
	}
	for _, reason := range leftOutOrder {
		if n := by[reason]; n > 0 {
			b.notRead = append(b.notRead, aboutRow{"What was not read", "Files that are not listed", leftOutWords[reason], n})
		}
		delete(by, reason)
	}
	rest := 0
	for _, n := range by {
		rest += n
	}
	b.missing("Files that are not listed", rest, "1 more file in the folders of the records is not listed.", "%d more files in the folders of the records are not listed.", "")
	b.add(records, "The decision records of the project, such as ADRs, with what their files state.")
	b.add(named, "The files, routes and services of the project that the records name, one row each.")
	b.value(b.uses("records", "status", "other wording"), "Status: other wording", "The file states a status that is none of accepted, proposed, rejected, deprecated or replaced. The next column has its words.")
	b.value(b.uses("records", "status", "not read"), "Status: not read", "The file states no status in the places where records usually do.")
	b.foundValues("names")
	b.noProof = "A decision that is not listed can still have been made: only records in files of the project are read. The records say what was decided, not whether the code follows it."
	return b.unread(b.scope(), unreadFileCauses)
}

// leftOutOrder are the reasons why a file is no record, those first that a
// reader may want to look at.
var leftOutOrder = []decision.Reason{decision.TimeLimit, decision.TooLarge, decision.OtherFormat, decision.Document, decision.Translation, decision.Template, decision.Index, decision.TestData}

var leftOutWords = map[decision.Reason]string{
	decision.TimeLimit:   "Files that were not read, because reading the records took longer than one minute.",
	decision.TooLarge:    "Files larger than 512 KB, which are not read as records.",
	decision.OtherFormat: "Files in another format than Markdown and AsciiDoc.",
	decision.Document:    "Documents that state no status.",
	decision.Translation: "Translations of another record.",
	decision.Template:    "Templates for new records.",
	decision.Index:       "Overviews of a folder.",
	decision.TestData:    "Test data.",
}

func (b *bookBuilder) mentions(s *export.Sheet, file string, r decision.Record) error {
	var ids []string
	for _, m := range r.Mentions {
		ids = append(ids, mentionIDs(m)...)
	}
	nodes := map[string]contract.Node{}
	if len(ids) > 0 {
		var err error
		if nodes, err = b.rd.byIdentity(distinct(ids)); err != nil {
			return err
		}
	}
	for _, m := range r.Mentions {
		var rests []string
		if m.Assumption != "" {
			rests = append(rests, decision.AssumptionTexts[m.Assumption])
		}
		row := func(is, in string, line any) {
			cells := []any{file, lineCell(m.Line), mentionWords[m.Kind], m.Written, is, in, line}
			if is == "" {
				s.Rows = append(s.Rows, append(cells, "not found: "+decision.ReasonTexts[m.Reason], nil, "", ""))
				return
			}
			s.Rows = append(s.Rows, append(cells, foundCells(m.Provenance, m.Confidence, b.assumed.of(rests))...))
		}
		found := false
		for _, id := range mentionIDs(m) {
			n, ok := nodes[id]
			if !ok {
				continue
			}
			found = true
			switch n.Kind {
			case "file", decision.KindRecord:
				row(n.File, n.File, nil)
			default:
				row(n.Name, n.File, spanLine(n))
			}
		}
		if !found {
			row("", "", nil)
		}
	}
	return nil
}
