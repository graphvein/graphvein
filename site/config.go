package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// siteConfig is site/site.json: the one public-repository switch and the
// addresses that depend on it.
type siteConfig struct {
	// PublicRepository turns on everything that needs the public
	// repository: GitHub links, the star button and its count, release and
	// issue links, "Report a problem" and links to repository files. While
	// it is false, no page links to GitHub or asks GitHub for anything.
	PublicRepository bool `json:"public_repository"`
	// Repository is the public repository's address, used only with the
	// switch on.
	Repository string `json:"repository"`
	// SiteURL is the site's own address (no trailing slash), used for the
	// social preview image and canonical links. Empty: the build uses
	// Cloudflare's CF_PAGES_URL, or leaves those tags out.
	SiteURL string `json:"site_url"`
}

// homeCopy is site/content/home.json: every sentence of the home page and
// the shared page parts. Numbers appear only as {id} placeholders that
// name an entry of the number registry.
type homeCopy struct {
	Lead          string     `json:"lead"`
	Sublead       string     `json:"sublead"`
	Meta          string     `json:"meta"`
	Trace         *trace     `json:"trace"`
	Proof         *proof     `json:"proof"`
	Found         *found     `json:"found"`
	Show          show       `json:"show"`
	Stack         *stack     `json:"stack"`
	Sure          *sure      `json:"sure"`
	Start         start      `json:"start"`
	DecidesIntro  string     `json:"decides_intro"`
	VerifiedIntro string     `json:"verified_intro"`
	Reads         reads      `json:"reads"`
	Install       install    `json:"install"`
	Decides       []decision `json:"decides"`
	Verified      []verified `json:"verified"`
	Footer        string     `json:"footer"`
}

// trace is the picture of the first screen: one route of a public
// repository, from the page that calls it to the tables its handler uses.
// It is also the first frame of the hero clip, which site/tools/clip.cjs
// films from the built page, after checking every stop against an index of
// that repository. Its names and lines are quotes from there, so the
// number check leaves them out.
type trace struct {
	Title string      `json:"title"`
	Rest  string      `json:"rest"` // behind the title, in a lighter voice
	Stops []traceStop `json:"stops"`
}

type traceStop struct {
	Kind   string       `json:"kind"`
	Name   string       `json:"name"`
	Verb   string       `json:"verb"`
	At     string       `json:"at"`   // file and line
	Mark   string       `json:"mark"` // on the line to the next stop
	Tables []traceTable `json:"tables"`
}

type traceTable struct {
	Name string `json:"name"`
	Use  string `json:"use"`
}

// proof is the one result on the first screen: a set of questions answered
// by an agent on its own and with Graphvein.
type proof struct {
	Title string      `json:"title"`
	Text  string      `json:"text"`
	Sides []proofSide `json:"sides"`
	Of    string      `json:"of"` // under each label, such as "of 63 right"
	evidence
}

type proofSide struct {
	Label  string `json:"label"`
	Number string `json:"number"` // registry id
}

// show switches parts of the home page on.
type show struct {
	// Bars draws "How much Graphvein finds" as one bar per project, in the
	// place of the short block on the checked links.
	Bars bool `json:"bars"`
	// Chart draws the comparison with other tools once it has results.
	// Without it the comparison is linked from the evidence page only.
	Chart bool `json:"chart"`
	// Tokens adds to the chart what a right answer costs.
	Tokens bool `json:"tokens"`
}

// found is the part on how sure and how complete the links are, in two
// forms: a short block, or one bar per project (show.Bars).
type found struct {
	Title string     `json:"title"`
	Text  string     `json:"text"`
	Bars  *foundBars `json:"bars"`
	evidence
}

type foundBars struct {
	Title    string     `json:"title"`
	Text     string     `json:"text"`
	Checked  string     `json:"checked"`
	Projects []foundBar `json:"projects"`
}

