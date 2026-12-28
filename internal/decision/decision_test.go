package decision

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/mentions"
	"github.com/graphvein/graphvein/internal/scan"
)

var update = flag.Bool("update", false, "write the golden file")

// input makes an Input of paths and texts, given in pairs.
func input(pairs ...string) Input {
	var in Input
	for i := 0; i < len(pairs); i += 2 {
		in.Files = append(in.Files, scan.File{Record: contract.File{Path: pairs[i]}, Source: []byte(pairs[i+1])})
	}
	return in
}

// record reads one record with the given text.
func record(t *testing.T, name, text string) Record {
	t.Helper()
	res := Read(input(name, text))
	if len(res.Records) != 1 {
		t.Fatalf("%s: %d records, left out %+v", name, len(res.Records), res.LeftOut)
	}
	return res.Records[0]
}

// TestContractTable keeps Rows and the document 1:1, and every row's test
// present.
func TestContractTable(t *testing.T) {
	data, err := os.ReadFile("../../docs/contract/claims/decision-records.md")
	if err != nil {
		t.Fatal(err)
	}
	var got, want []string
	for _, m := range regexp.MustCompile(`(?m)^\| (DR-[A-Z]\d+|D) \| ([^|]+) \|`).FindAllStringSubmatch(string(data), -1) {
		got = append(got, m[1]+" "+m[2])
	}
	source, err := os.ReadFile("decision_test.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range Rows {
		want = append(want, r.ID+" "+r.Topic)
		if !strings.Contains(string(source), "func "+r.Test+"(") {
			t.Errorf("%s names no test: %s", r.ID, r.Test)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("document rows\n%q\ncode rows\n%q", got, want)
	}
	for id, text := range AssumptionTexts {
		if flat := strings.Join(strings.Fields(string(data)), " "); !strings.Contains(flat, "**"+id+":** "+text) {
			t.Errorf("%s has another text in the document", id)
		}
	}
}

// TestFixture reads the fixtures as the scanner gives them: records has the
// forms that are read, forms the ones that must not state more than they say.
func TestFixture(t *testing.T) {
	routes := []Route{
		{Identity: "r-list", Method: "GET", Path: "/api/orders"}, {Identity: "r-add", Method: "POST", Path: "/api/orders"}, {Identity: "r-one", Method: "GET", Path: "/api/orders/:id"},
	}
	all := ""
	for name, in := range map[string]Input{
		"records": {
			Routes: routes, Services: []Service{{Identity: "s-orders", Name: "orders", Folder: "services/orders"}},
			Accepted: []Declaration{{Folder: "docs/rfcs", Line: 4}, {Folder: "docs/unused", Line: 4}},
		},
		"forms": {
			Routes: routes, Services: []Service{{Identity: "s-web", Name: "web", Folder: ""}, {Identity: "s-orders", Name: "orders", Folder: "services/orders"}},
			Accepted: []Declaration{{Folder: "docs/decisions", Line: 4}},
		},
	} {
		walked, err := scan.Walk(context.Background(), filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		in.Files, in.Skipped = walked.Files, walked.Skipped
		got, err := json.MarshalIndent(Read(in), "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, '\n')
		golden := filepath.Join("testdata", name+".golden.json")
		if *update {
			if err := os.WriteFile(golden, got, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(golden)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != strings.ReplaceAll(string(want), "\r\n", "\n") {
			t.Errorf("the records of the fixture %s changed; got\n%s", name, got)
		}
		all += string(want)
	}
	// Every row that a result names is in a fixture.
	for _, r := range Rows {
		if slices.Contains([]string{"DR-F1", "DR-F2", "DR-D6", "DR-F14", "DR-R3", "DR-R4", "DR-R5", "DR-R6", "DR-R7", "DR-R8", "DR-A2", "DR-A3", "D"}, r.ID) {
			continue // seen by the folder, a reason or a target
		}
		if !strings.Contains(all, `"`+r.ID+`"`) {
			t.Errorf("no fixture has a case of %s", r.ID)
		}
	}
}

// TestFiles: which files are records (rows DR-F1 to DR-F9, DR-F11, DR-F13).
func TestFiles(t *testing.T) {
	const stated = "# T\n\nStatus: accepted\n"
	for _, c := range []struct{ path, text, row string }{
		{"adr/0001-a.md", "", "DR-F1"},
		{"packages/a/docs/ADR/ADR-12-a.adoc", "", "DR-F1"},
		{"docs/architecture-decisions/v2/3-a.md", "", "DR-F1"},
		{"docs/decisions/20250102-a.md", "", "DR-F2"},
		{"docs/RFCS/20250102_a.md", "", "DR-F2"},
		{"src/decisions/0001-a.md", "", ""},
		{"src/rfcs/0001-a.md", "", ""},
		{"rfc/0001-a.md", "", "DR-F2"},
		{"docs/rfc/0001-a.md", "", "DR-F2"},
		{"src/rfc/0001-a.md", "", ""},
		{"adr/2025-01-notes.md", "", "DR-F7 document"},
		{"text/0001-a.md", "- RFC PR: x\n", "DR-F3"},
		{"text/0001-a.md", "# One\n", ""},
		{"book/text/0001-a.md", "- RFC PR: x\n", ""},
		{"adr/0001-a/README.md", "", "DR-F6"},
		{"adr/2025-01-02-a/decision.md", "", "DR-F6"},
		{"adr/queues.md", stated, "DR-F7"},
		{"adr/queues.md", "# Queues\n", "DR-F7 document"},
		{"adr/v2/README.md", stated, "DR-F9 index"},
		{"adr/0000-index.md", stated, "DR-F9 index"},
		{"adr/template.md", stated, "DR-F8 template"},
		{"adr/0000-adr-template-minimal.md", stated, "DR-F8 template"},
		{"adr/0000-long-name-template.md", stated, "DR-F8 template"},
		{"adr/NNNN-name.md", stated, "DR-F8 template"},
		{"adr/templates/0001-a.md", stated, "DR-F8 template"},
		{"adr/0012-template-engine.md", stated, "DR-F1"},
		{"test/fixtures/adr/0001-a.md", stated, "DR-F11 test_data"},
		{"adr/0001-a.rst", stated, "DR-F13 other_format"},
		{"adr/notes.txt", stated, ""},
		{"adr/0001-a.png", "", ""},
		{"adr/123456-a.md", "", "DR-F7 document"},
		{"docs/guide/0001-a.md", stated, ""},
	} {
		res := Read(input(c.path, c.text))
		got := ""
		for _, r := range res.Records {
			got = r.Row
		}
		for _, l := range res.LeftOut {
			got = l.Row + " " + string(l.Reason)
		}
		want := c.row
		if want == "DR-F1" || want == "DR-F2" {
			want = "DR-F5"
		}
		if got != want {
			t.Errorf("%s: %q, want %q", c.path, got, want)
		}
	}
	for name, want := range map[string][2]string{
		"ADR-20260828-a.md": {"", "2026-08-28"}, "adr-2026-08-28-a.md": {"", "2026-08-28"}, "2025-01-notes.md": {"", ""}, "2025-13-a.md": {"2025", ""}, "ADR-2025-a.md": {"2025", ""},
	} {
		if number, day := nameParts(name); number != want[0] || day != want[1] {
			t.Errorf("%s: %q %q, want %q", name, number, day, want)
		}
	}
	res := Read(input("keps/a/12-b/README.md", "# B", "keps/a/12-b/kep.yaml", "status: provisional", "keps/a/12-b/notes.md", "# N",
		"keps/NNNN-template/README.md", "", "keps/NNNN-template/kep.yaml", "", "keps/README.md", ""))
	if len(res.Records) != 1 || res.Records[0].Row != "DR-F4" || res.Records[0].Number != "12" || res.Records[0].Folder != "keps" || len(res.LeftOut) != 1 {
		t.Errorf("kep.yaml: %+v", res)
	}
	if got := Read(input("a/docs/adr/0001-a.md", "", "b/adr/0001-a.md", "")).Records; len(got) != 2 || got[0].Folder != "a/docs/adr" || got[1].Folder != "b/adr" {
		t.Errorf("folders: %+v", got)
	}
}

// TestTranslations: row DR-F10.
func TestTranslations(t *testing.T) {
	for _, c := range []struct {
		copy, original string
		left           bool
	}{
		{"docs/zh-CN/adr/0001-a.md", "docs/adr/0001-a.md", true},
		{"docs/fr/adr/0001-a.md", "docs/en/adr/0001-a.md", true},
		{"docs/adr/0001-a.zh.md", "docs/adr/0001-a.md", true},
		{"docs/fr/adr/0001-b.md", "docs/adr/0001-a.md", false},
		{"docs/ui/adr/0001-a.md", "docs/adr/0001-a.md", false},
		{"docs/ml/adr/0001-a.md", "docs/adr/0001-a.md", false},
		{"docs/fr/adr/0001-a.md", "other/adr/0001-a.md", false},
	} {
		res := Read(input(c.copy, "", c.original, ""))
		if left := len(res.LeftOut) == 1 && res.LeftOut[0].Of == c.original && res.LeftOut[0].Path == c.copy; left != c.left || len(res.Records)+len(res.LeftOut) != 2 {
			t.Errorf("%s: left out %v, want %v: %+v", c.copy, left, c.left, res.LeftOut)
		}
	}
}

// TestDocuments: row DR-F12.
func TestDocuments(t *testing.T) {
	const stated = "# T\n\n- Status: accepted\n"
	in := input("adr/0001-a.md", stated, "adr/0002-a.md", stated, "adr/0003-a.md", "# Notes\n", "b/adr/0001-a.md", "# None\n", "b/adr/0002-a.md", stated)
	res := Read(in)
	if len(res.Records) != 4 || len(res.LeftOut) != 1 || res.LeftOut[0] != (LeftOut{Path: "adr/0003-a.md", Row: "DR-F12", Reason: Document}) {
		t.Errorf("%+v", res)
	}
	in.Accepted = []Declaration{{Folder: "adr"}}
	if res := Read(in); len(res.Records) != 5 {
		t.Errorf("declared: %+v", res.LeftOut)
	}
}

// TestTitle: rows DR-T1 to DR-T5.
func TestTitle(t *testing.T) {
	for _, c := range []struct{ text, title, row string }{
		{"---\ntitle: Front\n---\n# Heading\n", "Front", "DR-T1"},
		{"---\ntitle: a: b\n---\n# Heading\n", "Heading", "DR-T3"},
		{"- Feature Name: `queue` for mail\n\n# Summary\n", "queue for mail", "DR-T2"},
		{"- Feature Name: N/A\n\n# Heading\n", "Heading", "DR-T3"},
		{"# 3. Use [Go](https://go.dev) &amp; **C**\n", "3. Use Go & C", "DR-T3"},
		{"# The _Domain Events_ of snake_case_names\n", "The Domain Events of snake_case_names", "DR-T3"},
		{"Heading\n=======\n", "Heading", "DR-T3"},
		{"<!-- # Hidden -->\n```\n# Code\n```\n# Heading #\n", "Heading", "DR-T3"},
		{"# Summary\n\n## Queue\n", "0001-a.md", "DR-T5"},
		{"## Heading\n\n### Context\n", "Heading", "DR-T4"},
		{"- Title: Queue\n\n# Heading\n", "Queue", "DR-T2"},
		{"### Heading\n", "0001-a.md", "DR-T5"},
		{"", "0001-a.md", "DR-T5"},
	} {
		if got := record(t, "adr/0001-a.md", c.text).Title; got.Text != c.title || got.Row != c.row {
			t.Errorf("%q: %+v, want %s %s", c.text, got, c.title, c.row)
		}
	}
}

// TestStatus: rows DR-S1 to DR-S8 and DR-M3.
func TestStatus(t *testing.T) {
	for _, c := range []struct {
		text, status, row string
		meaning           Meaning
		reason            Reason
	}{
		{"---\nstatus: accepted\n---\n# T\n- Status: Accepted\n", "accepted", "DR-S1", Accepted, ""},
		// Two that differ (DR-M5).
		{"---\nstatus: accepted\n---\n# T\n- Status: draft\n", "accepted", "DR-S1", "", StatusTwice},
		{"# T\n\nStatus: Superseded\n\n- Status: Accepted\n", "Accepted", "DR-S2", "", StatusTwice},
		{"# T\n\nStatus: Superseded\nStatus: Accepted\n", "Superseded", "DR-S3", "", StatusTwice},
		{"# T\n\n- Status: Accepted\n\n## Status\n\nOn hold\n", "Accepted", "DR-S2", "", StatusTwice},
		// YAML that does not parse (DR-S9).
		{"---\ntitle: ADR-1: Use a queue\nstatus: rejected\n---\n# T\n", "", "DR-S9", "", StatusBadYAML},
		{"---\ntitle: ADR-1: Use a queue\nstatus: rejected\n---\n# T\n- Status: Accepted\n", "", "DR-S9", "", StatusBadYAML},
		{"---\ntitle: ADR-1: Use a queue\n---\n# T\n- Status: Accepted\n", "Accepted", "DR-S2", Accepted, ""},
		{"---\ntitle: ADR-1: Use a queue\n---\n# T\n", "", "DR-S9", "", StatusBadYAML},
		// Brackets, lists and tags (DR-S7).
		{"---\nstatus: [accepted]\n---\n# T\n", "accepted", "DR-S1", Accepted, ""},
		{"---\nstatus: [proposed, accepted]\n---\n# T\n", "", "DR-S7", "", StatusUnfilled},
		{"# T\n\nStatus: [Accepted]\n", "[Accepted]", "DR-S3", "", StatusOwnWords},
		{"# T\n\nStatus: [proposed, accepted or rejected]\n", "", "DR-S7", "", StatusUnfilled},
		{"# T\n\nStatus: [your status]\n", "", "DR-S7", "", StatusUnfilled},
		{"# T\n\nStatus: <span class=\"ok\">Accepted</span>\n", "Accepted", "DR-S3", Accepted, ""},
		// Text that goes on in the next line (DR-S2, DR-S3).
		{"# T\n\nStatus: Accepted\n(superseded by ADR-2)\n", "Accepted (superseded by ADR-2)", "DR-S3", "", StatusOwnWords},
		{"# T\n\n- Status: Accepted\nuntil the new queue is live\n", "Accepted until the new queue is live", "DR-S2", "", StatusOwnWords},
		{"# T\n\nStatus: Accepted\nNote: obsolete\n", "Accepted Note: obsolete", "DR-S3", "", StatusOwnWords},
		{"# T\n\nStatus: Superseded\nby ADR-2\n\nMore\n", "Superseded by ADR-2", "DR-S3", Superseded, ""},
		{"# T\n\nstatus: accepted\ndate: 2025-01-01\nDecided by: us\n", "accepted", "DR-S3", Accepted, ""},
		// Items and examples inside others.
		{"# T\n\n- Builds on: ADR-2\n  - Status: Rejected\n", "", "DR-S8", "", NoStatus},
		{"# T\n\n- Builds on: ADR-2\n\n  Status: Rejected\n", "", "DR-S8", "", NoStatus},
		{"# T\n\nWrite it so:\n\n    Status: Rejected\n    - Status: Rejected\n", "", "DR-S8", "", NoStatus},
		{"# T\n\n## Status\n\n    Rejected\n\nAccepted\n", "Accepted", "DR-S5", Accepted, ""},
		// Code marks.
		{"# T\n\nWrite `<!--` first.\n\nStatus: accepted\n", "accepted", "DR-S3", Accepted, ""},
		{"# T\n\n- ```sh\n  # run\n  ```\n\nStatus: accepted\n", "accepted", "DR-S3", Accepted, ""},
		{"# T\n\n> ```\n> Status: rejected\n> ```\n\nStatus: accepted\n", "accepted", "DR-S3", Accepted, ""},
		{"# T\n\n- **Status**: Accepted\n", "Accepted", "DR-S2", Accepted, ""},
		{"# T\n\n* __Status:__ **Draft**\n", "Draft", "DR-S2", Proposed, ""},
		{"# T\n\n- Status: Accepted,\n  for now\n", "Accepted, for now", "DR-S2", "", StatusOwnWords},
		{"# T\n\nStatus: rejected\\\nDate: 2025-01-01\n", "rejected", "DR-S3", Rejected, ""},
		{"# T\n\nStatut : accepté\n", "accepté", "DR-S3", Accepted, ""},
		{"# T\n\n| | |\n|--|--|\n| **Status** | Accepted |\n", "Accepted", "DR-S4", Accepted, ""},
		{"# T\n\n| Status | Accepted |\n|--|--|\n", "Accepted", "DR-S4", Accepted, ""},
		{"# T\n\n| Status | Date |\n|--|--|\n| Accepted | 2025-01-01 |\n", "", "DR-S8", "", NoStatus},
		{"# T\n\n## Status\n\nAccepted\n\n## Context\n", "Accepted", "DR-S5", Accepted, ""},
		{"# T\n\n## État\n\nRemplacé\n", "Remplacé", "DR-S5", Superseded, ""},
		{"# T\n\n## Status\n\nAccepted\n\nWe start in May.\n", "Accepted", "DR-S5", Accepted, ""},
		// Further lines (DR-M3).
		{"# T\n\n## Status\n\nAccepted\n\n2025-01-02\n\nSupersedes [2](0002-b.md)\n", "Accepted", "DR-S5", Accepted, ""},
		{"# T\n\n## Status\n\nAccepted\n\nSupersedes ADR-2 and is obsolete\n", "Accepted", "DR-S5", "", StatusSaysMore},
		{"# T\n\n## Status\n\nAccepted\n\nThis decision is no longer in force.\n", "Accepted", "DR-S5", "", StatusSaysMore},
		{"# T\n\n## Status\n\nAccepted\n\nObsolete since 2025-01-02\n", "Accepted", "DR-S5", "", StatusSaysMore},
		{"# T\n\n## Status\n\nAccepted\n\nIt doesn't hold for the API\n", "Accepted", "DR-S5", "", StatusSaysMore},
		{"# T\n\n## Status\n\nAccepted\nuntil 2027\n", "Accepted until 2027", "DR-S5", "", StatusOwnWords},
		// A list of boxes counts by the only one that is ticked.
		{"# T\n\n## Status\n\n- [ ] Proposed\n- [x] Implemented\n", "Implemented", "DR-S5", "", StatusOwnWords},
		{"# T\n\n## Status\n\n- [ ] Proposed\n- [X] Accepted\n- [ ] Rejected\n", "Accepted", "DR-S5", Accepted, ""},
		{"# T\n\n## Status\n\n- [ ] Accepted\n", "", "DR-S7", "", StatusUnfilled},
		{"# T\n\n## Status\n\n- [x] Proposed\n- [x] Accepted\n", "", "DR-S7", "", StatusUnfilled},
		{"# T\n\n## Status\n\nAccepted\n\nAmended by [2](0002-b.md)\n", "Accepted", "DR-S5", "", StatusSaysMore},
		{"# T\n\n## Context\n\n## Status\n\nThe field of the object\n", "", "DR-S8", "", NoStatus},
		{"# T\n\n## Status\n\n## Context\n", "", "DR-S8", "", NoStatus},
		{"# T\n\n- Status:\n", "", "DR-S7", "", StatusEmpty},
		{"# T\n\n- Status: {proposed | accepted}\n", "", "DR-S7", "", StatusUnfilled},
		{"# T\n\n- Status: proposed | accepted | rejected\n", "", "DR-S7", "", StatusUnfilled},
		{"# T\n\n- Status: provisional|implementable|implemented\n", "", "DR-S7", "", StatusUnfilled},
		{"# T\n\nThe status: accepted\n", "", "DR-S8", "", NoStatus},
		// A further line that ends the decision, or names another record in
		// a way that no row reads.
		{"# T\n\n## Status\n\nAccepted\n\nRolled back in May\n", "Accepted", "DR-S5", "", StatusSaysMore},
		{"# T\n\n## Status\n\nAccepted\n\nRevoked\n", "Accepted", "DR-S5", "", StatusSaysMore},
		{"# T\n\n## Status\n\nAccepted\n\nRescinded by the board\n", "Accepted", "DR-S5", "", StatusSaysMore},
		{"# T\n\n## Status\n\nAccepted\n\nReopened\n", "Accepted", "DR-S5", "", StatusSaysMore},
		{"# T\n\n## Status\n\nAccepted\n\nUnder review again\n", "Accepted", "DR-S5", "", StatusSaysMore},
		{"# T\n\n## Status\n\nAccepted\n\nAbgelöst durch ADR-2\n", "Accepted", "DR-S5", "", StatusSaysMore},
		{"# T\n\n## Status\n\nAccepted\n\nNicht mehr gültig\n", "Accepted", "DR-S5", "", StatusSaysMore},
		{"# T\n\n## Status\n\nAccepted\n\nTidak berlaku, lihat ADR-2\n", "Accepted", "DR-S5", "", StatusSaysMore},
		{"# T\n\n## Status\n\nAccepted\n\nVervangen door [2](0002-b.md)\n", "Accepted", "DR-S5", "", StatusSaysMore},
		{"# T\n\n## Status\n\nAccepted\n\nSee ADR-2\n", "Accepted", "DR-S5", Accepted, ""},
		{"# T\n\n## Status\n\nAccepted\n\nSee also [the queue](0002-b.md).\n", "Accepted", "DR-S5", Accepted, ""},
		{"# T\n\n## Status\n\nAccepted\n\nRelated to ADR-2 and ADR-3\n", "Accepted", "DR-S5", Accepted, ""},
		{"# T\n\n## Status\n\nAccepted\n\nExtended by ADR-2\n", "Accepted", "DR-S5", Accepted, ""},
		{"# T\n\n## Status\n\nAccepted\n\nAlso see [2. Queue](0002-b.md)\n", "Accepted", "DR-S5", Accepted, ""},
		{"# T\n\n## Status\n\nAccepted\n\nBuilds on [2](0002-b.md)\n", "Accepted", "DR-S5", Accepted, ""},
		{"# T\n\n## Status\n\nAccepted\n\n[#12](https://example.org/12)\n", "Accepted", "DR-S5", Accepted, ""},
		{"# T\n\n## Status\n\nAccepted\n\nSupersedes ADR-2, ADR-3\n", "Accepted", "DR-S5", Accepted, ""},
		// Tags around a part of the status (DR-S7 only for a template's).
		{"# T\n\nStatus: <del>Accepted</del> Superseded by ADR-2\n", "~~Accepted~~ Superseded by ADR-2", "DR-S3", "", StatusOwnWords},
		{"# T\n\nStatus: <span>Accepted</span> (2025-01-02)\n", "Accepted (2025-01-02)", "DR-S3", Accepted, ""},
		{"# T\n\nStatus: <proposed | accepted>\n", "", "DR-S7", "", StatusUnfilled},
		{"# T\n\nStatus: <proposed> | <accepted>\n", "", "DR-S7", "", StatusUnfilled},
	} {
		if got := record(t, "adr/0001-a.md", c.text).Status; got.Text != c.status || got.Row != c.row || got.Meaning != c.meaning || got.Reason != c.reason {
			t.Errorf("%q: %+v", c.text, got)
		}
	}
	got := Read(input("keps/a/1-b/README.md", "# B\n\n- Status: draft\n", "keps/a/1-b/kep.yaml", "title: B\nstatus: accepted\n")).Records[0].Status
	bad := Read(input("keps/a/1-b/README.md", "# B\n\n- Status: draft\n", "keps/a/1-b/kep.yaml", "title: a: b\nstatus: accepted\n")).Records[0].Status
	if bad.Text != "" || bad.Reason != StatusBadYAML {
		t.Errorf("kep.yaml that does not parse: %+v", bad)
	}
	if got.Text != "accepted" || got.Row != "DR-S6" || got.File != "keps/a/1-b/kep.yaml" || got.Line != 2 {
		t.Errorf("kep.yaml: %+v", got)
	}
}

// TestMeaning: rows DR-M1, DR-M2 and DR-M4.
func TestMeaning(t *testing.T) {
	for _, c := range []struct {
		status string
		want   Meaning
		row    string
	}{
		{"Accepted", Accepted, "DR-M1"},
		{"approved.", Accepted, "DR-M1"},
		{"✅ Accepted", Accepted, "DR-M1"},
		{"Superceded", Superseded, "DR-M1"},
		{"Accepted 2025-01-02", Accepted, "DR-M2"},
		{"Accepted on 2025-01-02", Accepted, "DR-M2"},
		{"Accepted (delegated review, 2025-01-02; released in v0.4.3)", Accepted, "DR-M2"},
		{"Accepted ([#12](https://example.org/12))", Accepted, "DR-M2"},
		{"Superseded by [ADR 7](0007-a.md)", Superseded, "DR-M2"},
		{"superseded by ADR-0007 and ADR-0008 (2025-01-02)", Superseded, "DR-M2"},
		{"superseded by ADR: 2025-01-02-queue.md", Superseded, "DR-M2"},
		{"Remplacé par [7](0007-a.md)", Superseded, "DR-M2"},
		{"Accepted by lazy review", "", "DR-M4"},
		{"Accepted, team review 2025-01-02", "", "DR-M4"},
		{"Accepted (lazy review)", Accepted, "DR-M2"},
		{"Accepted [#12](https://example.org/12)", Accepted, "DR-M2"},
		{"Accepted pending review", "", "DR-M4"},
		{"Accepted (pending review)", "", "DR-M4"},
		{"Approved, awaiting review", "", "DR-M4"},
		{"❌ Accepted", "", "DR-M4"},
		{"[ ] Accepted", "", "DR-M4"},
		{"Superseded ADR-2", "", "DR-M4"},
		{"Superseded [ADR 7](0007-a.md)", "", "DR-M4"},
		{"Superseded #7", "", "DR-M4"},
		{"Accepted, with one part replaced by ADR-0007", "", "DR-M4"},
		{"Accepted (expired 2025-01-02)", "", "DR-M4"},
		{"Accepted until 2025-01-02", "", "DR-M4"},
		{"superseded in part by ADR-0007", "", "DR-M4"},
		{"~~Proposed~~ Accepted", "", "DR-M4"},
		{"Not accepted", "", "DR-M4"},
		{"Proposed / discussed", "", "DR-M4"},
		{"implemented", "", "DR-M4"},
		{"1.0", "", "DR-M4"},
		// A finished review in brackets.
		{"Accepted (developer review)", Accepted, "DR-M2"},
		{"Accepted (developer review, 2026-11-20)", Accepted, "DR-M2"},
		{"Accepted (tech lead review 2026-11-20)", Accepted, "DR-M2"},
		{"Accepted (security review, 2026-11-20)", Accepted, "DR-M2"},
		{"Accepted (security review on 2026-11-20)", Accepted, "DR-M2"},
		{"Accepted (delegated review, 2025-01-02; released in v0.4.3)", Accepted, "DR-M2"},
		{"Accepted (released in v0.4.3; security review, 2026-11-20)", Accepted, "DR-M2"},
		{"Accepted (developer review, 2026-11-20).", Accepted, "DR-M2"},
		// One that is not finished, or may not be.
		{"Accepted (pending review)", "", "DR-M4"},
		{"Accepted (pending developer review)", "", "DR-M4"},
		{"Accepted (awaiting team review)", "", "DR-M4"},
		{"Accepted (not yet reviewed)", "", "DR-M4"},
		{"Accepted (no developer review)", "", "DR-M4"},
		{"Accepted (needs security review)", "", "DR-M4"},
		{"Accepted (under review)", "", "DR-M4"},
		{"Accepted (in peer review)", "", "DR-M4"},
		{"Accepted (after developer review)", "", "DR-M4"},
		{"Accepted (before team review)", "", "DR-M4"},
		{"Accepted (until developer review)", "", "DR-M4"},
		{"Accepted (until 2026-11-20)", "", "DR-M4"},
		{"Accepted (subject to legal review)", "", "DR-M4"},
		{"Accepted (failed security review)", "", "DR-M4"},
		{"Accepted (partial developer review)", "", "DR-M4"},
		{"Accepted (partially)", "", "DR-M4"},
		{"Accepted (security review)", "", "DR-M4"},
		{"Accepted (developer review pending)", "", "DR-M4"},
		{"Accepted (developer review, pending)", "", "DR-M4"},
		{"Accepted (developer review required)", "", "DR-M4"},
		{"Accepted (developer review?)", "", "DR-M4"},
		{"Accepted (developer review 2)", "", "DR-M4"},
		{"Accepted (review)", "", "DR-M4"},
		{"Accepted (developer review, 2026-11-20) for the API", "", "DR-M4"},
		{"Accepted (security review; released in v0.4.3)", "", "DR-M4"},
		{"Accepted (developer review, 2026-11-20", "", "DR-M4"},
		{"Accepted, developer review", "", "DR-M4"},
		{"Accepted, security review, 2026-11-20", "", "DR-M4"},
		{"Proposed (developer review, 2026-11-20)", Proposed, "DR-M2"},
	} {
		if got, row := meaning(c.status); got != c.want || row != c.row {
			t.Errorf("%q: %q %s, want %q %s", c.status, got, row, c.want, c.row)
		}
	}
}

// TestDate: rows DR-D1 to DR-D7.
func TestDate(t *testing.T) {
	const name = "adr/0001-a.md"
	for _, c := range []struct {
		path, text, date, label, day, row string
		reason                            Reason
	}{
		{name, "---\ndate: 2025-01-02\n---\n# T\n- Date: 2025-01-03\n", "2025-01-02", "date", "2025-01-02", "DR-D1", ""},
		{name, "# T\n- Start Date: 2025-01-03\n", "2025-01-03", "Start Date", "2025-01-03", "DR-D2", ""},
		{name, "# T\n**Date:** 2025-01-03\n", "2025-01-03", "Date", "2025-01-03", "DR-D3", ""},
		{name, "# T\nDate: 03/04/2025\n", "03/04/2025", "Date", "", "DR-D3", DateOtherForm},
		{name, "# T\nDate: 2025-13-40\n", "2025-13-40", "Date", "", "DR-D3", DateOtherForm},
		{name, "# T\n- Date: YYYY-MM-DD\n", "", "", "", "DR-D7", NoDate},
		{name, "# T\n\n## Context\n\nDate: 2025-01-03\n", "", "", "", "DR-D7", NoDate},
		{"adr/2025-01-04-a.md", "# T\n", "2025-01-04", "", "2025-01-04", "DR-D5", DateFromName},
		{"adr/20250104-a.md", "# T\n- Date: 2025-01-03\n", "2025-01-03", "Date", "2025-01-03", "DR-D2", ""},
	} {
		if got := record(t, c.path, c.text).Date; got.Text != c.date || got.Label != c.label || got.Day != c.day || got.Row != c.row || got.Reason != c.reason {
			t.Errorf("%q: %+v", c.text, got)
		}
	}
	got := Read(input("keps/a/1-b/README.md", "# B\n", "keps/a/1-b/kep.yaml", "creation-date: 2025-01-02\n")).Records[0].Date
	if got.Text != "2025-01-02" || got.Row != "DR-D4" || got.Label != "creation-date" {
		t.Errorf("kep.yaml: %+v", got)
	}
}

// TestRelations: rows DR-R1 to DR-R6.
func TestRelations(t *testing.T) {
	const at = "adr/0001-a.md"
	for _, c := range []struct{ text, want string }{
		{"# T\n- Status: Superseded by [2](0002-b.md)\n", "replaced_by adr/0002-b.md"},
		{"# T\n- Status: accepted, supersedes ADR-0002\n", "replaces adr/0002-b.md"},
		// The rest of the statement limits it (DR-R7).
		{"# T\n- Status: superseded by ADR-2 in part\n", "replaced_by part adr/0002-b.md"},
		{"# T\n- Status: superseded by ADR-2 (partially)\n", "replaced_by part adr/0002-b.md"},
		{"# T\n- Status: superseded by ADR-2 for the API only\n", "replaced_by part adr/0002-b.md"},
		{"# T\n- Status: superseded by ADR-2: the API only\n", "replaced_by part adr/0002-b.md"},
		{"# T\n- Status: superseded by ADR-2. Section 3 stays.\n", "replaced_by part adr/0002-b.md"},
		{"# T\n- Status: accepted. Supersedes [ADR-2](0002-b.md) §1, for some collections.\n", "replaces part adr/0002-b.md"},
		{"# T\n- Status: accepted. Supersedes [section 1 of ADR-2](0002-b.md)\n", "replaces part adr/0002-b.md"},
		{"# T\n- Status: accepted. Supersedes [ADR-2](0002-b.md#section-1)\n", "replaces part adr/0002-b.md"},
		{"# T\n- Status: accepted\n- Supersedes: ADR-2 (the API)\n", "replaces part adr/0002-b.md"},
		{"# T\n- Status: superseded by ADR-2 - the queue is gone. Only its name stays in use.\n", "replaced_by adr/0002-b.md"},
		{"# T\n- Status: amended by ADR-2: the API only\n", "amended_by adr/0002-b.md"},
		{"# T\n- Status: superseded by ADR-2 (2025-01-02)\n", "replaced_by adr/0002-b.md"},
		{"# T\n- Status: superseded by ADR-2 on 2025-01-02. See there.\n", "replaced_by adr/0002-b.md"},
		{"# T\n- Status: Accepted (supersedes ADR-2)\n", "replaces adr/0002-b.md"},
		{"# T\n- Status: supersedes ADR-2 and amends [3](0003-c.md)\n", "replaces adr/0002-b.md; amends adr/0003-c.md"},
		{"# T\n- Status: amends 0002-b.md, 0003-c.md, and 3-d.md\n", "amends adr/0002-b.md; amends adr/0003-c.md; amends adr/3-d.md"},
		{"# T\n- Status: superseded by ADR-2, 0003-c.md stays\n", "replaced_by part adr/0002-b.md"},
		// Statements that do not hold yet.
		{"# T\n- Status: superseded by ADR-2 once that is accepted\n", ""},
		{"# T\n- Status: accepted\n- Superseded by: ADR-2 (if accepted)\n", ""},
		{"# T\n- Status: superseded by ADR-2: used if a queue is there\n", "replaced_by adr/0002-b.md"},
		// Statements about something else.
		{"# T\n- Status: The storage part is superseded by [ADR-2](0002-b.md)\n", ""},
		{"# T\n- Status: The storage part, superseded by ADR-2\n", ""},
		{"# T\n- Status: [3](0003-c.md) supersedes [2](0002-b.md)\n", ""},
		{"# T\n- Status: [2](0002-b.md) replaces the storage part\n", ""},
		{"# T\n- Status: ADR-3: superseded by ADR-2\n", ""},
		{"# T\n- Status: ADR-2 is superseded by this record\n", ""},
		{"# T\n- Status: Accepted until it is replaced by ADR-2\n", ""},
		{"# T\n- Status: hasn't been superseded by ADR-2\n", ""},
		{"# T\n- Status: should have been replaced by ADR-2\n", ""},
		{"# T\n- Status: superseded by ADR-9, which is superseded by ADR-2\n", "replaced_by part reference_missing"},
		{"# T\n\n## Status\n\nAccepted\n\n- [3](0003-c.md)\n  - superseded by ADR-2\n", ""},
		{"# T\n\n## Status\n\nAccepted\n\nADR-3:\n\n- superseded by ADR-2\n", ""},
		{"# T\n\n## Status\n\nAccepted\n\nADR-3 is\nsuperseded by ADR-2\n", ""},
		{"# T\n- Status: Accepted 2025-01-02, now superseded by ADR-2\n", "replaced_by adr/0002-b.md"},
		{"# T\n- Status: This ADR has been superseded by ADR-2\n", "replaced_by adr/0002-b.md"},
		{"# T\n- Status: ~~Accepted~~ Superseded by ADR-2\n", "replaced_by adr/0002-b.md"},
		{"# T\n- Status: Accepted. Update 2025-01-02: superseded by ADR-2\n", "replaced_by adr/0002-b.md"},
		{"# T\n\nStatus: Accepted\n(superseded by ADR-2)\n", "replaced_by adr/0002-b.md"},
		// A number of another series.
		{"# T\n- Status: accepted\n- Supersedes: RFC-2\n", "replaces reference_other_series"},
		{"# T\n- Status: superseded by ADR: 0002-b.md\n", "replaced_by adr/0002-b.md"},
		{"# T\n- Status: superseded by 0002-b.\n", "replaced_by adr/0002-b.md"},
		{"# T\n- Status: Superseded by ADR-2 and ADR-3\n", "replaced_by adr/0002-b.md; replaced_by reference_several"},
		{"# T\n- Status: partially superseded by ADR-2\n", "replaced_by part adr/0002-b.md"},
		{"# T\n- Status: superseded in part by ADR-2\n", "replaced_by part adr/0002-b.md"},
		{"# T\n\n## Status\n\nAccepted\n\nAmended by [2](./0002-b.md)\n", "amended_by adr/0002-b.md"},
		{"# T\n\n## Statut\n\nRemplacée par [2](0002-b.md)\n", "replaced_by adr/0002-b.md"},
		{"# T\n\n## Status\n\nAmended by [the second][2] and [Third]\n\n[2]: ./0002-b.md\n[third]: 0003-c.md\n", "amended_by adr/0002-b.md; amended_by adr/0003-c.md"},
		{"# T\n- Status: superseded by 0005-é.md\n", "replaced_by reference_missing"},
		{"# T\n- Status: accepted\n- Supersedes: ADR-2\n", "replaces adr/0002-b.md"},
		{"# T\n- Status: accepted\n- Supersedes: none\n", ""},
		{"---\nstatus: accepted\nreplaces: [ADR-2, 0009]\n---\n# T\n", "replaces adr/0002-b.md; replaces reference_missing"},
		{"# T\n- Status: will be superseded by ADR-2\n", ""},
		{"# T\n- Status: accepted, not superseded by ADR-2\n", ""},
		{"# T\n- Status: superseded by the new design\n", "replaced_by no_reference"},
		{"# T\n- Status: superseded by [this](https://example.org/2)\n", "replaced_by reference_outside"},
		{"# T\n- Status: superseded by [2](0002-renamed.md)\n", "replaced_by reference_missing"},
		{"# T\n- Status: superseded by ADR-1\n", "replaced_by reference_itself"},
		{"# T\n- Status: accepted\n\nThis supersedes ADR-2.\n", ""},
		// The rest of the record still holds.
		{"# T\n- Status: Superseded by ADR-2. The rest of this record stands.\n", "replaced_by part adr/0002-b.md"},
		{"# T\n- Status: accepted, supersedes ADR-2; the rest stays\n", "replaces part adr/0002-b.md"},
		{"# T\n- Status: superseded by ADR-2. Otherwise this record holds.\n", "replaced_by part adr/0002-b.md"},
		{"# T\n- Status: superseded by ADR-2. Apart from the queue it holds.\n", "replaced_by part adr/0002-b.md"},
		{"# T\n- Status: remplacé par ADR-2. Le reste est en vigueur.\n", "replaced_by part adr/0002-b.md"},
		{"# T\n- Status: superseded by ADR-2 (REST API)\n", "replaced_by part adr/0002-b.md"},
		{"# T\n- Status: superseded by ADR-2. REST came later.\n", "replaced_by adr/0002-b.md"},
		{"# T\n- Status: superseded by [ADR-2: what stays in the REST API](0002-b.md)\n", "replaced_by adr/0002-b.md"},
		// "It" is this record only when nothing else was spoken of.
		{"# T\n- Status: Accepted. See [ADR-3](0003-c.md). It supersedes ADR-2.\n", ""},
		{"# T\n- Status: Accepted. The new design is ready. It supersedes ADR-2.\n", ""},
		{"# T\n- Status: Amended by [3](0003-c.md). It replaces section 2.\n", "amended_by adr/0003-c.md"},
		{"# T\n\n## Status\n\nAccepted\n\nSee [ADR-3](0003-c.md).\n\nIt supersedes ADR-2.\n", ""},
		{"# T\n\n## Statut\n\nAccepté\n\nVoir [3](0003-c.md).\n\nElle remplace ADR-2.\n", ""},
		{"# T\n- Status: Accepted 2025-01-02. It supersedes ADR-2.\n", "replaces adr/0002-b.md"},
		{"# T\n\n## Status\n\nAccepted\n\nIt has been superseded by ADR-2.\n", "replaced_by adr/0002-b.md"},
		// "None" in other forms states nothing.
		{"# T\n- Status: accepted\n- Superseded by: —\n", ""},
		{"# T\n- Status: accepted\n- Superseded by: None yet\n", ""},
		{"# T\n- Status: accepted\n- Superseded by: nothing\n", ""},
		{"# T\n- Status: accepted\n- Superseded by: no\n", ""},
		{"# T\n- Status: accepted\n- Supersedes: n/a (first record, 2025-01-02)\n", ""},
		{"# T\n- Status: accepted\n- Superseded by: ADR-XXXX\n", ""},
		{"# T\n- Status: accepted\n- Superseded by: aucun\n", ""},
		{"# T\n- Status: accepted\n- Superseded by: not replaced in 2025\n", ""},
		{"# T\n- Status: accepted\n- Superseded by: ~~ADR-2~~\n", ""},
		{"# T\n- Status: accepted\n- Superseded by: the design of 2025\n", "replaced_by no_reference"},
		{"---\nstatus: accepted\nsuperseded_by: no\nreplaces: [none yet, ADR-XXXX]\n---\n# T\n", ""},
		{"---\nstatus: accepted\nsuperseded_by: gone.md\n---\n# T\n", "replaced_by reference_missing"},
		// A condition behind the mark that ends the statement.
		{"# T\n- Status: superseded by ADR-2 - once accepted\n", ""},
		{"# T\n- Status: superseded by ADR-2. Not yet in effect.\n", ""},
		{"# T\n- Status: superseded by ADR-2 (pending)\n", ""},
		{"# T\n- Status: superseded by ADR-2; until then this holds\n", ""},
		{"# T\n- Status: superseded by ADR-2. If you need the old queue, read on.\n", "replaced_by adr/0002-b.md"},
		{"# T\n- Status: superseded by ADR-2. When mail grew, one queue was too slow.\n", "replaced_by adr/0002-b.md"},
		// A replacement that is only planned.
		{"# T\n- Status: superseded by ADR-2 (proposed)\n", ""},
		{"# T\n- Status: superseded by ADR-2 (draft)\n", ""},
		{"# T\n- Status: superseded by ADR-2 (planned)\n", ""},
		{"# T\n- Status: superseded by ADR-2 as soon as that is accepted\n", ""},
		{"# T\n- Status: superseded by ADR-2 after ADR-2 is accepted\n", ""},
		{"# T\n- Status: superseded by ADR-2 in the future\n", ""},
		{"# T\n- Status: superseded by ADR-2, provided it is accepted\n", ""},
		{"# T\n- Status: superseded by ADR-2, which should be accepted\n", ""},
		{"# T\n- Status: accepted\n- Superseded by: ADR-2 (draft)\n", ""},
		{"# T\n- Status: accepted. Amends ADR-2 §6 (drafting as a draft feature)\n", "amends adr/0002-b.md"},
		{"# T\n- Status: superseded by ADR-2 which replaces the planned queue\n", "replaced_by part adr/0002-b.md"},
		// Struck out.
		{"# T\n- Status: ~~Superseded by ADR-2~~ Accepted\n", ""},
		{"# T\n- Status: ~~Superseded by [2](0002-b.md)~~ Superseded by [3](0003-c.md)\n", "replaced_by adr/0003-c.md"},
		{"# T\n- Status: <del>Superseded by ADR-2</del> Accepted\n", ""},
		// A sentence that goes on after a mark of emphasis.
		{"# T\n\n## Status\n\nAccepted\n\nThe storage part is\n**superseded by** [ADR-2](0002-b.md)\n", ""},
		{"# T\n\n## Status\n\nAccepted\n\nThe storage part is\n_superseded by_ ADR-2\n", ""},
		{"# T\n\n## Status\n\nAccepted\n\n**Superseded by** ADR-2\n", "replaced_by adr/0002-b.md"},
		// Records beside other references.
		{"# T\n- Status: Superseded by ADR-2, see PR #45\n", "replaced_by adr/0002-b.md"},
		{"# T\n- Status: Superseded by ADR-2 (see #45)\n", "replaced_by adr/0002-b.md"},
		{"# T\n- Status: Superseded by ADR-2, see [the issue](https://example.org/45).\n", "replaced_by adr/0002-b.md"},
		{"# T\n- Status: Superseded by ADR-2, see section 3\n", "replaced_by part adr/0002-b.md"},
		{"# T\n- Status: Superseded by ADR-2, see what still holds\n", "replaced_by part adr/0002-b.md"},
		{"# T\n- Status: Supersedes ADR-2, 9 and 10\n", "replaces adr/0002-b.md; replaces reference_missing; replaces reference_missing"},
		{"# T\n- Status: Supersedes ADR-2 and 9\n", "replaces adr/0002-b.md; replaces reference_missing"},
		{"# T\n- Status: Supersedes ADR-2, 2025\n", "replaces part adr/0002-b.md"},
		{"# T\n- Status: Supersedes ADR-2, 9 of its rules\n", "replaces part adr/0002-b.md"},
		{"# T\n- Status: Supersedes ADR-2 and 9 May\n", "replaces part adr/0002-b.md"},
		{"# T\n- Status: Supersedes ADR-2/ADR-9\n", "replaces adr/0002-b.md; replaces reference_missing"},
		{"# T\n- Status: Superseded by ADR-2 and 0003-c.md builds on it\n", "replaced_by part adr/0002-b.md"},
		{"# T\n- Status: Superseded by ADR-2 and 0003-c.md in part\n", "replaced_by part adr/0002-b.md; replaced_by part adr/0003-c.md"},
		{"# T\n- Status: Superseded by ADR-2 and 0003-c.md (2025-01-02)\n", "replaced_by adr/0002-b.md; replaced_by adr/0003-c.md"},
	} {
		res := Read(input(at, c.text, "adr/0002-b.md", "", "adr/0003-c.md", "", "adr/3-d.md", "", "other/adr/0002-x.md", "", "rfcs/0002-y.md", ""))
		var got []string
		for _, r := range res.Records[0].Relations {
			s := r.Kind
			if r.Partial {
				s += " part"
			}
			if r.Partial == (r.Text == "") {
				t.Errorf("%q: part %v with the text %q", c.text, r.Partial, r.Text)
			}
			got = append(got, s+" "+r.Target+string(r.Reason))
		}
		if s := strings.Join(got, "; "); s != c.want {
			t.Errorf("%q: %q, want %q", c.text, s, c.want)
		}
	}
	const name = "0002-[superseded]-b.md"
	for target, want := range map[string]string{`0002-\[superseded\]-b.md`: "adr/" + name, "0002-%5Bsuperseded%5D-b.md": "adr/" + name} {
		if got := Read(input(at, "# T\n- Status: superseded by [2]("+target+")\n", "adr/"+name, "")).Records[0].Relations; len(got) != 1 || got[0].Target != want {
			t.Errorf("%s: %+v", target, got)
		}
	}
	// A file name says more about the series than the folder's name.
	if got := Read(input("docs/rfcs/ADR-1-a.md", "# T\n- Supersedes: ADR-2\n- Amends: RFC-2\n", "docs/rfcs/ADR-2-b.md", "")).Records[0].Relations; len(got) != 2 || got[0].Target != "docs/rfcs/ADR-2-b.md" || got[1].Reason != ReferenceSeries {
		t.Errorf("series: %+v", got)
	}
}

// TestNotInForce: row DR-R8. What a record that is not accepted says about
// another one changes nothing about that one.
func TestNotInForce(t *testing.T) {
	const older = "# T\n- Status: accepted\n"
	for _, c := range []struct {
		text, kind string
		holds      bool
	}{
		{"# T\n- Status: Accepted\n- Supersedes: ADR-2\n", EdgeReplaces, true},
		{"# T\n- Status: Proposed\n- Supersedes: ADR-2\n", EdgeReplaces, false},
		{"# T\n- Status: Rejected\n- Supersedes: ADR-2\n", EdgeReplaces, false},
		{"# T\n- Status: Draft\n- Amends: ADR-2\n", EdgeAmends, false},
		{"# T\n- Status: Proposed, supersedes ADR-2\n", EdgeReplaces, false},
		{"# T\n- Status: Accepted, supersedes ADR-2\n", EdgeReplaces, true},
		{"# T\n- Status: In review\n- Supersedes: ADR-2\n", EdgeReplaces, false},
		{"# T\n- Status: provisional\n- Supersedes: ADR-2\n", EdgeReplaces, false},
		{"# T\n- Status: Withdrawn\n- Supersedes: ADR-2\n", EdgeReplaces, false},
		{"# T\n- Status: Implemented\n- Supersedes: ADR-2\n", EdgeReplaces, true},
		{"# T\n- Supersedes: ADR-2\n", EdgeReplaces, true},
		{"# T\n\n## Status\n\nProposed\n\nSupersedes ADR-2\n", EdgeReplaces, false},
		{"# T\n\n## Status\n\nAccepted\n\nSupersedes ADR-2\n", EdgeReplaces, true},
		// Other words of an accepted record.
		{"# T\n- Status: Accepted. Supersedes ADR-2. The rejected option was not cheaper.\n", EdgeReplaces, true},
		{"# T\n- Status: Accepted pending review\n- Supersedes: ADR-2\n", EdgeReplaces, false},
		{"# T\n- Status: Implemented, first proposed in May\n- Supersedes: ADR-2\n", EdgeReplaces, false},
		{"---\nstatus: accepted\n---\n# T\n- Status: draft\n- Supersedes: ADR-2\n", EdgeReplaces, false},
		{"# T\n\n## Status\n\nAccepted\n\nUnder review again\n\nSupersedes ADR-2\n", EdgeReplaces, false},
		{"# T\n\n## Status\n\nAccepted\n\nExcept for the rejected mails\n\nSupersedes ADR-2\n", EdgeReplaces, true},
		// Stated by the older record itself.
		{"# T\n- Status: Proposed\n- Superseded by: ADR-2\n", EdgeReplaces, true},
	} {
		in := input("adr/0001-a.md", c.text, "adr/0002-b.md", older)
		_, edges, _ := Link(LinkInput{Files: in.Files})
		n := 0
		for _, e := range edges {
			if e.Kind == c.kind {
				n++
			}
		}
		if (n == 1) != c.holds || n > 1 {
			t.Errorf("%q: %d edges of %s, want one: %v", c.text, n, c.kind, c.holds)
		}
		r := Read(in).Records[0].Relations
		if len(r) != 1 || r[0].Target != "adr/0002-b.md" || (r[0].Reason == RecordNotInForce) == c.holds {
			t.Errorf("%q: %+v", c.text, r)
		}
	}
}

// TestMentions: rows DR-N1 to DR-N7.
func TestMentions(t *testing.T) {
	in := input("p/docs/adr/0001-a.md", "", "p/docs/adr/0002-b.md", "", "p/src/x.ts", "", "src/x.ts", "", "p/src/y.ts", "", "deep/z.go", "", "deep/w.go", "", "far/w.go", "", "Dockerfile", "", "bin/quarry", "", "a/testdata/t.go", "", "p/docs/fr/adr/0001-a.md", "", "p/docs/fr/adr/0002-b.md", "",
		"p/docs/adr/ADR-20260828-queue.md", "", "gen/index.json", "", "config/app.yaml", "", "front/index.html", "", "deep/tool/config/set.yaml", "")
	in.Skipped = []string{"dist/", "logo.svg"}
	in.Routes = []Route{{Identity: "r1", Method: "GET", Path: "/api/a/:id"}, {Identity: "r2", Method: "DELETE", Path: "/api/a/{key}"}, {Identity: "r3", Method: "GET", Path: "/api/b"}, {Identity: "r4", Method: "GET", Path: "/api/b"}, {Identity: "r5", Method: "GET", Path: "/"}, {Identity: "r6", Method: "POST", Path: "/orders"}, {Identity: "r7", Method: "GET", Path: "/assets/*"}}
	in.Services = []Service{{Identity: "s1", Name: "cart", Folder: "services/cart"}, {Identity: "s2", Name: "mail", Folder: "a"}, {Identity: "s3", Name: "mail", Folder: "b"}, {Identity: "s4", Name: "front", Folder: ""}, {Identity: "s5", Name: "src", Folder: ""}}
	for _, c := range []struct{ text, want string }{
		{"[y](../../src/y.ts#L3)", "file DR-N1 fact p/src/y.ts"},
		{"[y](/p/src/y.ts)", "file DR-N1 fact p/src/y.ts"},
		{"`p/src/y.ts:12`", "file DR-N1 fact p/src/y.ts"},
		{"`src/y.ts`", "file DR-N1 fact p/src/y.ts"},
		{"`src/x.ts`", "file DR-N2 file_several"},
		{"`z.go`", "file DR-N2 inferred deep/z.go"},
		{"`w.go`", ""},
		{"`src/w.go`", "file DR-N3 file_missing"},
		{"`t.go` and `quarry`", ""},
		// Not certain which path is meant: nothing is stated.
		{"`src/.../y.ts`, `src/…/y.ts`, [y](../../src/.../gone.ts)", ""},
		{"`~/.m2/gone.xml`, `$HOME/src/gone.ts`, `@scope/src/gone.ts`, `node_modules/x/y.js`, `lodash/fp.js`", ""},
		{"`[y](../gone.md)`", ""},
		{"`/config/app.yaml` and `/src/gone.ts`", ""},
		{"`/deep/z.go`", "file DR-N2 inferred deep/z.go"},
		{"`index.json` and `other/config/app.yaml`", ""},
		{"`config/app.yaml`", "file DR-N1 fact config/app.yaml"},
		{"`tool/config/set.yaml` and `config/set.yaml` and `set.yaml`", "file DR-N2 inferred deep/tool/config/set.yaml"},
		{"`config/gone.yaml`", "file DR-N3 file_missing"},
		{"`config/x/gone.yaml`", ""},
		{"`ADR-20260828-queue`", "record DR-N4 inferred p/docs/adr/ADR-20260828-queue.md"},
		{"GET / POST /orders", "route DR-N5 inferred r6"},
		{"GET / is the start page", "route DR-N5 inferred r5"},
		{"GET /assets/\\*\\", "route DR-N5 inferred r7"},
		{"**GET /api/a/:id.** and *POST /orders*", "route DR-N5 inferred r1; route DR-N5 inferred r6"},
		{"`front` and `src` and `/services/cart`", ""},
		{"`/etc/app/a.json` and `example.org/a.json`", ""},
		{"`Dockerfile`", "file DR-N2 inferred Dockerfile"},
		{"`src/gone.ts` and [it](../gone.md)", "file DR-N3 file_missing; file DR-N3 file_missing"},
		{"`dist/app.js`, `Node.js`, `origin/main`, `src/*.ts`, `a b.go`", ""},
		{"src/y.ts and https://example.org/src/y.ts and ![y](../../src/y.ts)", ""},
		{"[b](0002-b.md) and `0002-b.md`", "record DR-N4 fact p/docs/adr/0002-b.md"},
		{"[a](0001-a.md), [top](#top), [fr](../fr/adr/0001-a.md)", ""},
		{"[fr](../fr/adr/0002-b.md)", "record DR-N4 fact p/docs/adr/0002-b.md"},
		{"GET /api/a/{id}.", "route DR-N5 inferred r1"},
		{"`GET /api/a/<id>?x=1`", "route DR-N5 inferred r1"},
		{"`POST /api/a/1`", "route DR-N5 route_missing"},
		{"`GET /api/b`", "route DR-N5 route_several"},
		{"`/api/a/:x`", "route DR-N6 inferred r1,r2"},
		{"`/api/none`, /api/a/:x and `/tmp`", ""},
		{"`cart`", "service DR-N7 inferred s1"},
		{"`services/cart/`", "service DR-N7 fact s1"},
		{"`mail`", "service DR-N7 service_several"},
		{"cart", ""},
		{"<!-- `cart` -->\n~~~\n`cart`\n~~~", ""},
	} {
		in.Files[0].Source = []byte("# T\n\n" + c.text + "\n")
		var got []string
		for _, m := range Read(in).Records[0].Mentions {
			got = append(got, m.Kind+" "+m.Row+" "+strings.TrimSpace(m.Provenance+" "+strings.Join(m.Targets, ",")+string(m.Reason)))
			if (m.Provenance == "inferred") != (m.Assumption != "" && m.Confidence == 0.3) || m.Line != 3 {
				t.Errorf("%q: %+v", c.text, m)
			}
		}
		if s := strings.Join(got, "; "); s != c.want {
			t.Errorf("%q: %q, want %q", c.text, s, c.want)
		}
	}
}

// TestDeclared: rows DR-A1 to DR-A3.
func TestDeclared(t *testing.T) {
	in := input("adr/0001-a.md", "# T\n", "adr/0002-b.md", "# T\n- Status: on hold\n", "adr/0003-c.md", "# T\n- Status:\n", "b/adr/0001-d.md", "# T\n")
	in.Accepted = []Declaration{{Folder: "adr", Line: 5}, {Folder: "ad", Line: 6}}
	res := Read(in)
	var got []string
	for _, r := range res.Records {
		got = append(got, fmt.Sprintf("%s %q %v", r.Status.Meaning, r.Status.Text, r.Status.Declared != nil))
	}
	want := []string{`accepted "" true`, ` "on hold" false`, ` "" false`, ` "" false`}
	if !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
	if !slices.Equal(res.Unused, in.Accepted[1:]) {
		t.Errorf("unused: %+v", res.Unused)
	}
	// A file that speaks of its status in any other form (DR-A4).
	for _, c := range []struct {
		name, text string
		reason     Reason
	}{
		{"0001-a.md", "# T\n\n## Context\n\nWe replace the old queue. HTTP status codes stay.\n\n## Decision\n\nRejected mails are kept.\n\n## Rejected options\n\nNone.\n", ""},
		{"0001-a.md", "# T\n\n## Status quo\n\nOne queue.\n", ""},
		{"0001-a.md", "# [superseded] T\n", StatusElsewhere},
		{"0001-superseded-a.md", "# T\n", StatusElsewhere},
		{"0001-a.md", "---\ntitle: ADR-1: Use a queue\nstatus: rejected\n---\n# T\n", StatusBadYAML},
		{"0001-a.md", "---\ntitle: ADR-1: Use a queue\n---\n# T\n", StatusBadYAML},
		{"0001-a.md", "# T\n\n> Status: Rejected\n", StatusElsewhere},
		{"0001-a.adoc", "= T\n:status: rejected\n", StatusElsewhere},
		{"0001-a.md", "# T\n\n## Status: Rejected\n", StatusElsewhere},
		{"0001-a.md", "# T\n\n## Context\n\n## Status\n\nRejected\n", StatusElsewhere},
		{"0001-a.md", "# T\n\n<table><tr><td>Status</td><td>Rejected</td></tr></table>\n", StatusElsewhere},
		{"0001-a.md", "# T\n\n## Status\n\n### Rejected\n", StatusElsewhere},
		{"0001-a.md", "# T\n\n## Context\n\nThe decision's status: rejected\n", StatusElsewhere},
		{"0001-a.md", "# T\n\n- Superseded by: ADR-2\n", StatusElsewhere},
		{"0001-a.md", "# T\n\n> Note: ADR-2 replaced\n> this one.\n\n## Context\n", StatusElsewhere},
		{"0001-a.md", "# T\n\n## Context\n\nThis no longer applies.\n", StatusElsewhere},
		{"0001-a.md", "# T\n\n## Context\n\n## Decision\n\n## Notes\n\nThis decision was\nabandoned.\n", StatusElsewhere},
		{"0001-a.md", "# T\n\n## Rejected\n", StatusElsewhere},
		// Not decided yet, said in the head.
		{"0001-a.md", "# T\n\nThis is a draft.\n", StatusElsewhere},
		{"0001-a.md", "# T\n\nWork in progress\n\n## Context\n", StatusElsewhere},
		{"0001-a.md", "# T\n\nProposed by the web team, open for comments.\n", StatusElsewhere},
		{"0001-a.md", "# T\n\nStill under discussion.\n", StatusElsewhere},
		{"0001-a.md", "# T\n\nTo be decided in May.\n", StatusElsewhere},
		{"0001-a.md", "# T\n\n**Proposed**\n", StatusElsewhere},
		{"0001-a.md", "# T\n\nThis record is proposed.\n", StatusElsewhere},
		{"0001-a.md", "# T\n\nThis is still a proposal.\n", StatusElsewhere},
		// "Proposal" as the kind of text, and what it proposes.
		{"0001-a.md", "# T\n\nThis is a proposal to send mail from a queue. The names proposed here are short.\n", ""},
		{"0001-a.md", "# T\n\nA new queue is proposed here. Also see Draft PR 45.\n", ""},
		{"0001-a.md", "# T\n\n- [Proposed queue](#proposed-queue)\n", ""},
		{"0001-a.md", "# T\n\nCeci est un brouillon.\n", StatusElsewhere},
		{"0001-a.md", "# T\n\nMail is sent from a queue.\n\n## Context\n\nThe first draft of the mail text was proposed in May.\n", ""},
		// A status label in another language.
		{"0001-a.md", "# T\n\nEstado: Rechazada\n", StatusElsewhere},
		{"0001-a.md", "# T\n\n## Estado\n\nRechazada\n", StatusElsewhere},
		{"0001-a.md", "# T\n\n- **Stato**: respinto\n", StatusElsewhere},
		{"0001-a.md", "# T\n\n状态：已废弃\n", StatusElsewhere},
		{"0001-a.md", "# T\n\n文档状态：已废弃\n", StatusElsewhere},
		{"0001-a.md", "# T\n\n## ステータス\n\n却下\n", StatusElsewhere},
		{"0001-a.md", "# T\n\n상태: 거부됨\n", StatusElsewhere},
		{"0001-a.md", "# T\n\nСтатус: отклонено\n", StatusElsewhere},
		// Front matter with another key.
		{"0001-a.md", "---\nstate: rejected\n---\n# T\n", StatusElsewhere},
		{"0001-a.md", "---\nstatut: rejeté\n---\n# T\n", StatusElsewhere},
		{"0001-a.md", "---\ndeprecated: true\n---\n# T\n", StatusElsewhere},
		{"0001-a.md", "---\ntags: [mail]\n---\n# T\n", ""},
		// A heading that says the record is over.
		{"0001-a.md", "# T\n\n## Context\n\n## Superseded by the new queue design\n", StatusElsewhere},
		{"0001-a.md", "# T\n\n## ⚠ Deprecated\n", StatusElsewhere},
		{"0001-a.md", "# T\n\n## Context\n\n## This record is withdrawn\n", StatusElsewhere},
		{"0001-a.md", "# T\n\n## Context\n\n## Alternatives considered and rejected\n", ""},
	} {
		res := Read(Input{Files: input("adr/"+c.name, c.text).Files, Accepted: []Declaration{{Folder: "adr"}}})
		if got := res.Records[0].Status; got.Reason != c.reason && c.reason != "" || (got.Meaning == Accepted) != (c.reason == "") || (got.Declared != nil) != (c.reason == "") {
			t.Errorf("declared, %s %q: %+v", c.name, c.text, got)
		}
	}
	// Another record replaces it.
	other := input("adr/0001-a.md", "# T\n", "adr/0002-b.md", "# T\n- Status: accepted\n- Supersedes: ADR-1\n")
	other.Accepted = []Declaration{{Folder: "adr"}}
	if got := Read(other).Records[0].Status; got.Meaning != "" || got.Reason != StatusReplaced || got.Row != "DR-A4" {
		t.Errorf("replaced by another record: %+v", got)
	}
	in.Accepted = []Declaration{{Folder: "."}, {Folder: "adr"}}
	if got := Read(in).Records[0].Status.Declared; got == nil || got.Folder != "adr" {
		t.Errorf("deepest folder: %+v", got)
	}
}

// TestDefault: forms no row covers are not read (row D).
func TestDefault(t *testing.T) {
	for _, text := range []string{
		"# T\n\n> Status: accepted\n",
		"# T\n\n## Status: accepted\n",
		"# T\n\nIts Status is accepted.\n",
		"# T\n\n## Context\n\n- Status: accepted\n- Date: 2025-01-01\n",
		"# T\n\n## Date\n\n2025-01-01\n",
	} {
		if got := record(t, "adr/0001-a.md", text); got.Status.Reason != NoStatus || got.Date.Reason != NoDate {
			t.Errorf("%q: %+v %+v", text, got.Status, got.Date)
		}
	}
	if res := Read(input("docs/design/0001-a.md", "# T\n- Status: accepted\n")); len(res.Records)+len(res.LeftOut) != 0 {
		t.Errorf("%+v", res)
	}
}

// TestReasons: every reason has a sentence.
func TestReasons(t *testing.T) {
	source, err := os.ReadFile("reasons.go")
	if err != nil {
		t.Fatal(err)
	}
	n := len(mentions.ReasonTexts)
	for _, m := range regexp.MustCompile(`Reason\s+= "([a-z_]+)"`).FindAllStringSubmatch(string(source), -1) {
		n++
		if ReasonTexts[Reason(m[1])] == "" {
			t.Errorf("%s has no text", m[1])
		}
	}
	if n != len(ReasonTexts) {
		t.Errorf("%d reasons, %d texts", n, len(ReasonTexts))
	}
}

// TestManyRecords: a repository with thousands of records is read in one
// pass, and odd texts never stop it.
func TestManyRecords(t *testing.T) {
	var pairs []string
	for i := range 3000 {
		pairs = append(pairs, fmt.Sprintf("docs/adr/%04d-r.md", i), fmt.Sprintf("# R %d\n\n- Status: superseded by ADR-%04d\n\n## Context\n\n%s", i, i+1, strings.Repeat("`src/a.go` [x](0001-r.md) ((( [[[ **\n", 100)))
	}
	pairs = append(pairs, "src/a.go", "", "docs/adr/9000-odd.md", "---\n: [\n---\n#\n|||\n`` ` ``\n- :\n\xff[](")
	start := time.Now()
	res := Read(input(pairs...))
	if len(res.Records) != 3000 || len(res.LeftOut) != 1 {
		t.Fatalf("%d records, left out %+v", len(res.Records), res.LeftOut)
	}
	if got := res.Records[5].Relations; len(got) != 1 || got[0].Target != "docs/adr/0006-r.md" {
		t.Errorf("%+v", got)
	}
	t.Logf("3000 records in %s", time.Since(start))
}

// TestLimits: row DR-F14. No file holds up the pass.
func TestLimits(t *testing.T) {
	const stated = "# T\n\n- Status: accepted\n"
	big := stated + strings.Repeat("x\n", maxSource/2)
	if res := Read(input("adr/0001-a.md", big, "adr/0002-b.md", stated)); len(res.Records) != 1 || len(res.LeftOut) != 1 || res.LeftOut[0] != (LeftOut{Path: "adr/0001-a.md", Row: "DR-F14", Reason: TooLarge}) {
		t.Errorf("large file: %d records, %+v", len(res.Records), res.LeftOut)
	}
	in := input("adr/0001-a.md", stated)
	in.Limit = -1
	if res := Read(in); len(res.Records) != 0 || len(res.LeftOut) != 1 || res.LeftOut[0].Reason != TimeLimit {
		t.Errorf("time: %+v", res)
	}
	d := parse("adr/0001-a.md", []byte(stated))
	if found, all := newLookup(in, nil, nil).mentions(d, func() bool { return true }); all || found != nil {
		t.Errorf("names: %v %v", found, all)
	}
	// Texts that took minutes: one item of many lines, brackets, one long line.
	for name, text := range map[string]string{
		"item":     "# T\n- a: b\n" + strings.Repeat("  x\n", 120_000),
		"section":  "# T\n\n## Status\n\na\n" + strings.Repeat("x\n", 200_000),
		"brackets": "# T\n\n" + strings.Repeat("[", 500_000) + "](",
		"it":       "# T\n\n## Status\n\n" + strings.Repeat("Accepted. It supersedes ADR-2.\n\n", 15_000),
		"phrases":  "# T\n\nStatus: " + strings.Repeat("supersedes ADR-2. ", 28_000),
		"struck":   "# T\n\nStatus: superseded by ~~" + strings.Repeat("a~~ ~~", 80_000),
		"nested":   "# T\n\n## Status\n\n- " + strings.Repeat("- x\n ", 100_000),
	} {
		start := time.Now()
		Read(input("adr/0001-a.md", text))
		if took := time.Since(start); took > 20*time.Second {
			t.Errorf("%s: %s", name, took)
		}
	}
}
