package outbound

import (
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/entry"
)

const contractDoc = "../../../docs/contract/claims/outbound-http.md"

// escapedPipe stands for "\|" while a table line is split into cells.
const escapedPipe = "\x00"

func docText(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(contractDoc)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}

// section returns the text under a heading, up to the next heading of the
// same or a higher level.
func section(t *testing.T, text, heading string) string {
	t.Helper()
	i := strings.Index(text, "\n"+heading+"\n")
	if i < 0 {
		t.Fatalf("claim document has no %q", heading)
	}
	s := text[i+len(heading)+2:]
	level := strings.Count(strings.Fields(heading)[0], "#")
	for _, m := range regexp.MustCompile(`(?m)^#+ `).FindAllStringIndex(s, -1) {
		if m[1]-m[0]-1 <= level {
			return s[:m[0]]
		}
	}
	return s
}

// tableRows returns the cells of a section's table rows, header and rule
// left out, with "\|" read as a literal pipe.
func tableRows(sec string) [][]string {
	var out [][]string
	for _, line := range strings.Split(sec, "\n") {
		if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "|---") {
			continue
		}
		line = strings.ReplaceAll(line, `\|`, escapedPipe)
		cells := strings.Split(strings.Trim(line, "|"), " | ")
		for i := range cells {
			cells[i] = strings.ReplaceAll(strings.TrimSpace(cells[i]), escapedPipe, "|")
		}
		out = append(out, cells)
	}
	if len(out) > 0 {
		out = out[1:]
	}
	return out
}

// codeList returns the backquoted items of a cell separated by ", ", or
// nil for "-".
func codeList(cell string) []string {
	if cell == "-" {
		return nil
	}
	var out []string
	for _, f := range strings.Split(cell, ", ") {
		out = append(out, strings.Trim(strings.TrimSpace(f), "`"))
	}
	return out
}

// checkRows compares a code table with a document table whose columns
// start id, version, and whose forms column is formsCol.
func checkRows(t *testing.T, name string, docs [][]string, code []Row, formsCol int) {
	t.Helper()
	if len(docs) != len(code) {
		t.Fatalf("%s: document has %d rows, code %d", name, len(docs), len(code))
	}
	for i, r := range code {
		d := docs[i]
		if d[0] != r.ID || d[1] != r.Version || !reflect.DeepEqual(codeList(d[formsCol]), r.Forms) {
			t.Errorf("%s row %d: document %s %s %v, code %s %s %v", name, i, d[0], d[1], codeList(d[formsCol]), r.ID, r.Version, r.Forms)
		}
		if r.Version != VersionFirst && r.Version != VersionLater {
			t.Errorf("%s: version %q", r.ID, r.Version)
		}
	}
}