type foundBar struct {
	Name   string `json:"name"`
	What   string `json:"what"`
	Number string `json:"number"` // registry id of a whole percentage
}

// evidence links a result to the page that shows how it was measured.
type evidence struct {
	Source string `json:"source"` // published evidence page (repository path)
	// Anchor is an optional heading id on that page; the link check
	// verifies it.
	Anchor string `json:"source_anchor"`
	Link   string `json:"source_label"`
	// Name says for a screen reader what the link's short text leaves out.
	Name string `json:"source_name"`
}

// stack is the short list of languages and frameworks; the whole table
// (reads) is on /status/.
type stack struct {
	Title string      `json:"title"`
	Items []stackItem `json:"items"`
	More  shortItem   `json:"more"`
}

type stackItem struct {
	Name  string `json:"name"`
	Reads string `json:"reads"`
}

// sure is the part on the labels of an answer.
type sure struct {
	Title string      `json:"title"`
	Items []sureItem  `json:"items"`
	Links []shortItem `json:"links"`
}

type sureItem struct {
	Kind  string `json:"kind"` // fact, inferred or unknown
	Label string `json:"label"`
	Text  string `json:"text"`
}

// start is the box at the end of the home page.
type start struct {
	Title string    `json:"title"`
	Text  string    `json:"text"`
	Fine  string    `json:"fine"`
	More  shortItem `json:"more"`
}

// reads is the "what it reads" matrix of /status/: one row per
// language, one column per kind of fact (routes, client calls, schema,
// CLI and MCP), each cell naming the frameworks read, as the README
// status table lists them. An empty cell shows a dash: nothing of that
// kind is read for that language.
type reads struct {
	Title     string     `json:"title"`
	Note      string     `json:"note"`
	Columns   []string   `json:"columns"`
	Languages []language `json:"languages"`
}

// language is one row of the reads matrix. Span, when set, replaces the
// cells with one line across the row (a language read for structure only).
type language struct {
	Name  string   `json:"name"`
	Note  string   `json:"note"`
	Cells []string `json:"cells"`
	Span  string   `json:"span"`
}

// shortItem is one line of a short home-page list, linking a published
// docs page (repository path) or a site page ("/...").
type shortItem struct {
	Text string `json:"text"`
	Page string `json:"page"`
}

// install is the pre-release build-from-source block.
type install struct {
	Note      string   `json:"note"`
	NoSource  string   `json:"no_source"`
	Clone     []string `json:"clone"`
	Build     []string `json:"build"`
	BuildNote string   `json:"build_comment"`
	Then      string   `json:"then"`
	Run       []string `json:"run"`
	ServeNote string   `json:"serve_comment"`
	More      string   `json:"more"`
	// NoteRelease and ThenRelease replace Note and Then on the home page
	// once the release exists (public-repository switch on): building
	// from source is then the alternative to the download, and the run
	// step follows a download or go install as well as a build, so it
	// cannot say bin/.
	NoteRelease string `json:"note_release"`
	ThenRelease string `json:"then_release"`
}

// decision is one card of "How Graphvein decides".
type decision struct {
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Rank  string `json:"rank"`
	Body  string `json:"body"`
}

// verified is one item of "How it is verified": it links a published page,
// a repository path (switch on only) or nothing.
type verified struct {
	Title   string `json:"title"`
	Body    string `json:"body"`
	Page    string `json:"page"`
	Repo    string `json:"repo"`
	Planned bool   `json:"planned"`
}

// number is one entry of site/content/numbers.json. The build fails when
// Quote is not in File, or when a digit of Show is not in Quote.
type number struct {
	ID    string `json:"id"`
	Show  string `json:"show"`
	File  string `json:"file"`
	Quote string `json:"quote"`
	// Pending says what is still missing while the number is not known
	// (Show and Quote are then empty). The page shows an open place, which
	// a build for release refuses.
	Pending string `json:"pending"`
}

