package entry_test

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/entry"
)

// goClaimSection returns the text of a heading's section of entry-go.md
// (up to the next heading of the same or a higher level).
func goClaimSection(t *testing.T, heading string) string {
	t.Helper()
	data, err := os.ReadFile("../../../docs/contract/claims/entry-go.md")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	i := strings.Index(s, "\n"+heading+"\n")
	if i < 0 {
		t.Fatalf("entry-go.md has no %q", heading)
	}
	s = s[i+len(heading)+2:]
	level := strings.Count(strings.Fields(heading)[0], "#")
	for _, line := range regexp.MustCompile(`(?m)^#+ `).FindAllStringIndex(s, -1) {
		if line[1]-line[0]-1 <= level {
			return s[:line[0]]
		}
	}
	return s
}

// tableRows returns the cells of a section's table rows (header and rule
// left out).
func tableRows(section string) [][]string {
	var out [][]string
	for _, line := range strings.Split(section, "\n") {
		if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "|---") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), " | ")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		out = append(out, cells)
	}
	if len(out) > 0 {
		out = out[1:]
	}
	return out
}

// TestEntryInferredTableGo keeps the inferred tier table of the Go
// families 1:1 with the claim file (one row per family and assumption set
// its records can name) and checks the evidence bands (developer decision
// 2026-12-08): 30 or more adjudicated claims "checked" (Wilson lower bound
// capped at 0.9), 5 to 29 "limited" (capped at 0.6), fewer "unchecked"
// (0.3), rounded down to 0.05; a wrong claim withholds the set.
func TestEntryInferredTableGo(t *testing.T) {
	rows := tableRows(goClaimSection(t, "### Inferred tier confidence"))
	if len(rows) != len(entry.GoInferred) {
		t.Fatalf("claim file %d rows, code %d", len(rows), len(entry.GoInferred))
	}
	for i, f := range entry.GoInferred {
		r := rows[i]
		n, _ := strconv.Atoi(r[2])
		w, _ := strconv.Atoi(r[3])
		if r[0] != f.Family || r[1] != f.Set || n != f.Adjudicated || w != f.Wrong {
			t.Errorf("row %d: claim file %v, code %+v", i, r, f)
		}
		c, band, ok := f.Band()
		if !ok {
			t.Errorf("%s %s: the row is withheld by the rule", f.Family, f.Set)
		}
		if want := strconv.FormatFloat(c, 'f', 2, 64); r[4] != band || r[5] != want {
			t.Errorf("%s %s: %q %q in the claim file, %q %q by the rule", f.Family, f.Set, r[4], r[5], band, want)
		}
	}
	for _, c := range []struct {
		n, wrong int
		want     float64
		band     string
		ok       bool
	}{{0, 0, 0.3, entry.EvidenceUnchecked, true}, {2, 0, 0.3, entry.EvidenceUnchecked, true}, {4, 0, 0.3, entry.EvidenceUnchecked, true},
		{5, 0, 0.55, entry.EvidenceLimited, true}, {6, 0, 0.6, entry.EvidenceLimited, true}, {29, 0, 0.6, entry.EvidenceLimited, true},
		{30, 0, 0.85, entry.EvidenceChecked, true}, {100, 1, 0, "", false}, {3, 1, 0, "", false}, {100, 0, 0.9, entry.EvidenceChecked, true},
		{60, 0, 0.9, entry.EvidenceChecked, true}, {35, 0, 0.9, entry.EvidenceChecked, true}, {31, 0, 0.85, entry.EvidenceChecked, true}} {
		got, band, ok := entry.InferredFamily{Family: "x", Set: "EA-1", Adjudicated: c.n, Wrong: c.wrong}.Band()
		if ok != c.ok || band != c.band || math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%d adjudicated, %d wrong: %v %q %v, want %v %q %v (Wilson %v)", c.n, c.wrong, got, band, ok, c.want, c.band, c.ok, entry.WilsonLower(c.n-c.wrong, c.n))
		}
	}
	for _, c := range []struct {
		band string
		n    int
		want string
	}{{entry.EvidenceChecked, 146, "checked on 146 claims"}, {entry.EvidenceLimited, 6, "limited evidence: checked on 6 claims"},
		{entry.EvidenceUnchecked, 0, "not yet checked on real code"}, {entry.EvidenceUnchecked, 1, "checked on 1 claim"}, {entry.EvidenceUnchecked, 2, "checked on 2 claims"}} {
		if got := entry.EvidenceLabel(c.band, c.n); got != c.want {
			t.Errorf("label %s %d: %q, want %q", c.band, c.n, got, c.want)
		}
	}
}

