package main

import (
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// comparison is site/content/comparison.json: the one source of the
// comparison with other tools. The home page's chart, the chart, tables and
// run facts of /how-we-measured/ and the text both share come from it, so
// the two pages cannot show different numbers.
//
// The file is written before the run. Until every tool has an outcome for
// every question the charts are off, and each open place of the page is
// marked: a build for release fails on it, a preview build (-preview) shows
// it.
type comparison struct {
	// Publish makes /how-we-measured/ a page of the site. While it is false
	// neither the page nor a chart is built.
	Publish bool   `json:"publish"`
	Title   string `json:"title"`
	Sub     string `json:"sub"`
	// Evidence is the published page with the questions, the expected
	// answers and the raw outputs (a repository path).
	Evidence  string             `json:"evidence"`
	Tools     []comparedTool     `json:"tools"`
	Projects  []comparedProject  `json:"projects"`
	Kinds     []comparedKind     `json:"kinds"`
	Facts     []comparisonFact   `json:"facts"`
	Questions []comparedQuestion `json:"questions"`
	// SameRight is the number of answers every tool got right on the same
	// question in the same round (comparedCost.Same).
	SameRight int `json:"same_right"`
}

type comparedTool struct {
	Name    string `json:"name"`
	URL     string `json:"url"`
	Version string `json:"version"`
	Date    string `json:"released"`
	Note    string `json:"note"`
	// Baseline marks our own earlier release: in the tables of the page, not
	// in a chart and not on the home page.
	Baseline bool `json:"baseline,omitempty"`
	// Items counts the listed items of all answers, by kind of question.
	Items map[string]comparedItems `json:"items"`
	// Cost is what the agent used, nil until the run is counted.
	Cost *comparedCost `json:"cost"`
}

// comparedItems are the items of the answers to one kind of question.
// Struck are items the tool's output did not show; they count nowhere else.
type comparedItems struct {
	Right  int `json:"right"`
	Missed int `json:"missed"`
	Wrong  int `json:"wrong"`
	Struck int `json:"struck"`
}

// comparedCost holds three averages, which are shown together: each alone
// can mislead. A tool that gives up early is cheap per answer; one that is
// right only on easy questions is cheap where every tool was right.
type comparedCost struct {
	Answer spent `json:"answer"` // per answer
	Right  spent `json:"right"`  // all that was used, per right answer
	Same   spent `json:"same"`   // per answer, where every tool was right
}

type spent struct {
	Tokens int     `json:"tokens"`
	USD    float64 `json:"usd"`
}

// thousands writes 21345 as "21,345".
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// about rounds a number of tokens to a thousand, for the home page.
func about(n int) string {
	if n < 1000 {
		return strconv.Itoa(n)
	}
	return thousands((n + 500) / 1000 * 1000)
}

type comparedProject struct {
	Name      string `json:"name"`
	Commit    string `json:"commit"`
	Languages string `json:"languages"`
	Licence   string `json:"licence"`
}

type comparedKind struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Asks  string `json:"asks"`
}

// comparisonFact is one place of how-we-measured.md that only the run can
// fill: {id} in the text. An empty Value is an open place, named by What.
type comparisonFact struct {
	ID    string `json:"id"`
	What  string `json:"what"`
	Value string `json:"value"`
}

type comparedQuestion struct {
	ID       string            `json:"id"`
	Kind     string            `json:"kind"`
	Project  string            `json:"project"`
	Text     string            `json:"text"`
	Outcomes map[string]string `json:"outcomes"` // tool name -> outcome word
}

// The comparison has seven kinds of five questions, and a chart shows all
// of them or none: a selection could favour a tool.
const (
	comparedKinds    = 7
	questionsPerKind = 5
)

// outcome is one verdict of an answer. No verdict is counted as another.
type outcome struct {
	Word   string // in comparison.json
	Letter string // in the chart's data-o
	Class  string // colour class
	Label  string // beside a bar and in the table
}

