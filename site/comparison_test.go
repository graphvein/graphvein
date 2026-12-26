package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// inventedComparison is a complete data file with invented tools and
// verdicts: tool i answers question q with the verdict (q+i) mod 5, and
// Tool C never fails to answer.
func inventedComparison() comparison {
	c := comparison{
		Publish: true, Title: "How it compares", Sub: "35 questions, put to three invented tools.",
		Evidence: "docs/evidence/link-precision.md",
		Projects: []comparedProject{{Name: "example/one", Commit: "0123456789abcdef", Languages: "Go", Licence: "MIT"}},
		Facts:    []comparisonFact{{ID: "run-date", What: "date of the run", Value: "1 January 2000"}},
	}
	for _, n := range []string{"Tool A", "Tool B", "Tool C"} {
		c.Tools = append(c.Tools, comparedTool{Name: n, URL: "https://example.com/" + n[5:], Version: "1.0", Date: "1999", Items: map[string]comparedItems{},
			Cost: &comparedCost{Answer: spent{12345, 0.05}, Right: spent{98765, 0.4}, Same: spent{23456, 0.1}}})
	}
	c.SameRight = 12
	old := c.Tools[2]
	old.Name, old.Baseline, old.Items = "Tool C, before", true, map[string]comparedItems{}
	c.Tools = append(c.Tools, old)
	words := []string{"right", "partly", "unknown", "none", "wrong"}
	for k := range comparedKinds {
		id := fmt.Sprintf("K%d", k)
		for i := range c.Tools {
			c.Tools[i].Items[id] = comparedItems{Right: 3, Missed: 2, Wrong: 1, Struck: 1}
		}
		c.Kinds = append(c.Kinds, comparedKind{ID: id, Label: "Kind " + string(rune('a'+k)), Asks: "Something."})
		for q := range questionsPerKind {
			n := k*questionsPerKind + q
			out := map[string]string{"Tool A": words[n%5], "Tool B": words[(n+k)%5], "Tool C": "right", "Tool C, before": "wrong"}
			c.Questions = append(c.Questions, comparedQuestion{ID: fmt.Sprintf("%s-%d", id, q), Kind: id, Project: "example/one", Text: fmt.Sprintf("Invented question %d?", n), Outcomes: out})
		}
	}
	return c
}

const comparisonPage = "# How we measured\n\nRun on {run-date}.\n\n{chart}\n\n{items}\n\n{cost}\n\nOver {same-right} answers.\n\n{kinds}\n\n{projects}\n\n{tools}\n\nMaterial: {evidence}.\n\n## Every question\n\n{questions}\n"

func withComparison(t *testing.T, edit func(*comparison)) options {
	return fixture(t, func(_, siteDir string) {
		c := inventedComparison()
		if edit != nil {
			edit(&c)
		}
		data, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(siteDir, "content/comparison.json"), string(data))
		writeFile(t, filepath.Join(siteDir, "content/how-we-measured.md"), comparisonPage)
	})
}

func problemWith(s *site, want string) bool {
	return strings.Contains(strings.Join(s.problems, "\n"), want)
}