// mediaManifest is site/content/media.json: every image and terminal
// transcript the site shows, with how it was made.
type mediaManifest struct {
	// Hero is the hero clip's first frame as a picture: the source of the
	// social image. The home page draws the same frame itself (home.json,
	// trace).
	Hero string `json:"hero"`
	// HeroVideo lists the hero clip's variants, one per theme and width.
	// site.js plays the one that fits over the page's own first frame,
	// where the reader's motion, data and connection settings allow.
	HeroVideo []heroVideo `json:"hero_video,omitempty"`
	// Tour is the long clip of the features page.
	Tour   *tour       `json:"tour,omitempty"`
	Social string      `json:"social"`
	Files  []mediaFile `json:"files"`
	Assets []asset     `json:"assets"`
}

// heroVideo is one variant of the hero clip in two encodings, each a file
// of site/media with a manifest entry of kind video: WebM first, MP4 for
// browsers without WebM.
type heroVideo struct {
	Theme  string `json:"theme"` // light or dark
	Narrow bool   `json:"narrow"`
	WebM   string `json:"webm"`
	MP4    string `json:"mp4"`
}

// tour is the long clip in two encodings and its poster (a screenshot
// entry).
type tour struct {
	Title   string `json:"title"`
	WebM    string `json:"webm"`
	MP4     string `json:"mp4"`
	Poster  string `json:"poster"`
	Caption string `json:"caption"`
}

// mediaFile is one manifest entry of a screenshot, a transcript, a video
// or an image derived from a screenshot.
type mediaFile struct {
	File              string   `json:"file"`
	Kind              string   `json:"kind"` // screenshot, terminal, video or derived
	MainCommit        string   `json:"main_commit"`
	ExtractorVersion  string   `json:"extractor_version"`
	Corpus            string   `json:"corpus"`
	CorpusRepository  string   `json:"corpus_repository"`
	CorpusPin         string   `json:"corpus_pin"`
	Viewport          viewport `json:"viewport"`
	DeviceScaleFactor float64  `json:"device_scale_factor"`
	Theme             string   `json:"theme"`
	Shown             string   `json:"shown"`
	Command           string   `json:"command"`
	DerivedFrom       string   `json:"derived_from"`
	Text              string   `json:"text"` // words drawn on a derived image
	Crop              *cropBox `json:"crop,omitempty"`
	// Dark names the dark-theme twin of a light screenshot: the same view,
	// layout and crop box, taken with the app in dark mode. The site shows
	// screenshots in the theme opposite to the page's (a dark screenshot on
	// a light page and the other way round), so both read as pictures of
	// the app rather than as part of the page.
	Dark string `json:"dark,omitempty"`
	// DemoEdit marks a screenshot of a change made only to show the
	// feature (a one-line edit in a copy of the corpus, not an upstream
	// change). Its caption must say so.
	DemoEdit bool   `json:"demo_edit,omitempty"`
	Alt      string `json:"alt"`
	Caption  string `json:"caption"`
	// WebP records the WebP copies of a screenshot that
	// site/tools/webp.py wrote next to it (Go has no WebP encoder, so they
	// are committed): the SHA-256 of the PNG they were made from, and the
	// widths written for the whole screenshot and for its crop box. The
	// build refuses copies made from another PNG or crop box.
	WebP *webpRecord `json:"webp,omitempty"`
}

// webpRecord is a screenshot's WebP copies as site/tools/webp.py wrote
// them.
type webpRecord struct {
	PNGSHA256  string   `json:"png_sha256"`
	Widths     []int    `json:"widths"`
	CropFrom   *cropBox `json:"crop_from,omitempty"`
	CropWidths []int    `json:"crop_widths,omitempty"`
}

type viewport struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// asset is an image that is not a screenshot (logo, icons).
type asset struct {
	File   string `json:"file"`
	Source string `json:"source"`
}

// docsConfig is site/content/docs.json: which public docs become pages,
// the pages held back, and the docs sidebar.
type docsConfig struct {
	Sources  []string       `json:"sources"`
	Withheld []withheldPage `json:"withheld"`
	Sidebar  []sidebarGroup `json:"sidebar"`
}