// outcomes are in the order a bar shows them, from the left.
var outcomes = []outcome{
	{"right", "r", "ok", "right"},
	{"partly", "p", "pt", "partly right"},
	{"unknown", "d", "dk", "didn’t know"},
	{"none", "n", "na", "no answer"},
	{"wrong", "w", "no", "wrong"},
}

// chartView is the comparison as the "compare" templates draw it.
type chartView struct {
	Title, Sub, RunDate string
	Total               int
	Kinds               []chartKind
	Tools               []chartTool
	Keys                []outcome // the outcomes that occur, wrong first
	RowTools            []string  // the columns of Rows
	Rows                []chartRow
	KindNames, Texts    string // "|"-separated, for compare.js
	ShowTokens          bool   // the home page's line on tokens
}

// KeysRight is Keys with the right answers first, as the bars lie.
func (v *chartView) KeysRight() []outcome {
	k := slices.Clone(v.Keys)
	slices.Reverse(k)
	return k
}

type chartKind struct {
	Index int
	Label string
	Count int
}

type chartTool struct {
	Name, Version string
	Outcomes      string // one letter per question, by kind
	Aria          string
	Segments      []chartSegment // right first
	Marks         []chartMark
	Right, Wrong  int
	Tokens        string // per right answer, rounded; an open place while not known
}

type chartSegment struct {
	Class, Label string
	N            int
}

// chartMark is one question of the evidence chart at rest: its row and
// column in the stack sorted by outcome.
type chartMark struct {
	Class           string
	Row, Col, Index int
}

type chartRow struct {
	Label string
	Count int
	Cells []string
}

// loadComparison reads content/comparison.json, if there is one.
func loadComparison(siteDir string) (*comparison, error) {
	path := filepath.Join(siteDir, "content", "comparison.json")
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	c := &comparison{}
	if err := loadJSON(path, c); err != nil {
		return nil, err
	}
	if !c.Publish {
		return nil, nil
	}
	return c, nil
}

// pendingMark is an open place in a text: what belongs there is not known
// yet. Any page or release note may hold one while it is a draft.
var pendingMark = regexp.MustCompile(`\[\[pending: ([^\]]+)\]\]`)

func pendingText(what string) string { return "[[pending: " + what + "]]" }

// checkPending refuses open places: in every generated page and in the
// release notes, which the release workflow publishes. A preview build
// shows them marked instead, and says on every page that it is one. Text in
// code is left alone: a page may explain the mark.
func (s *site) checkPending() {
	report := func(where, text string) {
		seen := map[string]bool{}
		for _, m := range pendingMark.FindAllStringSubmatch(text, -1) {
			if seen[m[1]] {
				continue
			}
			seen[m[1]] = true
			msg := fmt.Sprintf("%s: open place: %s", where, m[1])
			if s.opt.Preview {
				s.notes = append(s.notes, msg)
			} else {
				s.fail("%s", msg)
			}
		}
	}
	for _, p := range s.outputPaths() {
		if !strings.HasSuffix(p, ".html") {
			continue
		}
		page := string(s.out[p])
		report(p, stripHTMLCode(page))
		if s.opt.Preview {
			page = outsideCode(page, func(v string) string {
				return pendingMark.ReplaceAllString(v, `<mark class="pending">To be added: $1</mark>`)
			})
			page = strings.Replace(page, `<header class="site-header">`, `<p class="preview-note">Preview build, not for publication. Marked places are still open.</p><header class="site-header">`, 1)
			s.out[p] = []byte(page)
		}
	}
	if _, ok := s.tree.Exists("docs/releases"); ok {
		files, err := s.tree.Markdown("docs/releases")
		if err != nil {
			s.fail("release notes: %v", err)
			return
		}
		for _, f := range files {
			data, err := s.tree.ReadFile(f)
			if err != nil {
				s.fail("release notes: %v", err)
				continue
			}
			report(f, stripMarkdownCode(string(data)))
		}
	}
}