// TestComparisonCharts: with a verdict for every question both charts are
// drawn from the one file, finished without a script, and every number is
// also text.
func TestComparisonCharts(t *testing.T) {
	s := mustBuild(t, withComparison(t, nil))
	if len(s.problems) > 0 {
		t.Fatalf("checks failed:\n%s", strings.Join(s.problems, "\n"))
	}
	home, page := string(s.out["index.html"]), string(s.out["how-we-measured/index.html"])
	aria := `aria-label="Tool A: 7 right, 7 partly right, 7 didn’t know, 7 no answer, 7 wrong, of 35"`
	row := "<td>7 right, 7 partly right, 7 didn’t know, 7 no answer, 7 wrong</td>"
	for name, html := range map[string]string{"home": home, "page": page} {
		for _, want := range []string{row, "<td>35 right, 0 partly right, 0 didn’t know, 0 wrong</td>", "/assets/compare.css"} {
			if !strings.Contains(html, want) {
				t.Errorf("%s: no %q", name, want)
			}
		}
		if strings.Contains(html, " style=") {
			t.Errorf("%s: a style attribute, which the content security policy refuses", name)
		}
	}
	if !strings.Contains(page, aria) || !strings.Contains(page, "/assets/compare.js") {
		t.Error("the page's chart has no label or no script")
	}
	if !strings.Contains(home, "Tool A: 7 right, 7 partly right, 7 didn’t know, 7 no answer, 7 wrong, of 35") || !strings.Contains(home, `<span class="ok n7">7</span>`) || strings.Contains(home, "n0") || strings.Contains(home, "/assets/compare.js") {
		t.Error("the home page's bars have no label, draw an empty part or load the script")
	}
	if n := strings.Count(page, `<span class="m `); n != 3*35 {
		t.Errorf("the page draws %d marks, want one per question and tool", n)
	}
	if n := strings.Count(page, "Invented question "); n != 2*35 {
		t.Errorf("the page names %d questions, want all in the chart's data and in the tables", n)
	}
	if !strings.Contains(home, `href="/how-we-measured/"`) {
		t.Error("the home chart does not link the method")
	}
	for _, want := range []string{"<td>21 right, 14 missed, 7 wrong</td>", "<td>12,345 tokens, $0.050</td>", "<td>98,765 tokens, $0.400</td>", "Over 12 answers."} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	if !strings.Contains(home, "about 99,000 tokens per right answer") {
		t.Error("the home chart lacks the line on tokens")
	}
	if strings.Contains(home, "Tool C, before") || strings.Contains(page, `data-tool="Tool C, before"`) || !strings.Contains(page, `<th scope="col">Tool C, before</th>`) {
		t.Error("the baseline belongs in the page's tables only")
	}
	css := string(s.out["assets/compare.css"])
	for _, m := range regexp.MustCompile(`\b[nrk]\d+\b`).FindAllString(home+page, -1) {
		if !strings.Contains(css, "."+m+"{") {
			t.Errorf("compare.css has no rule for class %s", m)
		}
	}
}

// TestHomeForms: bars, chart and tokens are switched one by one. Without the
// chart the comparison is linked from the evidence page only.
func TestHomeForms(t *testing.T) {
	const bars, chart, tokens = `class="hbars"`, `id="h-cmp"`, "tokens per right answer"
	for i := range 8 {
		on := [3]bool{i&1 > 0, i&2 > 0, i&4 > 0}
		opt := withComparison(t, nil)
		replaceIn(t, filepath.Join(opt.Site, "content/home.json"), `"bars": false,`, fmt.Sprintf(`"bars": %v,`, on[0]))
		replaceIn(t, filepath.Join(opt.Site, "content/home.json"), `"chart": true,`, fmt.Sprintf(`"chart": %v,`, on[1]))
		replaceIn(t, filepath.Join(opt.Site, "content/home.json"), `"tokens": true`, fmt.Sprintf(`"tokens": %v`, on[2]))
		s := mustBuild(t, opt)
		if len(s.problems) > 0 {
			t.Fatalf("%v: %s", on, strings.Join(s.problems, "\n"))
		}
		home := string(s.out["index.html"])
		for text, want := range map[string]bool{bars: on[0], chart: on[1], tokens: on[1] && on[2], `href="/how-we-measured/"`: on[1], `class="wrap checked"`: !on[0]} {
			if strings.Contains(home, text) != want {
				t.Errorf("bars, chart, tokens %v: %s on the home page: want %v", on, text, want)
			}
		}
		if !strings.Contains(string(s.out["docs/evidence/index.html"]), `href="/how-we-measured/"`) {
			t.Error("the evidence page does not link the comparison")
		}
	}
}