// TestEntryInferredAdjudicationGo keeps the inferred tier table in step
// with the claim file's adjudication. Per family and assumption set
// ("Inferred tier adjudication") the bound, the band and the confidence
// follow from the counts by the rule, and GoInferred has a row exactly for
// each family and set the rule does not withhold, with its counts. Every
// set a family can name ("Inferred tier families") has an adjudication row
// of the family, and the families table lists the sets withheld. The
// counts themselves are checked against the per-claim adjudication record
// by the private audit test.
func TestEntryInferredAdjudicationGo(t *testing.T) {
	type key struct{ family, set string }
	admitted, listed := map[key]entry.InferredFamily{}, map[key]bool{}
	for _, r := range tableRows(goClaimSection(t, "### Inferred tier adjudication")) {
		if len(r) < 9 {
			t.Fatalf("set row %v", r)
		}
		k := key{r[0], r[1]}
		if listed[k] {
			t.Errorf("%s %s listed twice", r[0], r[1])
		}
		listed[k] = true
		n, _ := strconv.Atoi(r[2])
		correct, _ := strconv.Atoi(r[3])
		held, _ := strconv.Atoi(r[4])
		want := []string{"-", "withheld", "none (no inferred records)"}
		if n > 0 {
			want[0] = strconv.FormatFloat(entry.WilsonLower(correct, n), 'f', 4, 64)
		}
		f := entry.InferredFamily{Family: r[0], Set: r[1], Adjudicated: n, Wrong: n - correct}
		if c, band, ok := f.Band(); ok && held == 0 {
			want[1], want[2] = band, strconv.FormatFloat(c, 'f', 2, 64)
			admitted[k] = f
		}
		if !slices.Equal(r[5:8], want) {
			t.Errorf("%s %s: claim file %v, rule %v", r[0], r[1], r[5:8], want)
		}
	}
	inTable := map[key]bool{}
	for _, f := range entry.GoInferred {
		k := key{f.Family, f.Set}
		inTable[k] = true
		if a, ok := admitted[k]; !ok || a != f {
			t.Errorf("GoInferred %+v: the adjudication admits %+v (%v)", f, a, ok)
		}
	}
	for k := range admitted {
		if !inTable[k] {
			t.Errorf("%s %s is admitted, but GoInferred has no row", k.family, k.set)
		}
	}
	families := tableRows(goClaimSection(t, "### Inferred tier families"))
	if len(families) != 3 {
		t.Fatalf("claim file %d families, want cobra, go-sdk and mcp-go", len(families))
	}
	for _, r := range families {
		var missing []string
		for _, id := range strings.Split(r[1], ", ") {
			if _, ok := entry.AssumptionText(id); !ok || !listed[key{r[0], id}] {
				t.Errorf("%s: set %s is no assumption with an adjudication row of the family", r[0], id)
			}
			if _, ok := admitted[key{r[0], id}]; !ok {
				missing = append(missing, id)
			}
		}
		want := strings.Join(missing, ", ")
		if want == "" {
			want = "-"
		}
		if r[2] != want {
			t.Errorf("%s: claim file lists %q withheld, the rule %q", r[0], r[2], want)
		}
	}
}

// TestEntryToolchainGo keeps the toolchain rows 1:1 with the claim file and
// checks that every handled or refused row names fixtures that exist and
// that every environment row names its environment.
func TestEntryToolchainGo(t *testing.T) {
	rows := tableRows(goClaimSection(t, "### Toolchain rows"))
	if len(rows) != len(entry.GoToolchain) || len(rows) != 24 {
		t.Fatalf("claim file %d rows, code %d, audit 24", len(rows), len(entry.GoToolchain))
	}
	for i, r := range entry.GoToolchain {
		doc := rows[i]
		var fixtures []string
		for _, f := range strings.Split(doc[3], ", ") {
			if f = strings.Trim(f, "`"); f != "-" {
				fixtures = append(fixtures, f)
			}
		}
		env := doc[4]
		if env == "-" {
			env = ""
		}
		if doc[0] != r.ID || doc[1] != r.Class || !slices.Equal(fixtures, r.Fixtures) || env != r.Env || r.ID != "GT-"+strconv.Itoa(i+1) {
			t.Errorf("row %s: claim file %v, code %+v", r.ID, doc, r)
		}
		switch r.Class {
		case "handled", "refused":
			if len(r.Fixtures) == 0 {
				t.Errorf("%s: a %s row without a fixture", r.ID, r.Class)
			}
			for _, f := range r.Fixtures {
				if _, err := os.Stat(filepath.Join("../../../testdata/fixtures", filepath.FromSlash(f))); err != nil {
					t.Errorf("%s: fixture %s: %v", r.ID, f, err)
				}
			}
		case "environment":
			if r.Env == "" || len(r.Fixtures) != 0 {
				t.Errorf("%s: an environment row names fixtures or no environment", r.ID)
			}
		default:
			t.Errorf("%s: class %q", r.ID, r.Class)
		}
	}
}

