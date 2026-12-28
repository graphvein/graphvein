package main

import (
	"fmt"
	"html/template"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// pageData is what every template receives.
type pageData struct {
	Title       string
	Description string
	URL         string
	Nav         string // header entry marked current: home, features, docs, evidence, gaps, download
	Public      bool
	Repo        string
	RepoSlug    string // owner/name, for the star button
	SiteURL     string
	OGImage     string
	Footer      string
	Chart       bool // the page draws a chart of the comparison
	Home        *homeView
	Doc         *docView
	Feature     *featurePageView
	Map         *mapView                 // /features/
	Text        map[string]template.HTML // named blocks of the small pages
	ConnectURL  string                   // the page of graphvein connect
}

type homeView struct {
	Lead, Sublead, Meta, Intro string
	Trace                      *trace
	Clip                       []clipVariant // the hero clip, or none
	ClipNote                   string
	Proof                      *proofView
	Map                        *mapView
	Found                      *foundView
	Compare                    *chartView // nil while the comparison has no results
	Stack                      *stackView
	Sure                       *sureView
	Start                      startView
	Reads                      reads
	Install                    installView
	StatusIntro, StatusTable   template.HTML
	Decides                    []decision
	Verified                   []verifiedView
}

// clipVariant is one variant of the hero clip as an attribute of the video
// element: Name is light, dark, lightnarrow or darknarrow
// (html/template allows no hyphen in a name it inserts).
type clipVariant struct{ Name, WebM, MP4 string }

type evidenceView struct{ Href, Link, Name string }

type proofView struct {
	Title, Text, Of string
	Sides           []proofSideView
	Source          evidenceView
}

type proofSideView struct{ Label, Number string }

type foundView struct {
	Title, Text, Checked string
	Bars                 []foundBarView // nil for the short block
	Source               evidenceView
}

// foundBarView is one bar. Class is its width (p0 to p100, barCSS).
type foundBarView struct{ Name, What, Number, Class string }

type stackView struct {
	Title string
	Items []stackItem
	More  shortView
}

type sureView struct {
	Title string
	Items []sureItem
	Links []shortView
}

type startView struct {
	Title, Text, Fine string
	More              shortView
}

type shortView struct{ Text, Href string }

type verifiedView struct {
	Title, Body, Href, LinkText string
	Planned                     bool
}

// installView is the build-from-source block. CloneURL is set only with the
// public-repository switch on; the block then shows the clone command and
// no longer says that there is no release (the site goes public with the
// first release).
type installView struct {
	Note, NoSource, CloneURL string
	Clone, Build, Run        []string
	BuildNote, Then          string
	ServeNote, More          string
}

// terminalView is a transcript; Note is its stale-media.json note.
type terminalView struct{ Command, Output, Caption, Note string }

type mediaView struct {
	Src, Alt, Caption string
	// Note is the stale-media.json note: what the current release does
	// differently from the picture, shown under it.
	Note          string
	Width, Height int
	Full          string // the whole screenshot, when Src is a crop
	// DarkSrc and DarkFull are the dark-theme twin's image and whole
	// screenshot; empty when the screenshot has no twin.
	DarkSrc, DarkFull string
	// SrcSet and DarkSrcSet list the WebP copies of Src and DarkSrc;
	// Preview and DarkPreview are the largest WebP copy of the whole
	// screenshot, which the lightbox shows until the PNG has loaded.
	SrcSet, DarkSrcSet   template.Srcset
	Preview, DarkPreview string
}

type docView struct {
	Title     string
	Body      template.HTML
	Headings  []heading
	Sidebar   []sidebarView
	Crumb     string
	Source    string
	ReportURL string
}

func (s *site) base(title, desc, u, nav string) pageData {
	d := pageData{
		Title:       title,
		Description: desc,
		URL:         u,
		Nav:         nav,
		Public:      s.c.Config.PublicRepository,
		SiteURL:     s.c.Config.SiteURL,
		Footer:      s.c.Home.Footer,
	}
	if d.Public {
		d.Repo = s.c.Config.Repository
		d.RepoSlug = strings.TrimPrefix(s.c.Config.Repository, "https://github.com/")
	}
	if d.SiteURL != "" && s.c.Media.Social != "" {
		d.OGImage = d.SiteURL + "/media/" + s.c.Media.Social
	}
	return d
}

func (s *site) put(u, tmpl string, data pageData) error {
	b, err := s.execute(tmpl, data)
	if err != nil {
		return err
	}
	s.out[outPath(u)] = b
	return nil
}

func (s *site) renderSitePages() error {
	if err := s.renderHome(); err != nil {
		return err
	}
	for _, src := range s.order {
		if err := s.renderDoc(s.pages[src]); err != nil {
			return err
		}
	}
	if err := s.renderIndexes(); err != nil {
		return err
	}
	return s.renderSmallPages()
}

var readmeBlockRe = regexp.MustCompile(`(?s)<!-- site:([a-z-]+) -->\n(.*?)\n<!-- /site:([a-z-]+) -->`)

// readmeBlocks returns the README's marked blocks: the copy the README
// shares with the site (lead, status).
func (s *site) readmeBlocks() (map[string]string, error) {
	data, err := s.tree.ReadFile("README.md")
	if err != nil {
		return nil, err
	}
	blocks := map[string]string{}
	for _, m := range readmeBlockRe.FindAllStringSubmatch(string(data), -1) {
		if m[1] != m[3] {
			return nil, fmt.Errorf("README.md: block %s closed as %s", m[1], m[3])
		}
		blocks[m[1]] = m[2]
	}
	for _, want := range []string{"lead", "status", "status-table", "trademark"} {
		if _, ok := blocks[want]; !ok {
			return nil, fmt.Errorf("README.md: missing <!-- site:%s --> block", want)
		}
	}
	return blocks, nil
}

func (s *site) readmeHTML(md string) (template.HTML, error) {
	r, err := renderMarkdown([]byte(md), s.resolver("README.md"))
	if err != nil {
		return "", fmt.Errorf("README.md: %w", err)
	}
	return template.HTML(r.HTML), nil
}

// media returns the view of a screenshot. With cropped, a screenshot
// with a crop box shows its crop (the feature rows).
func (s *site) media(name string, cropped bool) (*mediaView, error) {
	f, ok := s.mediaEntry(name)
	if !ok {
		return nil, fmt.Errorf("media.json has no entry for %s", name)
	}
	m := &mediaView{Alt: f.Alt, Caption: f.Caption, Note: s.staleNote(name)}
	m.Src, m.Full = shownImage(f, cropped)
	m.SrcSet, m.Preview = webpViews(f, cropped)
	if f.Viewport.Width > 0 && f.DeviceScaleFactor > 0 {
		m.Width, m.Height = f.Viewport.Width, f.Viewport.Height
		if cropped && f.Crop != nil {
			// Shown at its source pixels' size over the device scale,
			// like the uncropped screenshots.
			m.Width = int(float64(f.Crop.W) / f.DeviceScaleFactor)
			m.Height = int(float64(f.Crop.H) / f.DeviceScaleFactor)
		}
	}
	if d, ok := s.mediaEntry(f.Dark); ok && f.Dark != "" {
		m.DarkSrc, m.DarkFull = shownImage(d, cropped)
		m.DarkSrcSet, m.DarkPreview = webpViews(d, cropped)
	} // a missing twin is reported by checkTwin
	return m, nil
}

// staleNote is the expanded stale-media.json note of a media file, or ""
// (a placeholder that does not expand is reported by checkStaleList).
func (s *site) staleNote(name string) string {
	e, ok := s.staleEntry(name)
	if !ok || e.Note == "" {
		return ""
	}
	note, err := s.c.expand(e.Note)
	if err != nil {
		return ""
	}
	return note
}

func (s *site) mediaEntry(name string) (mediaFile, bool) {
	for _, f := range s.c.Media.Files {
		if f.File == name {
			return f, true
		}
	}
	return mediaFile{}, false
}

// shownImage returns the image a page shows for a screenshot (its crop
// when cropped and it has a crop box) and the whole screenshot.
func shownImage(f mediaFile, cropped bool) (src, full string) {
	full = "/media/" + f.File
	if cropped && f.Crop != nil {
		return "/media/" + cropName(f.File), full
	}
	return full, full
}

// webpViews returns the srcset of the WebP copies of the image a page
// shows for a screenshot, and its largest copy of the whole screenshot
// (the lightbox preview); empty without recorded copies (reported by
// checkWebP).
func webpViews(f mediaFile, cropped bool) (template.Srcset, string) {
	if f.WebP == nil || len(f.WebP.Widths) == 0 {
		return "", ""
	}
	full := "/media/" + f.File
	preview := webpName(full, f.WebP.Widths[len(f.WebP.Widths)-1])
	if cropped && f.Crop != nil {
		return srcset("/media/"+cropName(f.File), f.WebP.CropWidths), preview
	}
	return srcset(full, f.WebP.Widths), preview
}

// pageHref is the site URL of a published page, or "" when it is not
// published (withheld).
func (s *site) pageHref(src string) string {
	if strings.HasPrefix(src, "/") {
		return src // a site page; the link check verifies it
	}
	if src == "docs/adr/" {
		return "/docs/adr/"
	}
	if pg, ok := s.pages[src]; ok {
		return pg.URL
	}
	return ""
}

// barClass is the width class of a registry number that is a whole
// percentage; a number that is still open has an empty bar.
func (c *content) barClass(id string) (string, error) {
	for _, n := range c.Numbers {
		if n.ID != id {
			continue
		}
		if n.Pending != "" {
			return "p0", nil
		}
		p, err := strconv.Atoi(strings.TrimSuffix(n.Show, "%"))
		if err != nil || !strings.HasSuffix(n.Show, "%") || p < 0 || p > 100 {
			return "", fmt.Errorf("%q is not a whole percentage", n.Show)
		}
		return "p" + strconv.Itoa(p), nil
	}
	return "", fmt.Errorf("unknown number id %s", id)
}

func (s *site) renderHome() error {
	h := s.c.Home
	x := func(v string) string {
		out, err := s.c.expand(v)
		if err != nil {
			s.fail("home.json: %v", err)
		}
		return out
	}
	v := &homeView{Lead: x(h.Lead), Sublead: x(h.Sublead), Meta: x(h.Meta), Trace: h.Trace, ClipNote: s.staleNote(s.c.Media.Hero)}
	for _, c := range s.c.Media.HeroVideo {
		name := c.Theme
		if c.Narrow {
			name += "narrow"
		}
		v.Clip = append(v.Clip, clipVariant{Name: name, WebM: "/media/" + c.WebM, MP4: "/media/" + c.MP4})
	}
	source := func(e evidence) evidenceView {
		out := evidenceView{Href: s.pageHref(e.Source), Link: x(e.Link), Name: x(e.Name)}
		if out.Href == "" {
			s.fail("home.json: a result cites %s, which is not published", e.Source)
		} else if e.Anchor != "" {
			out.Href += "#" + e.Anchor
		}
		return out
	}
	link := func(it shortItem) shortView {
		out := shortView{Text: x(it.Text), Href: s.pageHref(it.Page)}
		if out.Href == "" {
			s.fail("home.json: %q cites %s, which is not published", it.Text, it.Page)
		}
		return out
	}
	if p := h.Proof; p != nil {
		v.Proof = &proofView{Title: x(p.Title), Text: x(p.Text), Of: x(p.Of), Source: source(p.evidence)}
		for _, side := range p.Sides {
			v.Proof.Sides = append(v.Proof.Sides, proofSideView{Label: x(side.Label), Number: x("{" + side.Number + "}")})
		}
	}
	if f := h.Found; f != nil {
		v.Found = &foundView{Title: x(f.Title), Text: x(f.Text), Source: source(f.evidence)}
		if b := f.Bars; h.Show.Bars && b != nil {
			v.Found.Title, v.Found.Text, v.Found.Checked = x(b.Title), x(b.Text), x(b.Checked)
			for _, p := range b.Projects {
				class, err := s.c.barClass(p.Number)
				if err != nil {
					s.fail("home.json: bar %s: %v", p.Name, err)
				}
				v.Found.Bars = append(v.Found.Bars, foundBarView{Name: x(p.Name), What: x(p.What), Number: x("{" + p.Number + "}"), Class: class})
			}
		}
	}
	if st := h.Stack; st != nil {
		v.Stack = &stackView{Title: x(st.Title), More: link(st.More)}
		for _, it := range st.Items {
			v.Stack.Items = append(v.Stack.Items, stackItem{Name: x(it.Name), Reads: x(it.Reads)})
		}
	}
	if su := h.Sure; su != nil {
		v.Sure = &sureView{Title: x(su.Title)}
		for _, it := range su.Items {
			v.Sure.Items = append(v.Sure.Items, sureItem{Kind: it.Kind, Label: x(it.Label), Text: x(it.Text)})
		}
		for _, it := range su.Links {
			v.Sure.Links = append(v.Sure.Links, link(it))
		}
	}
	v.Start = startView{Title: x(h.Start.Title), Text: x(h.Start.Text), Fine: x(h.Start.Fine), More: link(h.Start.More)}
	var err error
	v.Reads = reads{Title: x(h.Reads.Title), Note: x(h.Reads.Note), Columns: expandAll(x, h.Reads.Columns)}
	for _, l := range h.Reads.Languages {
		if l.Span == "" && len(l.Cells) != len(h.Reads.Columns) {
			s.fail("home.json: reads row %q has %d cells for %d columns", l.Name, len(l.Cells), len(h.Reads.Columns))
		}
		v.Reads.Languages = append(v.Reads.Languages, language{Name: x(l.Name), Note: x(l.Note), Cells: expandAll(x, l.Cells), Span: x(l.Span)})
	}
	if v.Map, err = s.featureMap(x); err != nil {
		return err
	}
	if err := s.renderFeatures(v.Map); err != nil {
		return err
	}
	if v.Compare, err = s.renderComparison(); err != nil {
		return err
	}
	if !h.Show.Chart {
		v.Compare = nil
	} else if v.Compare != nil && h.Show.Tokens {
		v.Compare.ShowTokens = true
	}
	in := h.Install
	v.Install = installView{Note: x(in.Note), NoSource: x(in.NoSource), Clone: in.Clone, Build: in.Build, Run: in.Run,
		BuildNote: x(in.BuildNote), Then: x(in.Then), ServeNote: x(in.ServeNote), More: x(in.More)}
	if s.c.Config.PublicRepository {
		v.Install.CloneURL = s.c.Config.Repository
		if in.NoteRelease != "" {
			v.Install.Note = x(in.NoteRelease)
		}
		if in.ThenRelease != "" {
			v.Install.Then = x(in.ThenRelease)
		}
	}
	blocks, err := s.readmeBlocks()
	if err != nil {
		return err
	}
	if v.StatusIntro, err = s.readmeHTML(blocks["status"]); err != nil {
		return err
	}
	if v.StatusTable, err = s.readmeHTML(blocks["status-table"]); err != nil {
		return err
	}
	for _, d := range h.Decides {
		v.Decides = append(v.Decides, decision{Kind: d.Kind, Title: x(d.Title), Rank: x(d.Rank), Body: x(d.Body)})
	}
	for _, it := range h.Verified {
		vv := verifiedView{Title: x(it.Title), Body: x(it.Body), Planned: it.Planned}
		switch {
		case it.Page != "":
			vv.Href, vv.LinkText = s.pageHref(it.Page), "Read"
			if vv.Href == "" {
				s.fail("home.json: %q cites %s, which is not published", it.Title, it.Page)
			}
		case it.Repo != "" && s.c.Config.PublicRepository:
			vv.Href, vv.LinkText = s.repoURL(it.Repo, strings.HasSuffix(it.Repo, "/")), "In the repository"
		}
		v.Verified = append(v.Verified, vv)
	}
	d := s.base("Graphvein", v.Lead, "/", "home")
	d.Home, d.Chart = v, v.Compare != nil
	if err := s.put("/", "home", d); err != nil {
		return err
	}
	// The longer copy behind the home page's short lists.
	pages := []struct{ url, title, desc, intro, tmpl string }{
		{"/status/", "Status", "What works in Graphvein today, and its measured evidence.", "", "status"},
		{"/how-graphvein-decides/", "How Graphvein decides", "Facts, inferred links and their numbers, unknowns and precision labels.", x(h.DecidesIntro), "decides"},
		{"/how-it-is-verified/", "How it is verified", "Claim contracts, decision records, golden fixtures, CI and the published benchmark.", x(h.VerifiedIntro), "verified"},
	}
	for _, pg := range pages {
		v.Intro = pg.intro
		d := s.base(pg.title+" · Graphvein", pg.desc, pg.url, "")
		d.Home = v
		d.Title = pg.title + " · Graphvein"
		if err := s.put(pg.url, pg.tmpl, d); err != nil {
			return err
		}
	}
	return nil
}

func (s *site) crumb(u string) string {
	sec := s.section(u)
	for _, g := range s.c.Docs.Sidebar {
		for _, it := range g.Items {
			href := it.URL
			if pg, ok := s.pages[it.Page]; ok {
				href = pg.URL
			}
			if href == sec {
				return g.Group
			}
		}
	}
	return ""
}

func (s *site) docNav(u string) string {
	switch {
	case strings.HasPrefix(u, "/docs/evidence/"):
		return "evidence"
	case u == "/docs/known-gaps/":
		return "gaps"
	}
	return "docs"
}

func (s *site) renderDoc(pg *page) error {
	body, err := s.bars(pg.Doc.HTML)
	if err != nil {
		return fmt.Errorf("%s: %w", pg.Source, err)
	}
	dv := &docView{
		Title:    pg.Title,
		Body:     template.HTML(body),
		Headings: pg.Doc.Headings,
		Sidebar:  s.sidebar(s.section(pg.URL)),
		Crumb:    s.crumb(pg.URL),
		Source:   pg.Source,
	}
	if s.c.Config.PublicRepository {
		dv.ReportURL = s.c.Config.Repository + "/issues/new?template=docs-problem.yml&page=" + url.QueryEscape(pg.Source)
	}
	d := s.base(pg.Title+" · Graphvein docs", "Graphvein documentation: "+pg.Title, pg.URL, s.docNav(pg.URL))
	d.Doc = dv
	return s.put(pg.URL, "doc", d)
}

// indexEntry is one row of a generated docs index.
type indexEntry struct {
	Title, Href, Note string
}

type indexGroup struct {
	Title   string
	Intro   string
	Entries []indexEntry
}

var adrStatus = regexp.MustCompile(`(?m)^\*\*Status:\*\*\s*(.+)$`)

func (s *site) renderIndexes() error {
	// /docs/: the sidebar as a page.
	var groups []indexGroup
	for _, g := range s.sidebar("") {
		ig := indexGroup{Title: g.Group}
		for _, it := range g.Items {
			ig.Entries = append(ig.Entries, indexEntry{Title: it.Title, Href: it.Href})
		}
		groups = append(groups, ig)
	}
	if err := s.renderIndex("/docs/", "Documentation", "", groups); err != nil {
		return err
	}

	// /docs/adr/: every decision record with its status. A record that
	// is not published yet is listed without a link.
	adrs, err := s.tree.Markdown("docs/adr")
	if err != nil {
		return err
	}
	adr := indexGroup{}
	for _, f := range adrs {
		data, err := s.tree.ReadFile(f)
		if err != nil {
			return err
		}
		e := indexEntry{Title: strings.TrimSuffix(filepath.Base(f), ".md")}
		if pg, ok := s.pages[f]; ok {
			e.Title, e.Href = pg.Title, pg.URL
		} else if m := regexp.MustCompile(`(?m)^# (.+)$`).FindSubmatch(data); m != nil {
			e.Title = string(m[1])
		}
		if m := adrStatus.FindSubmatch(data); m != nil {
			e.Note = strings.TrimSpace(string(m[1]))
		}
		if e.Href == "" {
			e.Note = strings.TrimSpace(e.Note + " · not published on this site yet")
		}
		adr.Entries = append(adr.Entries, e)
	}
	intro := "Every design decision that affects the architecture, the indexer contract, storage, dependencies or public interfaces is recorded here: context, options considered, decision, consequences and known gaps."
	if err := s.renderIndex("/docs/adr/", "Decision records (ADRs)", intro, []indexGroup{adr}); err != nil {
		return err
	}

	// /docs/evidence/: every published evidence page.
	ev := indexGroup{}
	for _, src := range s.order {
		if strings.HasPrefix(src, "docs/evidence/") {
			ev.Entries = append(ev.Entries, indexEntry{Title: s.pages[src].Title, Href: s.pages[src].URL})
		}
	}
	if s.c.Comparison != nil {
		ev.Entries = append(ev.Entries, indexEntry{Title: "How we measured: a comparison with similar tools", Href: "/how-we-measured/"})
	}
	sort.SliceStable(ev.Entries, func(i, j int) bool { return ev.Entries[i].Href < ev.Entries[j].Href })
	return s.renderIndex("/docs/evidence/", "Evidence", "Measurements of what Graphvein gets right and what it misses, with their method, data and limitations.", []indexGroup{ev})
}

func (s *site) renderIndex(u, title, intro string, groups []indexGroup) error {
	body, err := s.execute("index-body", struct {
		Intro  string
		Groups []indexGroup
	}{intro, groups})
	if err != nil {
		return err
	}
	d := s.base(title+" · Graphvein docs", title, u, s.docNav(u))
	d.Doc = &docView{Title: title, Body: template.HTML(body), Sidebar: s.sidebar(u), Crumb: s.crumb(u)}
	return s.put(u, "doc", d)
}

func (s *site) renderSmallPages() error {
	notice, err := s.tree.ReadFile("NOTICE")
	if err != nil {
		return err
	}
	blocks, err := s.readmeBlocks()
	if err != nil {
		return err
	}
	trademark := blocks["trademark"]
	changelog := ""
	if _, ok := s.tree.Exists("CHANGELOG.md"); ok {
		data, err := s.tree.ReadFile("CHANGELOG.md")
		if err != nil {
			return err
		}
		r, err := renderMarkdown(data, s.resolver("CHANGELOG.md"))
		if err != nil {
			return fmt.Errorf("CHANGELOG.md: %w", err)
		}
		changelog = r.HTML
	}
	x := func(v string) string {
		out, err := s.c.expand(v)
		if err != nil {
			s.fail("%v", err)
		}
		return out
	}
	in := s.c.Home.Install
	install := installView{Note: x(in.Note), NoSource: x(in.NoSource), Clone: in.Clone, Build: in.Build, Run: in.Run,
		BuildNote: x(in.BuildNote), Then: x(in.Then), ServeNote: x(in.ServeNote), More: x(in.More)}
	if s.c.Config.PublicRepository {
		install.CloneURL = s.c.Config.Repository
	}
	desc := "Build Graphvein from source; release binaries come with the first release."
	if s.c.Config.PublicRepository {
		desc = "Install Graphvein with npm, download it for Windows, macOS and Linux, or build it from source."
	}
	d := s.base("Download · Graphvein", desc, "/download/", "download")
	d.Home = &homeView{Install: install}
	if pg, ok := s.pages["docs/cli/connect.md"]; ok {
		d.ConnectURL = pg.URL
	}
	if err := s.put("/download/", "download", d); err != nil {
		return err
	}
	tm, err := s.readmeHTML(trademark)
	if err != nil {
		return err
	}
	d = s.base("Licence · Graphvein", "Graphvein is licensed under the Apache License 2.0.", "/licence/", "")
	d.Text = map[string]template.HTML{"notice": template.HTML(template.HTMLEscapeString(string(notice))), "trademark": tm}
	if err := s.put("/licence/", "licence", d); err != nil {
		return err
	}
	d = s.base("Changelog · Graphvein", "Changes per release of Graphvein.", "/changelog/", "")
	d.Text = map[string]template.HTML{"changelog": template.HTML(changelog)}
	if err := s.put("/changelog/", "changelog", d); err != nil {
		return err
	}
	d = s.base("Page not found · Graphvein", "This page does not exist.", "/404.html", "")
	return s.put("/404.html", "notfound", d)
}