// complete reports whether every kind has its questions and every question
// a known outcome for every tool, so that the charts can be drawn.
func (c *comparison) complete() bool {
	if len(c.Kinds) != comparedKinds || len(c.Questions) != comparedKinds*questionsPerKind {
		return false
	}
	perKind := map[string]int{}
	for _, q := range c.Questions {
		perKind[q.Kind]++
		for _, t := range c.Tools {
			if !slices.ContainsFunc(outcomes, func(o outcome) bool { return o.Word == q.Outcomes[t.Name] }) {
				return false
			}
		}
	}
	for _, k := range c.Kinds {
		if perKind[k.ID] != questionsPerKind {
			return false
		}
	}
	return true
}

func (c *comparison) fact(id string) string {
	for _, f := range c.Facts {
		if f.ID == id {
			return f.Value
		}
	}
	return ""
}

// outsideCode applies f to the parts of a page outside <code> elements.
func outsideCode(page string, f func(string) string) string {
	var b strings.Builder
	last := 0
	for _, at := range htmlCode.FindAllStringIndex(page, -1) {
		b.WriteString(f(page[last:at[0]]))
		b.WriteString(page[at[0]:at[1]])
		last = at[1]
	}
	b.WriteString(f(page[last:]))
	return b.String()
}

// chartOn reports whether the comparison's charts are drawn.
func (s *site) chartOn() bool { return s.c.Comparison != nil && s.c.Comparison.complete() }

// checkComparison enforces what the data must be whether or not the run has
// happened: known kinds and outcomes, and a line under the title whose
// number is the number of questions.
func (s *site) checkComparison(c *comparison) {
	bad := func(format string, args ...any) { s.fail("comparison.json: "+format, args...) }
	if len(c.Kinds) != comparedKinds {
		bad("%d kinds of question, want all %d", len(c.Kinds), comparedKinds)
	}
	for _, t := range c.Tools {
		for id := range t.Items {
			if !slices.ContainsFunc(c.Kinds, func(k comparedKind) bool { return k.ID == id }) {
				bad("%s: items of an unknown kind %q", t.Name, id)
			}
		}
	}
	if len(c.Tools) < 2 {
		bad("a comparison needs at least two tools")
	}
	total := strconv.Itoa(comparedKinds * questionsPerKind)
	for t := range tokens(c.Title + " " + c.Sub) {
		if t != total {
			bad("the title or the line under it says %s, but there are %s questions", t, total)
		}
	}
	count := map[string]int{}
	ids := map[string]bool{}
	for _, q := range c.Questions {
		if ids[q.ID] {
			bad("question %s twice", q.ID)
		}
		ids[q.ID] = true
		count[q.Kind]++
		if q.Text == "" || strings.Contains(q.Text, "|") {
			bad("question %s: a question needs a text without %q", q.ID, "|")
		}
		if !slices.ContainsFunc(c.Kinds, func(k comparedKind) bool { return k.ID == q.Kind }) {
			bad("question %s: unknown kind %q", q.ID, q.Kind)
		}
		if !slices.ContainsFunc(c.Projects, func(p comparedProject) bool { return p.Name == q.Project }) {
			bad("question %s: unknown project %q", q.ID, q.Project)
		}
		for tool, word := range q.Outcomes {
			if !slices.ContainsFunc(c.Tools, func(t comparedTool) bool { return t.Name == tool }) {
				bad("question %s: unknown tool %q", q.ID, tool)
			}
			if !slices.ContainsFunc(outcomes, func(o outcome) bool { return o.Word == word }) {
				bad("question %s: unknown outcome %q", q.ID, word)
			}
		}
	}
	if len(c.Questions) > 0 {
		for _, k := range c.Kinds {
			if count[k.ID] != questionsPerKind {
				bad("kind %s has %d questions, want %d", k.ID, count[k.ID], questionsPerKind)
			}
		}
	}
	if c.Evidence != "" && s.pageHref(c.Evidence) == "" {
		bad("the evidence page %s is not published", c.Evidence)
	}
}