// TestEntryAPIAuditGo keeps the API audit's read rows 1:1 with the claim
// file, checks that the pass's method and option tables name no refused
// symbol and give read symbols the read class, and checks the admitted
// releases and their lines (fixture-level checks: TestEntryAPIAuditGoPrograms
// in internal/index).
func TestEntryAPIAuditGo(t *testing.T) {
	section := goClaimSection(t, "### API audit")
	rows := tableRows(section)
	if len(rows) != len(entry.GoAPIRead) || len(rows) != 105 {
		t.Fatalf("claim file %d read rows, code %d, audit 105", len(rows), len(entry.GoAPIRead))
	}
	for i, r := range entry.GoAPIRead {
		doc := rows[i]
		releases := r.Lo + ".." + r.Hi
		if r.Lo == r.Hi {
			releases = r.Lo
		}
		if doc[0] != r.Library || doc[1] != "`"+r.Package+"`" || doc[2] != "`"+r.Symbol+"`" || doc[3] != releases || doc[4] != r.Row {
			t.Errorf("read row %d: claim file %v, code %+v", i, doc, r)
		}
	}
	refused := map[string]bool{}
	for _, m := range regexp.MustCompile("(?m)^- (cobra|go-sdk|mcp-go) `([^`]+)`: (.*)$").FindAllStringSubmatch(section, -1) {
		for _, n := range regexp.MustCompile("`([^`]+)`").FindAllStringSubmatch(m[3], -1) {
			refused[m[1]+"|"+m[2]+"|"+n[1]] = true
		}
	}
	if len(refused) != 209 {
		t.Errorf("the claim file lists %d refused symbols, the audit 209", len(refused))
	}
	libOf := map[string][2]string{
		"github.com/spf13/cobra": {"cobra", "."}, "github.com/modelcontextprotocol/go-sdk/mcp": {"go-sdk", "mcp"},
		"github.com/mark3labs/mcp-go/server": {"mcp-go", "server"}, "github.com/mark3labs/mcp-go/mcp": {"mcp-go", "mcp"},
	}
	for _, n := range entry.GoAPINames() {
		lp := libOf[n.ImportPath]
		if refused[lp[0]+"|"+lp[1]+"|"+n.Symbol] {
			t.Errorf("%s %s: the pass lets a refused symbol pass (%s)", n.ImportPath, n.Symbol, n.Class)
		}
		if read := entry.GoAPIReadAt(n.ImportPath, n.Symbol, ""); read != (n.Class == "read") && n.Class != "field" {
			t.Errorf("%s %s: the pass's class %s, read row %v", n.ImportPath, n.Symbol, n.Class, read)
		}
	}
	// Admitted releases: every audited release is in exactly one line.
	for module, releases := range entry.GoAudited {
		for _, v := range releases {
			lines := 0
			for _, l := range entry.GoLines[module] {
				if entry.GoSemverCompareForTest(v, l.Lo) >= 0 && entry.GoSemverCompareForTest(v, l.Hi) <= 0 {
					lines++
				}
			}
			if lines != 1 {
				t.Errorf("%s@%s is in %d lines", module, v, lines)
			}
		}
	}
	for _, c := range []struct{ module, version, status, read string }{
		{"github.com/spf13/cobra", "v1.10.2", "admitted", "github.com/spf13/cobra@v1.10.2"},
		{"github.com/spf13/cobra", "v1.9.2-0.20250610000000-0123456789ab", "line", "github.com/spf13/cobra@v1.9.1"},
		{"github.com/spf13/cobra", "v1.10.3", "outside", ""},
		{"github.com/spf13/cobra", "v0.0.7", "outside", ""},
		{"github.com/modelcontextprotocol/go-sdk", "v1.8.0-pre.2", "admitted", "github.com/modelcontextprotocol/go-sdk@v1.8.0-pre.2"},
		{"github.com/modelcontextprotocol/go-sdk", "v0.2.0", "outside", ""},
		{"github.com/mark3labs/mcp-go", "v1.3.1-0.20250101000000-0123456789ab", "line", "github.com/mark3labs/mcp-go@v1.3.0"},
		{"github.com/mark3labs/mcp-go", "v0.43.0", "outside", ""},
	} {
		status, read := entry.GoAdmission(c.module, c.version)
		if status != c.status || read != c.read {
			t.Errorf("%s@%s: %s %s, want %s %s", c.module, c.version, status, read, c.status, c.read)
		}
	}
}

