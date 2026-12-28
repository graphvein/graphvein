package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// featuresCopy is site/content/features.json: the map of what Graphvein
// answers, grouped by what the reader is doing (short on the home page,
// whole on /features/), and one page per feature. Every sentence may carry {id} number placeholders,
// checked like the home page's.
type featuresCopy struct {
	AskTitle string         `json:"ask_title"` // on the home page
	MapTitle string         `json:"map_title"`
	MapIntro string         `json:"map_intro"`
	Groups   []featureGroup `json:"groups"`
	Pages    []featurePage  `json:"pages"`
}

// featureGroup is one header of the map and the pages under it, by URL.
// Shot is the close-up above the group on the home page (a light
// screenshot with a crop box and a dark twin).
type featureGroup struct {
	Title string   `json:"title"`
	Pages []string `json:"pages"`
	Shot  string   `json:"shot"`
	// More are further questions on the home page, each answered by one
	// section of a page: its URL and the section's id.
	More []shortItem `json:"more"`
}

// featurePage is one feature: its card on /features/ (icon, a short
// label, the reader's question, at most one detail line) and its page.
type featurePage struct {
	URL      string           `json:"url"`
	Icon     string           `json:"icon"`
	Label    string           `json:"label"`
	Question string           `json:"question"`
	Detail   string           `json:"detail"`
	New      bool             `json:"new"`
	Title    string           `json:"title"`
	Lead     string           `json:"lead"`
	Facts    []featureFact    `json:"facts"`
	Sections []featureSection `json:"sections"`
	Limits   []string         `json:"limits"`
	Related  []shortItem      `json:"related"`
}

// featureFact is one entry of a feature page's facts box.
type featureFact struct {
	Term string `json:"term"`
	Text string `json:"text"`
}

// featureSection is one section of a feature page: a heading, short
// paragraphs or points, and the screenshots (media.json names) or the
// transcript (a terminal entry) that show it.
type featureSection struct {
	ID         string   `json:"id"` // anchor, for a link to the section
	Heading    string   `json:"heading"`
	Paras      []string `json:"paras"`
	Points     []string `json:"points"`
	Shots      []string `json:"shots"`
	Transcript string   `json:"transcript"`
}

// hasSection says whether the page has a section with this anchor.
func (p featurePage) hasSection(id string) bool {
	for _, s := range p.Sections {
		if id != "" && s.ID == id {
			return true
		}
	}
	return false
}

// featureIcons are the card icons the templates draw (template "icon").
var featureIcons = map[string]bool{"api": true, "architecture": true, "schema": true, "cli": true, "impact": true, "repos": true, "precision": true, "agent": true, "overview": true, "security": true}

// Views.

type mapView struct {
	Ask, Title, Intro string
	Groups            []mapGroupView
	Tour              *tourView
}

type mapGroupView struct {
	Title string
	Cards []mapCardView
	More  []shortView // on the home page only
	Shot  *mediaView
}

type tourView struct {
	Title, Caption, WebM, MP4, Alt, Note string
	Poster                               *mediaView
}

type mapCardView struct {
	Href, Icon, Label, Question, Detail string
	New                                 bool
}

type featurePageView struct {
	Title, Group, Lead string
	New                bool
	Facts              []featureFact
	Sections           []featureSectionView
	Limits             []string
	Related            []shortView
	Side               []mapGroupView // the side list: every feature by group
}

type featureSectionView struct {
	ID         string
	Heading    string
	Paras      []string
	Points     []string
	Shots      []*mediaView
	Transcript *terminalView
}

// expandAll expands the placeholders of a list of sentences.
func expandAll(x func(string) string, v []string) []string {
	var out []string
	for _, s := range v {
		out = append(out, x(s))
	}
	return out
}

// featureMap builds the map and checks the features file:
// every page is in exactly one group, under /features/, with a known
// icon, a label of one to four words, a question, at least two
// screenshots or transcripts and a "What it does not do" list.
func (s *site) featureMap(x func(string) string) (*mapView, error) {
	f := s.c.Features
	pages := map[string]featurePage{}
	for _, p := range f.Pages {
		if _, dup := pages[p.URL]; dup {
			s.fail("features.json: page %s twice", p.URL)
		}
		pages[p.URL] = p
		if !strings.HasPrefix(p.URL, "/features/") || !strings.HasSuffix(p.URL, "/") {
			s.fail("features.json: page %s must be /features/<name>/", p.URL)
		}
		if !featureIcons[p.Icon] {
			s.fail("features.json %s: unknown icon %q", p.URL, p.Icon)
		}
		if n := len(strings.Fields(p.Label)); n < 1 || n > 4 {
			s.fail("features.json %s: the card label %q must be one to four words", p.URL, p.Label)
		}
		if p.Question == "" || p.Title == "" || p.Lead == "" {
			s.fail("features.json %s: a page needs a question, a title and a lead", p.URL)
		}
		media := 0
		for _, sec := range p.Sections {
			media += len(sec.Shots)
			if sec.Transcript != "" {
				media++
			}
		}
		if media < 2 {
			s.fail("features.json %s: a feature page shows at least two screenshots or transcripts", p.URL)
		}
		if len(p.Limits) == 0 {
			s.fail("features.json %s: a feature page says what it does not do", p.URL)
		}
	}
	m := &mapView{Ask: x(f.AskTitle), Title: x(f.MapTitle), Intro: x(f.MapIntro)}
	grouped := map[string]bool{}
	for _, g := range f.Groups {
		gv := mapGroupView{Title: x(g.Title)}
		if g.Shot != "" {
			shot, err := s.media(g.Shot, true)
			if err != nil {
				return nil, fmt.Errorf("features.json: group %q: %w", g.Title, err)
			}
			gv.Shot = shot
		}
		for _, u := range g.Pages {
			p, ok := pages[u]
			if !ok {
				s.fail("features.json: group %q lists %s, which has no page", g.Title, u)
				continue
			}
			if grouped[u] {
				s.fail("features.json: %s is in two groups", u)
			}
			grouped[u] = true
			gv.Cards = append(gv.Cards, mapCardView{Href: u, Icon: p.Icon, Label: x(p.Label), Question: x(p.Question), Detail: x(p.Detail), New: p.New})
		}
		for _, q := range g.More {
			u, id, _ := strings.Cut(q.Page, "#")
			if !pages[u].hasSection(id) {
				s.fail("features.json: group %q asks %q of %s, which is no section of a feature page", g.Title, q.Text, q.Page)
			}
			gv.More = append(gv.More, shortView{Text: x(q.Text), Href: q.Page})
		}
		m.Groups = append(m.Groups, gv)
	}
	for u := range pages {
		if !grouped[u] {
			s.fail("features.json: page %s is in no group", u)
		}
	}
	if t := s.c.Media.Tour; t != nil {
		poster, err := s.media(t.Poster, false)
		if err != nil {
			return nil, err
		}
		e, _ := s.mediaEntry(t.WebM)
		m.Tour = &tourView{Title: x(t.Title), Caption: x(t.Caption), WebM: "/media/" + t.WebM, MP4: "/media/" + t.MP4, Alt: e.Alt, Note: s.staleNote(t.WebM), Poster: poster}
	}
	return m, nil
}