// chart builds the view of a chart, or nil while a result is missing. The
// home page's leaves our own earlier release out of the table as well.
func (c *comparison) chart(home bool) *chartView {
	if !c.complete() {
		return nil
	}
	v := &chartView{Title: c.Title, Sub: c.Sub, RunDate: c.fact("run-date"), Total: len(c.Questions)}
	var qs []comparedQuestion
	var names, texts []string
	for i, k := range c.Kinds {
		names = append(names, k.Label)
		n := 0
		for _, q := range c.Questions {
			if q.Kind == k.ID {
				qs = append(qs, q)
				texts = append(texts, strings.ReplaceAll(q.Text, "`", "")) // plain text beside the chart
				n++
			}
		}
		v.Kinds = append(v.Kinds, chartKind{Index: i, Label: k.Label, Count: n})
	}
	v.KindNames, v.Texts = strings.Join(names, "|"), strings.Join(texts, "|")
	counts := func(letters string) []int {
		n := make([]int, len(outcomes))
		for i, o := range outcomes {
			n[i] = strings.Count(letters, o.Letter)
		}
		return n
	}
	// words is "14 right, 7 partly right, 7 didn’t know, 7 wrong"; "no
	// answer" is named only when it occurs, the other four always.
	words := func(n []int) string {
		var w []string
		for i, o := range outcomes {
			if n[i] > 0 || o.Word != "none" {
				w = append(w, fmt.Sprintf("%d %s", n[i], o.Label))
			}
		}
		return strings.Join(w, ", ")
	}
	seen := map[string]bool{}
	var letterRows []string // of the tools in RowTools
	for _, t := range c.Tools {
		var b strings.Builder
		for _, q := range qs {
			for _, o := range outcomes {
				if o.Word == q.Outcomes[t.Name] {
					b.WriteString(o.Letter)
					seen[o.Word] = true
				}
			}
		}
		letters := b.String()
		if t.Baseline && home {
			continue
		}
		v.RowTools, letterRows = append(v.RowTools, t.Name), append(letterRows, letters)
		if t.Baseline {
			continue
		}
		n := counts(letters)
		ct := chartTool{Name: t.Name, Version: t.Version, Outcomes: letters, Right: n[0], Wrong: n[len(n)-1],
			Aria: fmt.Sprintf("%s: %s, of %d", t.Name, words(n), len(qs))}
		switch {
		case t.Cost == nil:
			ct.Tokens = pendingText("tokens per right answer of " + t.Name)
		case t.Cost.Right.Tokens == 0:
			ct.Tokens = "no right answer"
		default:
			ct.Tokens = "about " + about(t.Cost.Right.Tokens) + " tokens per right answer"
		}
		for i := range outcomes {
			ct.Segments = append(ct.Segments, chartSegment{Class: outcomes[i].Class, Label: outcomes[i].Label, N: n[i]})
		}
		ct.Marks = make([]chartMark, len(letters))
		pos := 0
		for _, o := range outcomes {
			for i := range letters {
				if letters[i:i+1] == o.Letter {
					ct.Marks[i] = chartMark{Class: o.Class, Row: pos / questionsPerKind, Col: pos % questionsPerKind, Index: i}
					pos++
				}
			}
		}
		v.Tools = append(v.Tools, ct)
	}
	for i := len(outcomes) - 1; i >= 0; i-- {
		if o := outcomes[i]; seen[o.Word] || o.Word != "none" {
			v.Keys = append(v.Keys, o)
		}
	}
	row := func(label string, from, to int) {
		r := chartRow{Label: label, Count: to - from}
		for _, letters := range letterRows {
			r.Cells = append(r.Cells, words(counts(letters[from:to])))
		}
		v.Rows = append(v.Rows, r)
	}
	row("All", 0, len(qs))
	for i, k := range v.Kinds {
		row(k.Label, i*questionsPerKind, (i+1)*questionsPerKind)
	}
	return v
}

// chartCSS writes the rules that depend on the data: the content security
// policy allows no style attribute, so counts and places reach the page as
// classes.
func chartCSS(v *chartView) string {
	var b strings.Builder
	for i := 0; i <= v.Total; i++ {
		fmt.Fprintf(&b, ".n%d{--n:%d}", i, i)
	}
	for i := 0; i < comparedKinds; i++ {
		fmt.Fprintf(&b, ".r%d{--r:%d}.k%d{--k:%d}", i, i, i, i)
	}
	b.WriteString("\n")
	return b.String()
}