// TestEntryDepAuditGo checks the dependency audit table the pass reads
// (pass_go_deps.txt) against the claim file's summary (section
// "Dependency audit") and its own consistency: every class is one of the
// audit's, every may-panic row names its check, every flag definition
// names its argument positions, and the pass reads its rows.
func TestEntryDepAuditGo(t *testing.T) {
	section := goClaimSection(t, "### Dependency audit")
	type key struct{ source, class string }
	count := map[key]map[string]bool{}
	runs := map[string]map[string]bool{}
	note := func(m map[string]map[string]bool, k, v string) {
		if m[k] == nil {
			m[k] = map[string]bool{}
		}
		m[k][v] = true
	}
	checks := map[string]map[string]bool{}
	vars := 0
	for _, d := range entry.GoDeps() {
		source := "lib"
		switch {
		case !strings.Contains(strings.Split(d.Path, "/")[0], "."):
			source = "std"
		case d.Path == "github.com/spf13/pflag":
			source = "pflag"
		}
		sym := d.Path + " " + d.Symbol
		if d.Class == "-" || d.Class == "" {
			vars++
			continue
		}
		k := key{source, d.Class}
		if count[k] == nil {
			count[k] = map[string]bool{}
		}
		count[k][sym] = true
		if d.Params == "x" && d.Class == entry.DepReturns {
			note(runs, source, sym)
		}
		switch d.Class {
		case entry.DepReturns:
		case entry.DepMayPanic, entry.DepMayExit, entry.DepBlocks:
			if source == "std" {
				t.Errorf("%s: class %s in the standard library", sym, d.Class)
			}
		case entry.DepExits, entry.DepMayBlock:
			if source != "std" {
				t.Errorf("%s: class %s outside the standard library", sym, d.Class)
			}
		default:
			t.Errorf("%s: class %q", sym, d.Class)
		}
		if (d.Class == entry.DepMayPanic) != (d.Check != "") {
			t.Errorf("%s: class %s with check %q", sym, d.Class, d.Check)
		}
		if strings.HasPrefix(d.Check, "flag-def:") && len(strings.Split(d.Check, ":")) != 3 {
			t.Errorf("%s: check %q", sym, d.Check)
		}
		if d.Check != "" {
			note(checks, source, strings.SplitN(d.Check, ":", 2)[0]+" "+sym)
		}
	}
	n := func(source, class string) int { return len(count[key{source, class}]) }
	stdAll := n("std", entry.DepExits) + n("std", entry.DepMayBlock) + n("std", entry.DepReturns)
	pfAll := n("pflag", entry.DepMayExit) + n("pflag", entry.DepMayPanic) + n("pflag", entry.DepReturns)
	libAll := n("lib", entry.DepMayExit) + n("lib", entry.DepBlocks) + n("lib", entry.DepMayPanic) + n("lib", entry.DepReturns)
	flagDefs := 0
	for c := range checks["pflag"] {
		if strings.HasPrefix(c, "flag-def ") {
			flagDefs++
		}
	}
	for _, want := range []string{
		fmt.Sprintf("| %d functions and methods, %d variables", stdAll, vars),
		fmt.Sprintf("exits %d, may block indefinitely %d, returns (normally or by a panic) %d (%d of them", n("std", entry.DepExits), n("std", entry.DepMayBlock), n("std", entry.DepReturns), len(runs["std"])),
		fmt.Sprintf("| %d | may exit %d", pfAll, n("pflag", entry.DepMayExit)),
		fmt.Sprintf("may panic on a startup check %d (flag definitions %d,", n("pflag", entry.DepMayPanic), flagDefs),
		fmt.Sprintf("returns %d (%d of them run the flags' Values)", n("pflag", entry.DepReturns), len(runs["pflag"])),
		fmt.Sprintf("| %d | may exit %d", libAll, n("lib", entry.DepMayExit)),
		fmt.Sprintf("blocks %d (serving, client waits), may panic on a startup check %d, returns %d (%d of them", n("lib", entry.DepBlocks), n("lib", entry.DepMayPanic), n("lib", entry.DepReturns), len(runs["lib"])),
	} {
		if !strings.Contains(section, want) {
			t.Errorf("the claim file's dependency audit does not say %q", want)
		}
	}
}