// TestComparisonOff: while one verdict is missing no chart is drawn, a
// build for release fails, and a preview marks the open places.
func TestComparisonOff(t *testing.T) {
	missing := func(c *comparison) {
		delete(c.Questions[17].Outcomes, "Tool B")
		c.Tools[1].Version = ""
		c.Tools[2].Cost, c.Tools[2].Items = nil, nil
	}
	s := mustBuild(t, withComparison(t, missing))
	for _, want := range []string{"open place: the chart", "open place: every question", "open place: version of Tool B", "open place: tokens and cost of Tool C", "open place: items of Tool C"} {
		if !problemWith(s, want) {
			t.Errorf("release build: no problem %q in:\n%s", want, strings.Join(s.problems, "\n"))
		}
	}
	opt := withComparison(t, missing)
	opt.Preview = true
	s = mustBuild(t, opt)
	if len(s.problems) > 0 {
		t.Fatalf("preview: %s", strings.Join(s.problems, "\n"))
	}
	home, page := string(s.out["index.html"]), string(s.out["how-we-measured/index.html"])
	if strings.Contains(home, "h-cmp") || strings.Contains(page, `class="cmp`) || s.out["assets/compare.js"] != nil {
		t.Error("a chart is drawn although a verdict is missing")
	}
	if !strings.Contains(page, `<mark class="pending">To be added: version of Tool B</mark>`) || strings.Contains(page, "[[pending") {
		t.Error("the preview does not mark the open places")
	}
	if !strings.Contains(home, "Preview build, not for publication") || !strings.Contains(string(s.out["_headers"]), "noindex") {
		t.Error("the preview does not say that it is one")
	}
	s = mustBuild(t, withComparison(t, func(c *comparison) { missing(c); c.Publish = false }))
	if len(s.problems) > 0 || s.out["how-we-measured/index.html"] != nil {
		t.Errorf("publish false: page built or checks failed: %v", s.problems)
	}
}

func TestComparisonData(t *testing.T) {
	for want, edit := range map[string]func(*comparison){
		"6 kinds of question, want all 7":        func(c *comparison) { c.Kinds = c.Kinds[:6]; c.Questions = c.Questions[:30] },
		"kind K3 has 4 questions, want 5":        func(c *comparison) { c.Questions = append(c.Questions[:15:15], c.Questions[16:]...) },
		"says 34, but there are 35 questions":    func(c *comparison) { c.Sub = "34 questions." },
		`unknown outcome "good"`:                 func(c *comparison) { c.Questions[0].Outcomes["Tool A"] = "good" },
		`unknown tool "Tool D"`:                  func(c *comparison) { c.Questions[0].Outcomes["Tool D"] = "right" },
		"docs/evidence/none.md is not published": func(c *comparison) { c.Evidence = "docs/evidence/none.md" },
		"open place: date of the run":            func(c *comparison) { c.Facts[0].Value = "" },
		"open place: link to the questions":      func(c *comparison) { c.Evidence = "" },
	} {
		if s := mustBuild(t, withComparison(t, edit)); !problemWith(s, want) {
			t.Errorf("no problem %q in:\n%s", want, strings.Join(s.problems, "\n"))
		}
	}
}

// TestPendingReleaseNotes: an open place in the release notes fails the
// build too, since the release workflow publishes that file.
func TestPendingReleaseNotes(t *testing.T) {
	expectProblem(t, "docs/releases/v1.md: open place: the date", func(repo, _ string) {
		writeFile(t, filepath.Join(repo, "docs/releases/v1.md"), "# v1\n\nCode: `[["+"pending: no place]]`. Text: [["+"pending: the date]].\n")
	})
}

// TestPendingInCode: a page that explains the mark in code is no draft.
func TestPendingInCode(t *testing.T) {
	s := mustBuild(t, fixture(t, func(repo, _ string) {
		writeFile(t, filepath.Join(repo, "docs/guide/2-marks.md"), "# Marks\n\nWrite `[["+"pending: what]]`.\n")
	}))
	if len(s.problems) > 0 {
		t.Errorf("the explanation counts as an open place: %v", s.problems)
	}
}

func TestRealComparison(t *testing.T) {
	if _, err := os.Stat("content/comparison.json"); err != nil {
		t.Skip("no comparison")
	}
	c, err := loadComparison(".")
	if err != nil {
		t.Fatal(err)
	}
	if c == nil {
		return // not published
	}
	if c.complete() {
		return // TestRealSite checks the rest
	}
	s, err := build(options{Root: "..", Site: ".", Theme: "theme", AllowStaleMedia: true})
	if err != nil {
		t.Fatal(err)
	}
	if !problemWith(s, "how-we-measured/index.html: open place") {
		t.Error("a build for release accepts the page without results")
	}
	if strings.Contains(string(s.out["index.html"]), "cmp") {
		t.Error("the home page has a chart without results")
	}
}