// TestOutboundContract keeps the code tables and the claim document 1:1:
// ids, order, versions and forms of every table, the SI caps and
// assumptions, the project link rows, the assumption texts, the unplaced
// reasons and the added attributes; and checks that every value of the
// model is the form of exactly one row.
func TestOutboundContract(t *testing.T) {
	text := docText(t)
	contract := section(t, text, "## Claim contract")
	checkRows(t, "OB-A", tableRows(section(t, contract, "### URL arguments (OB-A)")), URLRows, 3)
	checkRows(t, "OB-E", tableRows(section(t, contract, "### Environment reads (OB-E)")), EnvRows, 3)
	checkRows(t, "OB-PY", tableRows(section(t, contract, "### Python clients (OB-PY)")), PythonRows, 3)
	checkRows(t, "OB-GO", tableRows(section(t, contract, "### Go clients (OB-GO)")), GoRows, 3)
	checkRows(t, "OB-RS", tableRows(section(t, contract, "### Rust clients (OB-RS)")), RustRows, 3)
	checkRows(t, "OB-TS", tableRows(section(t, contract, "### TypeScript server-side clients (OB-TS)")), TSRows, 3)
	checkRows(t, "default", tableRows(section(t, contract, "### Default row")), DefaultRows, 3)

	siDocs := tableRows(section(t, contract, "### Service identity (SI)"))
	var siRows []Row
	for _, r := range IdentityRows {
		siRows = append(siRows, r.Row)
	}
	checkRows(t, "SI", siDocs, siRows, 3)
	for i, r := range IdentityRows {
		if i >= len(siDocs) {
			break
		}
		confCell, assumeCell := siDocs[i][5], siDocs[i][6]
		want := "-"
		switch {
		case r.Fact:
			want = "fact"
		case len(r.Assumes) > 0:
			want = "evidence band"
		case r.ID == RowDeclared || r.ID == RowDocumentation || r.ID == RowDeclaredExample:
			want = "matcher tier"
		case r.ID == RowDeclaredExternal || r.ID == RowDeclaredService || r.ID == RowDeclaredValue:
			want = "declaration"
		}
		if confCell != want {
			t.Errorf("%s: confidence cell %q, want %q", r.ID, confCell, want)
		}
		if r.ID == RowDeclared || r.ID == RowDocumentation || r.ID == RowDeclaredExample || r.ID == RowDeclaredExternal || r.ID == RowDeclaredService || r.ID == RowDeclaredValue {
			continue
		}
		head, cond, _ := strings.Cut(assumeCell, "(")
		ids := regexp.MustCompile(`SI-V\d+|EA-\d+|user_declared_\w+`)
		if got := ids.FindAllString(head, -1); !reflect.DeepEqual(got, r.Assumes) {
			t.Errorf("%s: assumptions %v in the document, code %v", r.ID, got, r.Assumes)
		}
		if got := ids.FindAllString(cond, -1); !reflect.DeepEqual(got, r.Conditional) {
			t.Errorf("%s: conditional assumptions %v in the document, code %v", r.ID, got, r.Conditional)
		}
	}
	if last := IdentityRows[len(IdentityRows)-1]; last.ID != RowNotPlaced || len(last.Assumes) > 0 {
		t.Errorf("SI must end with the default row %s", RowNotPlaced)
	}

	// Every value of the model is the form of exactly one row.
	owner := map[string]string{}
	var all []Row
	all = append(all, URLRows...)
	all = append(all, EnvRows...)
	all = append(all, PythonRows...)
	all = append(all, GoRows...)
	all = append(all, RustRows...)
	all = append(all, TSRows...)
	all = append(all, DefaultRows...)
	all = append(all, siRows...)
	for _, r := range all {
		for _, f := range r.Forms {
			if prev, dup := owner[f]; dup {
				t.Errorf("form %s in %s and %s", f, prev, r.ID)
			}
			owner[f] = r.ID
		}
	}
	var forms []string
	add := func(group string, values ...string) {
		for _, v := range values {
			forms = append(forms, group+":"+v)
		}
	}
	add("url", URLForms...)
	add("env", EnvForms...)
	add("library", Libraries...)
	add("call", PythonCalls...)
	add("call", GoCalls...)
	add("call", RustCalls...)
	add("library", TSLibraries...)
	add("call", TSCalls...)
	add("join", TSJoins...)
	add("side", TSSides...)
	add("path", PathForms...)
	add("join", Joins...)
	add("base_join", "text")
	add("base_join", BaseJoins...)
	add("format", Formats...)
	add("type", Types...)
	add("gateway", Gateways...)
	add("identity", Identities...)
	add("reason", Reasons...)
	for _, f := range forms {
		if owner[f] == "" {
			t.Errorf("form %s has no row", f)
		}
		delete(owner, f)
	}
	for f, row := range owner {
		t.Errorf("row %s lists %s, which the model does not have", row, f)
	}

	// Unplaced reasons: the document's list, in model order, each with the
	// SI row whose forms name it.
	reasonDocs := tableRows(section(t, contract, "### Unplaced reasons"))
	if len(reasonDocs) != len(Reasons) {
		t.Fatalf("document lists %d reasons, code %d", len(reasonDocs), len(Reasons))
	}
	formOwner := map[string]string{}
	for _, r := range siRows {
		for _, f := range r.Forms {
			formOwner[f] = r.ID
		}
	}
	for i, reason := range Reasons {
		d := reasonDocs[i]
		if d[0] != "`"+reason+"`" || d[1] != formOwner["reason:"+reason] {
			t.Errorf("reason %d: document %s %s, code %s %s", i, d[0], d[1], reason, formOwner["reason:"+reason])
		}
	}

	// Assumption texts.
	assumeDocs := tableRows(section(t, contract, "### Assumptions"))
	if len(assumeDocs) != len(Assumptions) {
		t.Fatalf("document has %d assumptions, code %d", len(assumeDocs), len(Assumptions))
	}
	for i, a := range Assumptions {
		d := assumeDocs[i]
		if d[0] != a.ID || d[1] != a.Version || d[2] != "`"+a.Text+"`" {
			t.Errorf("assumption %d: document %v, code %+v", i, d, a)
		}
	}

	// Attributes.
	attrDocs := tableRows(section(t, text, "## Attributes"))
	if len(attrDocs) != len(Attributes) {
		t.Fatalf("document lists %d attributes, code %d", len(attrDocs), len(Attributes))
	}
	for i, a := range Attributes {
		if attrDocs[i][0] != "`"+a+"`" {
			t.Errorf("attribute %d: document %s, code %s", i, attrDocs[i][0], a)
		}
	}
	for _, want := range []string{"`" + CallStatusUnplaced + "`", "`" + CallStatusExternal + "`", "`" + KindExternalSystem + "`", "`" + EdgeCallsExternal + "`", "`authority: " + AuthorityLiteral + "`", "`authority: " + AuthorityComposed + "`"} {
		if !strings.Contains(text, want) {
			t.Errorf("claim document does not name %s", want)
		}
	}
}