// cell makes a text safe inside a Markdown table.
func cell(v, what string) string {
	if strings.TrimSpace(v) == "" {
		return pendingText(what)
	}
	return strings.ReplaceAll(v, "|", "\\|")
}

func (c *comparison) toolsTable() string {
	var b strings.Builder
	b.WriteString("| Tool | Version | Released | Note |\n|---|---|---|---|\n")
	for _, t := range c.Tools {
		fmt.Fprintf(&b, "| [%s](%s) | %s | %s | %s |\n", t.Name, t.URL, cell(t.Version, "version of "+t.Name), cell(t.Date, "release date of "+t.Name), strings.ReplaceAll(t.Note, "|", "\\|"))
	}
	return b.String()
}

func (c *comparison) projectsTable() string {
	var b strings.Builder
	b.WriteString("| Project | Commit | Languages | Licence |\n|---|---|---|---|\n")
	for _, p := range c.Projects {
		fmt.Fprintf(&b, "| [%s](https://github.com/%s) | [`%s`](https://github.com/%s/tree/%s) | %s | %s |\n", p.Name, p.Name, p.Commit[:min(12, len(p.Commit))], p.Name, p.Commit, p.Languages, p.Licence)
	}
	return b.String()
}

func (c *comparison) kindsTable() string {
	var b strings.Builder
	b.WriteString("| Kind | What is asked |\n|---|---|\n")
	for _, k := range c.Kinds {
		fmt.Fprintf(&b, "| %s | %s |\n", k.Label, k.Asks)
	}
	return b.String()
}