// renderFeatures writes /features/ and one page per feature.
func (s *site) renderFeatures(m *mapView) error {
	x := func(v string) string {
		out, err := s.c.expand(v)
		if err != nil {
			s.fail("features.json: %v", err)
		}
		return out
	}
	d := s.base("Features · Graphvein", m.Intro, "/features/", "features")
	d.Map = m
	if err := s.put("/features/", "features", d); err != nil {
		return err
	}
	groupOf := map[string]string{}
	for i, g := range s.c.Features.Groups {
		for _, u := range g.Pages {
			groupOf[u] = m.Groups[i].Title
		}
	}
	for _, p := range s.c.Features.Pages {
		v := &featurePageView{Title: x(p.Title), Group: groupOf[p.URL], Lead: x(p.Lead), New: p.New,
			Limits: expandAll(x, p.Limits), Side: m.Groups}
		for _, f := range p.Facts {
			v.Facts = append(v.Facts, featureFact{Term: x(f.Term), Text: x(f.Text)})
		}
		for _, sec := range p.Sections {
			sv := featureSectionView{ID: sec.ID, Heading: x(sec.Heading), Paras: expandAll(x, sec.Paras), Points: expandAll(x, sec.Points)}
			for _, name := range sec.Shots {
				mv, err := s.media(name, true)
				if err != nil {
					return fmt.Errorf("features.json %s: %w", p.URL, err)
				}
				sv.Shots = append(sv.Shots, mv)
			}
			if sec.Transcript != "" {
				tv, err := s.transcript(sec.Transcript)
				if err != nil {
					return fmt.Errorf("features.json %s: %w", p.URL, err)
				}
				sv.Transcript = tv
			}
			v.Sections = append(v.Sections, sv)
		}
		for _, r := range p.Related {
			href := s.pageHref(r.Page)
			if href == "" {
				s.fail("features.json %s: %q cites %s, which is not published", p.URL, r.Text, r.Page)
			}
			v.Related = append(v.Related, shortView{Text: x(r.Text), Href: href})
		}
		d := s.base(v.Title+" · Graphvein", v.Lead, p.URL, "features")
		d.Feature = v
		if err := s.put(p.URL, "feature", d); err != nil {
			return fmt.Errorf("feature page %s: %w", p.URL, err)
		}
	}
	return nil
}

// transcript reads a terminal transcript of the manifest: its command,
// its text and its caption.
func (s *site) transcript(name string) (*terminalView, error) {
	f, ok := s.mediaEntry(name)
	if !ok || f.Kind != "terminal" {
		return nil, fmt.Errorf("media.json has no terminal entry %s", name)
	}
	data, err := os.ReadFile(filepath.Join(s.opt.Site, "media", name))
	if err != nil {
		return nil, fmt.Errorf("reading the transcript %s: %w", name, err)
	}
	if f.Command == "" {
		s.fail("media.json: the transcript %s has no command", name)
	}
	return &terminalView{Command: f.Command, Output: strings.TrimRight(string(data), "\n"), Caption: f.Caption, Note: s.staleNote(f.File)}, nil
}

// featureStrings lists every sentence of features.json, for the check
// that numbers appear only as placeholders.
func featureStrings(f featuresCopy) []string {
	v := []string{f.AskTitle, f.MapTitle, f.MapIntro}
	for _, g := range f.Groups {
		v = append(v, g.Title)
		for _, q := range g.More {
			v = append(v, q.Text)
		}
	}
	for _, p := range f.Pages {
		v = append(v, p.Label, p.Question, p.Detail, p.Title, p.Lead)
		for _, fact := range p.Facts {
			v = append(v, fact.Term, fact.Text)
		}
		for _, sec := range p.Sections {
			v = append(v, sec.Heading)
			v = append(v, sec.Paras...)
			v = append(v, sec.Points...)
		}
		v = append(v, p.Limits...)
		for _, r := range p.Related {
			v = append(v, r.Text)
		}
	}
	return v
}