// TestInferredTable keeps the inferred tier table of the identity rows 1:1
// with the claim document: the counts, and the band and confidence the
// entry points' evidence band rule gives for them (no confidence is a
// constant of this contract). Every set a first-version row names has an
// entry; open and later rows have none.
func TestInferredTable(t *testing.T) {
	docs := tableRows(section(t, section(t, docText(t), "## Claim contract"), "### Inferred tier confidence"))
	if len(docs) != len(Inferred) {
		t.Fatalf("document has %d inferred rows, code %d", len(docs), len(Inferred))
	}
	type key struct{ row, set string }
	have := map[key]bool{}
	for i, e := range Inferred {
		d := docs[i]
		n, _ := strconv.Atoi(d[2])
		w, _ := strconv.Atoi(d[3])
		if d[0] != e.Row || d[1] != e.Set || n != e.Adjudicated || w != e.Wrong {
			t.Errorf("inferred row %d: document %v, code %+v", i, d, e)
		}
		c, band, ok := entry.InferredFamily{Family: e.Row, Set: e.Set, Adjudicated: e.Adjudicated, Wrong: e.Wrong}.Band()
		wantBand, wantConf := "withheld", "-"
		if ok {
			wantBand, wantConf = band, strconv.FormatFloat(c, 'f', 2, 64)
		}
		if d[4] != wantBand || d[5] != wantConf {
			t.Errorf("%s %s: %q %q in the document, %q %q by the rule", e.Row, e.Set, d[4], d[5], wantBand, wantConf)
		}
		have[key{e.Row, e.Set}] = true
	}
	for _, r := range IdentityRows {
		for _, set := range append(append([]string{}, r.Assumes...), r.Conditional...) {
			// A fact row names a set only under a condition (SI-V19).
			if got := have[key{r.ID, set}]; got != (r.Version == VersionFirst) {
				t.Errorf("%s (%s) set %s: inferred entry %v", r.ID, r.Version, set, got)
			}
			delete(have, key{r.ID, set})
		}
	}
	delete(have, key{RowBranches, AssumeBranch})
	for k := range have {
		t.Errorf("inferred entry %s %s names no set of its row", k.row, k.set)
	}
}

// TestProjectRows keeps the project link rows of this contract 1:1 with
// the document and consistent with the project link table: each row
// follows a row that exists there or an earlier row of this table, and
// once the project link pass adds a row, it must have the same status and
// kind there.
func TestProjectRows(t *testing.T) {
	docs := tableRows(section(t, section(t, docText(t), "## Claim contract"), "### Project link rows"))
	if len(docs) != len(ProjectRows) {
		t.Fatalf("document has %d project rows, code %d", len(docs), len(ProjectRows))
	}
	existing := projectLinkRows(t)
	known := map[string]bool{}
	for i, r := range ProjectRows {
		d := docs[i]
		if d[0] != r.ID || d[1] != r.Version || d[2] != r.After {
			t.Errorf("project row %d: document %v, code %+v", i, d, r)
		}
		claim := d[4]
		if r.Kind == "" {
			if !strings.HasPrefix(claim, "none (outcome `"+r.Status+"`") {
				t.Errorf("%s: claim cell %q must start with none and name outcome %s", r.ID, claim, r.Status)
			}
		} else if !strings.HasPrefix(claim, "`"+r.Kind+"`") || r.Status != "linked" {
			t.Errorf("%s: claim cell %q must name %s", r.ID, claim, r.Kind)
		}
		if _, ok := existing[r.After]; !ok && !known[r.After] {
			t.Errorf("%s follows %s, which neither table has", r.ID, r.After)
		}
		if got, ok := existing[r.ID]; ok && (got.Status != r.Status || got.Kind != r.Kind) {
			t.Errorf("%s in the project link table: %+v, here %+v", r.ID, got, r)
		}
		known[r.ID] = true
	}
}