// questionsTable lists every question with every answer's verdict, or one
// open place while a result is missing.
func (c *comparison) questionsTable() string {
	if !c.complete() {
		return pendingText("every question with the verdict of each tool") + "\n"
	}
	var b strings.Builder
	for i, k := range c.Kinds {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "### %s\n\n| Question | Project |", k.Label)
		for _, t := range c.Tools {
			fmt.Fprintf(&b, " %s |", t.Name)
		}
		b.WriteString("\n|---|---|" + strings.Repeat("---|", len(c.Tools)) + "\n")
		for _, q := range c.Questions {
			if q.Kind != k.ID {
				continue
			}
			fmt.Fprintf(&b, "| %s | %s |", q.Text, q.Project[strings.LastIndex(q.Project, "/")+1:])
			for _, t := range c.Tools {
				for _, o := range outcomes {
					if o.Word == q.Outcomes[t.Name] {
						fmt.Fprintf(&b, " %s |", o.Label)
					}
				}
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

// itemsTable counts the listed items by kind and tool.
func (c *comparison) itemsTable() string {
	var b strings.Builder
	b.WriteString("| Questions |")
	for _, t := range c.Tools {
		fmt.Fprintf(&b, " %s |", t.Name)
	}
	b.WriteString("\n|---|" + strings.Repeat("---|", len(c.Tools)) + "\n")
	all := make([]comparedItems, len(c.Tools))
	line := func(label string, text func(i int) string) {
		fmt.Fprintf(&b, "| %s |", label)
		for i := range c.Tools {
			fmt.Fprintf(&b, " %s |", text(i))
		}
		b.WriteString("\n")
	}
	words := func(n comparedItems) string {
		return fmt.Sprintf("%d right, %d missed, %d wrong", n.Right, n.Missed, n.Wrong)
	}
	for _, k := range c.Kinds {
		line(k.Label, func(i int) string {
			n, ok := c.Tools[i].Items[k.ID]
			if !ok {
				return pendingText("items of " + c.Tools[i].Name)
			}
			all[i].Right += n.Right
			all[i].Missed += n.Missed
			all[i].Wrong += n.Wrong
			all[i].Struck += n.Struck
			return words(n)
		})
	}
	counted := func(i int, text string) string {
		if len(c.Tools[i].Items) < len(c.Kinds) {
			return pendingText("items of " + c.Tools[i].Name)
		}
		return text
	}
	line("**All**", func(i int) string { return counted(i, words(all[i])) })
	line("Struck out", func(i int) string { return counted(i, strconv.Itoa(all[i].Struck)) })
	return b.String()
}

// costTable holds the three averages side by side.
func (c *comparison) costTable() string {
	var b strings.Builder
	b.WriteString("| Tool | Per answer | Per right answer | Where every tool was right |\n|---|---|---|---|\n")
	for _, t := range c.Tools {
		if t.Cost == nil {
			p := pendingText("tokens and cost of " + t.Name)
			fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", t.Name, p, p, p)
			continue
		}
		show := func(s spent) string {
			if s.Tokens == 0 {
				return "–"
			}
			return fmt.Sprintf("%s tokens, $%.3f", thousands(s.Tokens), s.USD)
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", t.Name, show(t.Cost.Answer), show(t.Cost.Right), show(t.Cost.Same))
	}
	return b.String()
}

const chartPlace = "{chart}"

// renderComparison writes /how-we-measured/ from content/how-we-measured.md
// and returns the home page's chart, nil while it is switched off.
func (s *site) renderComparison() (*chartView, error) {
	c := s.c.Comparison
	if c == nil {
		return nil, nil
	}
	s.checkComparison(c)
	data, err := os.ReadFile(filepath.Join(s.opt.Site, "content", "how-we-measured.md"))
	if err != nil {
		return nil, fmt.Errorf("reading the page how we measured: %w", err)
	}
	evidence := pendingText("link to the questions, expected answers, raw answers and verdicts")
	if href := s.pageHref(c.Evidence); c.Evidence != "" && href != "" {
		evidence = "[questions, answers and verdicts](" + href + ")"
	}
	values := map[string]string{
		"tools": c.toolsTable(), "projects": c.projectsTable(), "kinds": c.kindsTable(),
		"questions": c.questionsTable(), "evidence": evidence,
		"items": c.itemsTable(), "cost": c.costTable(), "same-right": strconv.Itoa(c.SameRight),
	}
	if slices.ContainsFunc(c.Tools, func(t comparedTool) bool { return t.Cost == nil }) {
		values["same-right"] = pendingText("number of answers every tool got right")
	}
	for _, f := range c.Facts {
		if _, dup := values[f.ID]; dup {
			s.fail("comparison.json: fact %s twice", f.ID)
		}
		values[f.ID] = f.Value
		if strings.TrimSpace(f.Value) == "" {
			values[f.ID] = pendingText(f.What)
		}
	}
	view := c.chart(false)
	if view == nil {
		values["chart"] = pendingText("the chart, drawn once every tool has a verdict for every question")
	}
	used := map[string]bool{}
	md := placeholder.ReplaceAllStringFunc(string(data), func(m string) string {
		id := m[1 : len(m)-1]
		used[id] = true
		if v, ok := values[id]; ok {
			return v
		}
		if m != chartPlace {
			s.fail("how-we-measured.md: unknown place %s", m)
		}
		return m
	})
	for id := range values {
		if !used[id] {
			s.fail("how-we-measured.md does not use %s", id)
		}
	}
	// The page is no file of the public docs: its links are site paths.
	r, err := renderMarkdown([]byte(md), func(dest string) (string, bool) { return dest, true })
	if err != nil {
		return nil, fmt.Errorf("how-we-measured.md: %w", err)
	}
	body := r.HTML
	if view != nil {
		chart, err := s.execute("compare-evidence", view)
		if err != nil {
			return nil, err
		}
		place := "<p>" + chartPlace + "</p>"
		if strings.Count(body, place) != 1 {
			s.fail("how-we-measured.md: want %s once, on a line of its own", chartPlace)
		}
		body = strings.Replace(body, place, string(chart), 1)
	}
	d := s.base("How we measured · Graphvein", "How Graphvein was compared with similar tools: the questions, how each tool was asked, how answers were judged, and the limits.", "/how-we-measured/", "")
	d.Chart = view != nil
	d.Text = map[string]template.HTML{"title": template.HTML(template.HTMLEscapeString(r.Title)), "body": template.HTML(body)}
	return c.chart(true), s.put("/how-we-measured/", "measured", d)
}