// withheldPage is a source page not published yet, with the reason.
type withheldPage struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

type sidebarGroup struct {
	Group string        `json:"group"`
	Items []sidebarItem `json:"items"`
}

// sidebarItem names a published page (Page) or a generated one (URL).
type sidebarItem struct {
	Page  string `json:"page"`
	URL   string `json:"url"`
	Title string `json:"title"`
}

// content is everything read from the site directory.
type content struct {
	Config  siteConfig
	Home    homeCopy
	Numbers []number
	Media   mediaManifest
	Docs    docsConfig
	// Features is content/features.json: the home page's map of what
	// Graphvein answers and the feature pages it links.
	Features featuresCopy
	// Stale is content/stale-media.json: the media the build accepts
	// although they were taken with an older extractor version.
	Stale staleMedia
	// Comparison is content/comparison.json, or nil when the site has none
	// or does not publish it.
	Comparison *comparison
}

// staleMedia lists, file by file, the media kept although they were taken
// with an older extractor version than the code's. The build accepts a
// stale medium only when it is listed here, and refuses a listed medium
// that is no longer stale, so the list is emptied once the media are
// retaken. A missing file is an empty list.
type staleMedia struct {
	About string       `json:"about"`
	Files []staleEntry `json:"files"`
}

// staleEntry is one allowed stale medium: the extractor version it was
// taken with (the manifest's), the check its caption, alt and shown texts
// passed against the current release, and, when the picture shows
// something the current release does differently, the note the page
// shows under it ({id} placeholders expand from the number registry).
type staleEntry struct {
	File      string `json:"file"`
	TakenWith string `json:"taken_with"`
	Checked   string `json:"checked"`
	Note      string `json:"note,omitempty"`
}

func loadJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("reading %s: %w", path, err)
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("parsing %s: %w", path, err)
	}
	return nil
}

// loadContent reads site.json and the content files of a site directory.
func loadContent(siteDir string) (*content, error) {
	c := &content{}
	files := []struct {
		name string
		v    any
	}{
		{"site.json", &c.Config},
		{"content/home.json", &c.Home},
		{"content/numbers.json", &c.Numbers},
		{"content/media.json", &c.Media},
		{"content/docs.json", &c.Docs},
		{"content/features.json", &c.Features},
	}
	for _, f := range files {
		if err := loadJSON(filepath.Join(siteDir, filepath.FromSlash(f.name)), f.v); err != nil {
			return nil, err
		}
	}
	if c.Config.PublicRepository && !strings.HasPrefix(c.Config.Repository, "https://github.com/") {
		return nil, fmt.Errorf("site.json: repository must be a https://github.com/ address")
	}
	stale := filepath.Join(siteDir, "content", "stale-media.json")
	if _, err := os.Stat(stale); err == nil {
		if err := loadJSON(stale, &c.Stale); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	comparison, err := loadComparison(siteDir)
	if err != nil {
		return nil, err
	}
	c.Comparison = comparison
	c.Config.SiteURL = strings.TrimSuffix(c.Config.SiteURL, "/")
	return c, nil
}

var placeholder = regexp.MustCompile(`\{([a-z0-9-]+)\}`)

// expand replaces {id} placeholders with the registry's text for id.
func (c *content) expand(s string) (string, error) {
	var missing []string
	out := placeholder.ReplaceAllStringFunc(s, func(m string) string {
		id := m[1 : len(m)-1]
		for _, n := range c.Numbers {
			if n.ID == id {
				if n.Pending != "" {
					return pendingText(n.Pending)
				}
				return n.Show
			}
		}
		missing = append(missing, id)
		return m
	})
	if len(missing) > 0 {
		return "", fmt.Errorf("unknown number id %s in %q", strings.Join(missing, ", "), s)
	}
	return out, nil
}