// TestAssumptionText checks the placeholders of every text and that a text
// is shown only with every placeholder filled.
func TestAssumptionText(t *testing.T) {
	seen := map[string]bool{}
	for _, a := range Assumptions {
		if seen[a.ID] {
			t.Errorf("%s twice", a.ID)
		}
		seen[a.ID] = true
		values := map[string]string{}
		for _, p := range Placeholders(a.Text) {
			values[p] = "v-" + p
		}
		got, ok := AssumptionText(a.ID, values)
		if !ok || strings.ContainsAny(got, "<>") {
			t.Errorf("%s: %q %v", a.ID, got, ok)
		}
		if len(values) > 0 {
			for p := range values {
				partial := map[string]string{}
				for k, v := range values {
					if k != p {
						partial[k] = v
					}
				}
				if _, ok := AssumptionText(a.ID, partial); ok {
					t.Errorf("%s shown without %s", a.ID, p)
				}
				break
			}
		}
	}
	got, ok := AssumptionText("SI-V3", map[string]string{"X": "USER_HOST", "caller service": "payment", "d": "user", "s": "user"})
	want := "the environment variable `USER_HOST` is unset where `payment` runs, so the default `user` names service `user`"
	if !ok || got != want {
		t.Errorf("SI-V3: %q %v, want %q", got, ok, want)
	}
	if _, ok := AssumptionText("SI-V9", nil); ok {
		t.Error("an unknown assumption has a text")
	}
	for _, a := range entry.Assumptions {
		seen[a.ID] = true
	}
	for _, r := range IdentityRows {
		for _, id := range append(append([]string{}, r.Assumes...), r.Conditional...) {
			if !seen[id] {
				t.Errorf("%s names %s, which has no text", r.ID, id)
			}
		}
	}
	if !reflect.DeepEqual(Placeholders("<a> and <b> and <a>"), []string{"a", "b"}) {
		t.Error("Placeholders")
	}
}

// TestFixtureSkeletons checks that the fixture skeletons name only rows of
// this contract (or of the project link table).
func TestFixtureSkeletons(t *testing.T) {
	// Table names stand for their rows; OB-PY8 is reserved, not a row.
	ids := map[string]bool{"OB-A": true, "OB-E": true, "OB-PY": true, "OB-GO": true, "OB-RS": true, "OB-PY8": false}
	for _, r := range URLRows {
		ids[r.ID] = true
	}
	for _, r := range EnvRows {
		ids[r.ID] = true
	}
	for _, r := range PythonRows {
		ids[r.ID] = true
	}
	for _, r := range GoRows {
		ids[r.ID] = true
	}
	for _, r := range RustRows {
		ids[r.ID] = true
	}
	ids[RowUnknown] = true
	for _, r := range IdentityRows {
		ids[r.ID] = true
	}
	for _, r := range ProjectRows {
		ids[r.ID] = true
	}
	for id := range projectLinkRows(t) {
		ids[id] = true
	}
	for _, a := range Assumptions {
		ids[a.ID] = true
	}
	rowID := regexp.MustCompile(`\b(OB-[A-Z]+\d*|SI-(?:V\d+|E\d|G\d|D|\d+)|PL-[A-Z]+\d*)\b`)
	for _, name := range []string{"outbound-python", "outbound-docs", "outbound-identity", "outbound-project", "outbound-go", "outbound-rust", "outbound-repos", "outbound-gateway"} {
		data, err := os.ReadFile("../../../testdata/fixtures/" + name + "/README.md")
		if err != nil {
			t.Fatal(err)
		}
		found := rowID.FindAllString(string(data), -1)
		if len(found) == 0 {
			t.Errorf("%s names no row", name)
		}
		for _, id := range found {
			if !ids[id] {
				t.Errorf("%s names %s, which no table has", name, id)
			}
		}
	}
}

// projectRow is a row of the project link table as its document states
// it: the outcome status and the link kind of its claim cell. That
// table's own test (projectlink.TestContractTable) keeps it 1:1 with
// projectlink.Rows; it is read from the document so that this package's
// tests do not import the project link pass, which imports this package.
type projectRow struct{ Status, Kind string }

func projectLinkRows(t *testing.T) map[string]projectRow {
	t.Helper()
	data, err := os.ReadFile("../../../docs/extract/project-links.md")
	if err != nil {
		t.Fatal(err)
	}
	outcome := regexp.MustCompile("^none \\(outcome `([a-z_]+)`")
	kind := regexp.MustCompile("^`([a-z_]+)`")
	out := map[string]projectRow{}
	for _, row := range tableRows(section(t, string(data), "## Claim contract")) {
		if !strings.HasPrefix(row[0], "PL-") {
			continue
		}
		claim := row[2]
		switch {
		case outcome.MatchString(claim):
			out[row[0]] = projectRow{Status: outcome.FindStringSubmatch(claim)[1]}
		case kind.MatchString(claim):
			out[row[0]] = projectRow{Status: "linked", Kind: kind.FindStringSubmatch(claim)[1]}
		default:
			out[row[0]] = projectRow{Status: claim}
		}
	}
	if len(out) == 0 {
		t.Fatal("no project link rows read")
	}
	return out
}
