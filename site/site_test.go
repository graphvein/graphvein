package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite testdata/golden from the fixture build")

// fixture copies testdata/fixture to a temporary directory, adds the
// withheld page (its words are built here so no committed file carries
// them), applies edit, and returns the build options.
func fixture(t *testing.T, edit func(repo, siteDir string)) options {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("testdata/fixture")); err != nil {
		t.Fatal(err)
	}
	repo, siteDir := filepath.Join(dir, "repo"), filepath.Join(dir, "site")
	held := "# ADR 0002 - Held back\n\n**Status:** Proposed\n\nWritten in " + "session" + " 4 by a " + "unit" + " Q.\n"
	writeFile(t, filepath.Join(repo, "docs/adr/0002-held.md"), held)
	if edit != nil {
		edit(repo, siteDir)
	}
	return options{Root: repo, Site: siteDir, Theme: "theme"}
}

func writeFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func replaceIn(t *testing.T, p, old, new string) {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), old) {
		t.Fatalf("%s does not contain %q", p, old)
	}
	writeFile(t, p, strings.Replace(string(data), old, new, 1))
}

func mustBuild(t *testing.T, opt options) *site {
	t.Helper()
	s, err := build(opt)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	return s
}

// TestFixtureGolden builds the fixture and compares every generated file
// with testdata/golden: text files byte for byte, binary files by size and
// SHA-256 in files.txt.
func TestFixtureGolden(t *testing.T) {
	s := mustBuild(t, fixture(t, nil))
	if len(s.problems) > 0 {
		t.Fatalf("checks failed:\n%s", strings.Join(s.problems, "\n"))
	}
	var list []string
	got := map[string][]byte{}
	for _, p := range s.outputPaths() {
		if isText(p) {
			got[p] = s.out[p]
			list = append(list, p)
		} else if strings.HasSuffix(p, ".png") {
			list = append(list, p+" "+pngDigest(t, s.out[p]))
		} else {
			list = append(list, fmt.Sprintf("%s %d %x", p, len(s.out[p]), sha256.Sum256(s.out[p])))
		}
	}
	got["files.txt"] = []byte(strings.Join(list, "\n") + "\n")
	golden := filepath.Join("testdata", "golden")
	if *update {
		if err := os.RemoveAll(golden); err != nil {
			t.Fatal(err)
		}
		for p, data := range got {
			writeFile(t, filepath.Join(golden, filepath.FromSlash(p)), string(data))
		}
		return
	}
	want := map[string]bool{}
	err := filepath.WalkDir(golden, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(golden, p)
		want[filepath.ToSlash(rel)] = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for p := range got {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		data, err := os.ReadFile(filepath.Join(golden, filepath.FromSlash(p)))
		if err != nil {
			t.Errorf("%s: not in the golden output (run go test -update and review)", p)
			continue
		}
		if string(data) != string(got[p]) {
			t.Errorf("%s differs from its golden file (run go test -update and review the diff)", p)
			if p == "files.txt" {
				// Binary outputs are compared by size and hash; show both
				// lists so a mismatch seen only on another machine can be
				// diagnosed from the log.
				t.Logf("golden files.txt:\n%s\ngenerated files.txt:\n%s", data, got[p])
			}
		}
		delete(want, p)
	}
	for p := range want {
		t.Errorf("%s: in the golden output but no longer generated", p)
	}
}

// expectProblem builds the fixture after edit and wants a failed check
// whose message contains want.
func expectProblem(t *testing.T, want string, edit func(repo, siteDir string)) {
	t.Helper()
	s := mustBuild(t, fixture(t, edit))
	for _, p := range s.problems {
		if strings.Contains(p, want) {
			return
		}
	}
	t.Errorf("no check failed with %q; problems:\n%s", want, strings.Join(s.problems, "\n"))
}

func TestChecksFail(t *testing.T) {
	cases := []struct {
		name, want string
		edit       func(repo, siteDir string)
	}{
		{"quote missing from its evidence", "the quote is not in docs/evidence/link-precision.md", func(repo, _ string) {
			replaceIn(t, filepath.Join(repo, "docs/evidence/link-precision.md"), "| all | 9 | 9 |", "| all | 9 | 8 |")
		}},
		{"shown digit not in the quote", "8 is shown but not in the quote", func(_, site string) {
			replaceIn(t, filepath.Join(site, "content/numbers.json"), `"show": "9 of 9"`, `"show": "9 of 8"`)
		}},
		{"number written outside the registry", "a number outside a {placeholder}", func(_, site string) {
			replaceIn(t, filepath.Join(site, "content/home.json"), `"label": "without"`, `"label": "without 2 things"`)
		}},
		{"page number outside the registry", "shows numbers that are not in the registry: 7", func(repo, _ string) {
			replaceIn(t, filepath.Join(repo, "README.md"), "**Pre-release.**", "**Pre-release, 7 routes.**")
		}},
		{"stale screenshot", "taken with extractors-7, but the code is extractors-8", func(repo, _ string) {
			replaceIn(t, filepath.Join(repo, "internal/index/index.go"), "extractors-7", "extractors-8")
		}},
		{"image without manifest entry", "media/extra.png has no entry in media.json", func(_, site string) {
			writeFile(t, filepath.Join(site, "media/extra.png"), "not really a png")
		}},
		{"social image with an old lead", "regenerate it", func(_, site string) {
			replaceIn(t, filepath.Join(site, "content/home.json"), `"lead": "Which calls hit this route?"`, `"lead": "Which calls reach this route?"`)
		}},
		{"README lead differs", "README.md lead block differs", func(repo, _ string) {
			replaceIn(t, filepath.Join(repo, "README.md"), "**Which calls hit this route?**", "The fixture links calls.")
		}},
		{"private path in a page", "contains [\"docs/private\"", func(repo, _ string) {
			replaceIn(t, filepath.Join(repo, "docs/known-gaps.md"), "Calls are Best effort", "See docs/private for more. Calls are Best effort")
		}},
		{"reference pattern of the public tree check", "names", func(repo, _ string) {
			replaceIn(t, filepath.Join(repo, "docs/known-gaps.md"), "Calls are Best effort", "See X01-names.md. Calls are Best effort")
		}},
		{"work words in a published page", "withhold it in docs.json", func(repo, _ string) {
			replaceIn(t, filepath.Join(repo, "docs/known-gaps.md"), "Calls are Best effort", "Decided by the "+"orchestrator. Calls are Best effort")
		}},
		{"work words in a page's prose next to code", "withhold it in docs.json", func(repo, _ string) {
			replaceIn(t, filepath.Join(repo, "docs/known-gaps.md"), "Calls are Best effort", "`Enter a value`, said this "+"session. Calls are Best effort")
		}},
		{"dark twin without an entry", "its dark twin hero-night.png has no entry", func(_, site string) {
			replaceIn(t, filepath.Join(site, "content/media.json"), `"dark": "hero-dark.png"`, `"dark": "hero-night.png"`)
		}},
		{"dark twin with another crop box", "has another crop box", func(_, site string) {
			replaceIn(t, filepath.Join(site, "content/media.json"), `"x": 1,`, `"x": 2,`)
		}},
		{"dark twin that is light", "must be dark and have no twin", func(_, site string) {
			replaceIn(t, filepath.Join(site, "content/media.json"), `"theme": "dark"`, `"theme": "light"`)
		}},
		{"demo edit without saying so", "needs a caption that says it is a demo edit", func(_, site string) {
			replaceIn(t, filepath.Join(site, "content/media.json"), `"caption": "Stand-in screenshot 1.",`, `"caption": "Stand-in screenshot 1.", "demo_edit": true,`)
		}},
		{"tour naming no video entry", `tour: "clip.webm" is not a video entry`, func(_, site string) {
			replaceIn(t, filepath.Join(site, "content/media.json"), `"hero": "hero.png",`, `"hero": "hero.png", "tour": {"webm": "clip.webm", "mp4": "clip.mp4", "poster": "hero.png"},`)
		}},
		{"video without a manifest entry", "media/clip.webm: a video needs an entry of kind video", func(_, site string) {
			writeFile(t, filepath.Join(site, "media/clip.webm"), "not really a video")
		}},
		{"WebP copies of another PNG", "the WebP copies were made from another PNG", func(_, site string) {
			replaceIn(t, filepath.Join(site, "content/media.json"), `"png_sha256": "0`, `"png_sha256": "1`)
		}},
		{"WebP copy missing", "site/media has no hero-crop-4w.webp", func(_, site string) {
			if err := os.Remove(filepath.Join(site, "media/hero-crop-4w.webp")); err != nil {
				t.Fatal(err)
			}
		}},
		{"WebP copy of another width", "is 8 px wide, not 4", func(_, site string) {
			data, err := os.ReadFile(filepath.Join(site, "media/hero-8w.webp"))
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(site, "media/hero-crop-4w.webp"), string(data))
		}},
		{"WebP copy left over", "media.json lists no copy of that width", func(_, site string) {
			data, err := os.ReadFile(filepath.Join(site, "media/hero-8w.webp"))
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(site, "media/hero-1200w.webp"), string(data))
		}},
		{"WebP copies of another crop box", "were made from another crop box", func(_, site string) {
			replaceIn(t, filepath.Join(site, "content/media.json"), `"crop_from": {
          "x": 1,`, `"crop_from": {
          "x": 2,`)
		}},
		{"feature card label too long", "must be one to four words", func(_, site string) {
			replaceIn(t, filepath.Join(site, "content/features.json"), `"label": "Callers"`, `"label": "Callers of every route here"`)
		}},
		{"number outside the registry in a feature page", "features.json: a number outside a {placeholder}", func(_, site string) {
			replaceIn(t, filepath.Join(site, "content/features.json"), `"Pick a route."`, `"Pick one of 3 routes."`)
		}},
		{"feature page with one screenshot", "at least two screenshots or transcripts", func(_, site string) {
			replaceIn(t, filepath.Join(site, "content/features.json"), `"transcript": "term.txt"`, `"transcript": ""`)
		}},
		{"withheld page that is clean", "it is clean now", func(repo, _ string) {
			writeFile(t, filepath.Join(repo, "docs/adr/0002-held.md"), "# ADR 0002 - Held back\n\n**Status:** Proposed\n")
		}},
		{"link to a private path", "points to a private path", func(repo, _ string) {
			replaceIn(t, filepath.Join(repo, "docs/known-gaps.md"), "## Calls", "See [the plan](private/plan.md).\n\n## Calls")
		}},
		{"broken repository link", "does not exist", func(repo, _ string) {
			replaceIn(t, filepath.Join(repo, "docs/known-gaps.md"), "## Calls", "See [gone](gone.md).\n\n## Calls")
		}},
		{"broken anchor", `has no id "nowhere"`, func(repo, _ string) {
			replaceIn(t, filepath.Join(repo, "docs/known-gaps.md"), "## Calls", "See [this](#nowhere).\n\n## Calls")
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { expectProblem(t, c.want, c.edit) })
	}
}

// TestWorkWordsInCode checks that the work-word check reads prose only: a
// UI label or identifier quoted as code that reads like one (the Try it
// out label "Enter a value for this session") does not withhold a page.
func TestWorkWordsInCode(t *testing.T) {
	s := mustBuild(t, fixture(t, func(repo, _ string) {
		replaceIn(t, filepath.Join(repo, "docs/known-gaps.md"), "Calls are Best effort", "The button `Enter a value for this "+"session` keeps it.\n\n```\nthis "+"session\n```\n\nCalls are Best effort")
	}))
	if len(s.problems) > 0 {
		t.Fatalf("checks failed:\n%s", strings.Join(s.problems, "\n"))
	}
}

// TestStyleSheetsClose checks that every block of the style sheets is
// closed: the build appends rules to them, which an open block would limit to
// its own condition.
func TestStyleSheetsClose(t *testing.T) {
	for _, name := range []string{"style.css", "compare.css"} {
		css, err := os.ReadFile(filepath.Join("theme/static", name))
		if err != nil {
			t.Fatal(err)
		}
		if n, m := strings.Count(string(css), "{"), strings.Count(string(css), "}"); n != m {
			t.Errorf("%s: %d opening and %d closing braces", name, n, m)
		}
	}
}

// TestBars checks that a docs page's table of shares becomes bars with the
// table's own numbers, and that a wrong share or another form is refused.
func TestBars(t *testing.T) {
	s := mustBuild(t, fixture(t, nil))
	page := string(s.out["docs/evidence/link-precision/index.html"])
	for _, want := range []string{`<li><b>demo &amp; <code>more</code></b>`, `<span class="fb"><small>before</small> <span class="fbar" aria-hidden="true"><i class="p13"></i></span> <strong>13%</strong> <small>1 of 8</small></span>`, `<span class="fb now"><small>now</small> <span class="fbar" aria-hidden="true"><i class="p75"></i>`} {
		if !strings.Contains(page, want) {
			t.Errorf("evidence page lacks %s", want)
		}
	}
	if !strings.Contains(string(s.out["assets/style.css"]), ".fbar .p75{width:75%}") {
		t.Error("style.css has no width for the bar")
	}
	for _, bad := range []string{"3 of 4 (74%)", "3 of 0 (75%)", "75%"} {
		_, err := build(fixture(t, func(repo, _ string) {
			replaceIn(t, filepath.Join(repo, "docs/evidence/link-precision.md"), "3 of 4 (75%)", bad)
		}))
		if err == nil || !strings.Contains(err.Error(), "site:bars") {
			t.Errorf("%s: want an error about site:bars, got %v", bad, err)
		}
	}
}

// TestHomeResults checks the results of the home page: each number comes
// from the registry, and a number that is still open marks the page and
// fails a build for release.
func TestHomeResults(t *testing.T) {
	s := mustBuild(t, fixture(t, nil))
	home := string(s.out["index.html"])
	for _, want := range []string{`<strong>9 of 9</strong> <span>without</span> <small>points</small>`, `Calls linked: 9%.`, `href="/docs/evidence/link-precision/#headline"`, `aria-label="How we measured the points"`} {
		if !strings.Contains(home, want) {
			t.Errorf("home page lacks %s", want)
		}
	}
	open := func(_, site string) {
		replaceIn(t, filepath.Join(site, "content/numbers.json"), `"show": "9%",`, `"show": "", "pending": "the share",`)
		replaceIn(t, filepath.Join(site, "content/numbers.json"), `"quote": "| share | 9% |"`, `"quote": ""`)
	}
	expectProblem(t, "index.html: open place: the share", open)
	opt := fixture(t, open)
	opt.Preview = true
	if s := mustBuild(t, opt); len(s.problems) > 0 || !strings.Contains(string(s.out["index.html"]), `<mark class="pending">To be added: the share</mark>`) {
		t.Errorf("the preview does not mark the open number: %v", s.problems)
	}
	expectProblem(t, "a pending number has no value", func(_, site string) {
		replaceIn(t, filepath.Join(site, "content/numbers.json"), `"show": "9%",`, `"show": "9%", "pending": "the share",`)
	})
	expectProblem(t, "unknown number id nope", func(_, site string) {
		replaceIn(t, filepath.Join(site, "content/home.json"), `"number": "links"`, `"number": "nope"`)
	})
	expectProblem(t, `has no id "nowhere"`, func(_, site string) {
		replaceIn(t, filepath.Join(site, "content/home.json"), `"source_anchor": "headline"`, `"source_anchor": "nowhere"`)
	})
	expectProblem(t, "a number outside a {placeholder}", func(_, site string) {
		replaceIn(t, filepath.Join(site, "content/home.json"), `"of": "points"`, `"of": "of 7"`)
	})
}

// TestHeroClip checks that the first screen's picture is text, that the
// clip's four variants reach the video element without a source (site.js
// adds the one that fits), and that a set with one missing is refused.
func TestHeroClip(t *testing.T) {
	clips := func(n int) func(_, site string) {
		return func(_, site string) {
			var list, files []string
			for i, v := range []string{"light", "dark", "light-narrow", "dark-narrow"}[:n] {
				list = append(list, fmt.Sprintf(`{"theme": %q, "narrow": %v, "webm": "%s.webm", "mp4": "%s.mp4"}`, strings.TrimSuffix(v, "-narrow"), i > 1, v, v))
				for _, ext := range []string{"webm", "mp4"} {
					files = append(files, fmt.Sprintf(`{"file": "%s.%s", "kind": "video", "main_commit": "0", "extractor_version": "extractors-7", "corpus": "demo", "corpus_pin": "abc", "shown": "x", "alt": "x"}`, v, ext))
					writeFile(t, filepath.Join(site, "media", v+"."+ext), "stand-in")
				}
			}
			replaceIn(t, filepath.Join(site, "content/media.json"), `"hero": "hero.png",`, `"hero": "hero.png", "hero_video": [`+strings.Join(list, ", ")+`],`)
			replaceIn(t, filepath.Join(site, "content/media.json"), `"files": [`, `"files": [`+strings.Join(files, ", ")+`,`)
		}
	}
	s := mustBuild(t, fixture(t, clips(4)))
	if len(s.problems) > 0 {
		t.Fatalf("checks failed:\n%s", strings.Join(s.problems, "\n"))
	}
	home := string(s.out["index.html"])
	for _, want := range []string{`<b>One route</b>, drawn`, `<span class="mark">Inferred</span>`, ` hidden data-light-webm="/media/light.webm" data-light-mp4="/media/light.mp4"`, `data-darknarrow-mp4="/media/dark-narrow.mp4"></video><button type="button" class="clip-btn" hidden>`} {
		if !strings.Contains(home, want) {
			t.Errorf("home page lacks %s", want)
		}
	}
	expectProblem(t, "hero_video: 3 variants", clips(3))
}

// TestThemeVariants checks that a screenshot with a dark twin is written in
// both variants, each marked for the page theme it shows on, that the
// lightbox links of a feature lead to the variant shown, and that the
// theme switch and its script are on every page.
func TestThemeVariants(t *testing.T) {
	s := mustBuild(t, fixture(t, nil))
	home := string(s.out["index.html"])
	feature := string(s.out["features/callers/index.html"])
	for _, want := range []string{
		`<a class="zoom shot-dark" href="/media/hero-dark.png" data-preview="/media/hero-dark-8w.webp"`, `src="/media/hero-dark-crop.png"`,
		`<a class="zoom shot-light" href="/media/hero.png" data-preview="/media/hero-8w.webp"`, `src="/media/hero-crop.png"`,
		`srcset="/media/hero-crop-4w.webp 4w"`, `srcset="/media/hero-dark-crop-4w.webp 4w"`, `loading="lazy"`,
	} {
		if !strings.Contains(feature, want) {
			t.Errorf("feature page lacks %s", want)
		}
	}
	// A close-up of the home page has the page's own theme.
	for _, want := range []string{
		`<span class="on-light"><picture><source type="image/webp" srcset="/media/hero-crop-4w.webp 4w"`,
		`<span class="on-dark"><picture><source type="image/webp" srcset="/media/hero-dark-crop-4w.webp 4w"`,
		`data-theme-choice="system"`, `<script src="/assets/site.js"></script>`,
	} {
		if !strings.Contains(home, want) {
			t.Errorf("home page lacks %s", want)
		}
	}
	if strings.Contains(home, "<script>") {
		t.Error("a page has an inline script")
	}
	if !strings.Contains(string(s.out["docs/known-gaps/index.html"]), `data-theme-choice="dark"`) {
		t.Error("a docs page has no theme switch")
	}
}

// TestWebPWidths checks the widths of the WebP copies and the names they
// are found by.
func TestWebPWidths(t *testing.T) {
	for _, c := range []struct {
		w    int
		want []int
	}{{2880, []int{800, 1200, 1800}}, {1800, []int{800, 1200, 1800}}, {1335, []int{800, 1200, 1335}}, {1200, []int{800, 1200}}, {8, []int{8}}} {
		if got := webpWidths(c.w); fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("webpWidths(%d) = %v, want %v", c.w, got, c.want)
		}
	}
	for name, want := range map[string]string{"a-light-800w.webp": "a-light.png 800", "a-light-crop-1335w.webp": "a-light-crop.png 1335", "a-800.webp": "", "a-x800w.webp": ""} {
		png, w, ok := sourceOfWebP(name)
		got := ""
		if ok {
			got = fmt.Sprintf("%s %d", png, w)
		}
		if got != want {
			t.Errorf("sourceOfWebP(%q) = %q, want %q", name, got, want)
		}
	}
}

// TestPrivateFilesAreNotRead checks that the build never opens a private
// path, even one the docs name.
func TestPrivateFilesAreNotRead(t *testing.T) {
	s := mustBuild(t, fixture(t, nil))
	for _, p := range s.tree.ReadPaths() {
		if p == "AGENTS.md" || p == "NOTES.md" || strings.HasPrefix(p, "docs/private/") {
			t.Errorf("the build read %s", p)
		}
	}
	if _, err := s.tree.ReadFile("docs/private/plan.md"); err == nil {
		t.Error("reading a private file succeeded")
	}
}

// TestPublicSwitch checks both states of the public-repository switch:
// off, nothing links to or calls GitHub; on, the star button, its script
// and the GitHub links appear and the content security policy allows
// only the GitHub API.
func TestPublicSwitch(t *testing.T) {
	off := mustBuild(t, fixture(t, nil))
	if _, ok := off.out["assets/star.js"]; ok {
		t.Error("star.js is published with the switch off")
	}
	if h := string(off.out["_headers"]); !strings.Contains(h, "connect-src 'none'") || !strings.Contains(h, "X-Robots-Tag: noindex") {
		t.Errorf("headers with the switch off:\n%s", h)
	}
	for p, data := range off.out {
		if isText(p) && strings.Contains(string(data), "github.com") {
			t.Errorf("%s mentions github.com with the switch off", p)
		}
	}

	on := mustBuild(t, fixture(t, func(_, site string) {
		replaceIn(t, filepath.Join(site, "site.json"), `"public_repository": false`, `"public_repository": true`)
	}))
	if len(on.problems) > 0 {
		t.Fatalf("checks failed with the switch on:\n%s", strings.Join(on.problems, "\n"))
	}
	home := string(on.out["index.html"])
	// The GitHub link and the Star button always show with the switch
	// on; only the count waits for the API (hidden until star.js sets it).
	for _, want := range []string{`<a class="gh" href="https://github.com/example/fixture"`, `data-star-repo="example/fixture" data-star-min="100">`, `<span class="star-count" hidden>`, `src="/assets/star.js"`, "https://github.com/example/fixture/issues"} {
		if !strings.Contains(home, want) {
			t.Errorf("home page with the switch on lacks %s", want)
		}
	}
	// Once the release exists the main button leads to it; before, to
	// building from source.
	if want := `id="cta-primary" href="/download/">Download</a>`; !strings.Contains(home, want) {
		t.Errorf("home page with the switch on lacks %s", want)
	}
	if want := `id="cta-primary" href="/download/">Build from source</a>`; !strings.Contains(string(off.out["index.html"]), want) {
		t.Errorf("home page with the switch off lacks %s", want)
	}
	doc := string(on.out["docs/guide/1-start-here/index.html"])
	for _, want := range []string{"issues/new?template=docs-problem.yml&amp;page=docs%2Fguide%2F1-start-here.md", "https://github.com/example/fixture/blob/main/cmd/tool/main.go"} {
		if !strings.Contains(doc, want) {
			t.Errorf("docs page with the switch on lacks %s", want)
		}
	}
	// The download page links the latest release and shows the checksum,
	// provenance and first-run steps only with the switch on.
	dl := string(on.out["download/index.html"])
	for _, want := range []string{`href="https://github.com/example/fixture/releases/latest"`, "sha256sum -c", "gh attestation verify graphvein-*-linux-amd64.tar.gz --repo example/fixture", "Run anyway", "com.apple.quarantine", "go install github.com/example/fixture/cmd/graphvein@latest"} {
		if !strings.Contains(dl, want) {
			t.Errorf("download page with the switch on lacks %s", want)
		}
	}
	if strings.Contains(dl, "No release yet") {
		t.Error("download page with the switch on says there is no release")
	}
	if off := string(off.out["download/index.html"]); strings.Contains(off, "releases/latest") || !strings.Contains(off, "No release yet") {
		t.Error("download page with the switch off links a release")
	}
	if h := string(on.out["_headers"]); !strings.Contains(h, "connect-src https://api.github.com") || strings.Contains(h, "noindex") {
		t.Errorf("headers with the switch on:\n%s", h)
	}
}

// TestRealSite builds the real site from this repository with every
// check: the number registry against the evidence pages, the screenshot
// manifest, privacy, links, and the README sharing the home page's lead
// and status copy. A screenshot older than the extractor version is
// reported but does not fail here (the deploy build refuses it), so an
// extractor change does not need new screenshots in the same change; so is
// an open place of a draft (Preview).
func TestRealSite(t *testing.T) {
	s, err := build(options{Root: "..", Site: ".", Theme: "theme", AllowStaleMedia: true, Preview: true})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	for _, n := range s.notes {
		t.Log(n)
	}
	if len(s.problems) > 0 {
		t.Fatalf("%d check(s) failed:\n%s", len(s.problems), strings.Join(s.problems, "\n"))
	}
	var cfg siteConfig
	data, err := os.ReadFile("site.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	// The first release is tagged from this tree: the site links the
	// public repository and its releases, at its canonical address.
	if !cfg.PublicRepository {
		t.Error("site.json: the public-repository switch is off, but the release links need it")
	}
	if cfg.SiteURL != "https://graphvein.com" {
		t.Errorf("site.json: site_url %q, want the canonical https://graphvein.com", cfg.SiteURL)
	}
}

func TestGithubSlug(t *testing.T) {
	seen := map[string]int{}
	for _, c := range []struct{ in, want string }{
		{"Re-measurement after the fix", "re-measurement-after-the-fix"},
		{"After the follow-ups (committed bundler output, ADR 0085)", "after-the-follow-ups-committed-bundler-output-adr-0085"},
		{"`graphvein serve` flags", "graphvein-serve-flags"},
		{"Round 3", "round-3"},
		{"Round 3", "round-3-1"},
	} {
		if got := githubSlug(c.in, seen); got != c.want {
			t.Errorf("githubSlug(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// pngDigest describes a PNG by its size and decoded pixels. The encoded
// bytes of a re-encoded image (the crops) differ between machines even on
// the same Go version, so a byte hash would make the golden depend on the
// machine; the pixels do not.
func pngDigest(t *testing.T, data []byte) string {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decoding a generated PNG: %v", err)
	}
	b := img.Bounds()
	rgba := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
	return fmt.Sprintf("%dx%d pixels:%x", b.Dx(), b.Dy(), sha256.Sum256(rgba.Pix))
}

// staleList writes content/stale-media.json with the given entries.
func staleList(t *testing.T, siteDir string, entries ...staleEntry) {
	t.Helper()
	data, err := json.MarshalIndent(staleMedia{Files: entries}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(siteDir, "content/stale-media.json"), string(data))
}

// bumpVersion makes every fixture medium stale (taken with extractors-7,
// the code at extractors-8).
func bumpVersion(t *testing.T, repo string) {
	replaceIn(t, filepath.Join(repo, "internal/index/index.go"), "extractors-7", "extractors-8")
}

func fixtureStale(note string) []staleEntry {
	var out []staleEntry
	for _, f := range []string{"hero.png", "hero-dark.png", "term.txt", "social.png"} {
		e := staleEntry{File: f, TakenWith: "extractors-7", Checked: "Caption and alt text checked against v0.1."}
		if f == "hero.png" || f == "term.txt" {
			e.Note = note
		}
		out = append(out, e)
	}
	return out
}

// TestStaleMediaList checks the per-file allowance of stale media: the
// deploy build accepts a stale medium only when stale-media.json lists it,
// shows a listed note under the picture or transcript, and refuses a
// listed medium that is no longer stale.
func TestStaleMediaList(t *testing.T) {
	t.Run("listed passes and shows its note", func(t *testing.T) {
		s := mustBuild(t, fixture(t, func(repo, site string) {
			bumpVersion(t, repo)
			staleList(t, site, fixtureStale("Screenshot from v0.1. In v0.2 it links {links} calls.")...)
		}))
		if len(s.problems) > 0 {
			t.Fatalf("listed stale media failed the build:\n%s", strings.Join(s.problems, "\n"))
		}
		home, feature := string(s.out["index.html"]), string(s.out["features/callers/index.html"])
		want := "Screenshot from v0.1. In v0.2 it links 9 of 9 calls."
		if strings.Count(home, `class="shot-note hero-note">`+want) != 1 || strings.Count(feature, `<span class="shot-note">`+want) != 2 {
			t.Errorf("the note %q is not under the clip, the screenshot and the transcript", want)
		}
	})
	t.Run("no note, no markup", func(t *testing.T) {
		s := mustBuild(t, fixture(t, func(repo, site string) {
			bumpVersion(t, repo)
			staleList(t, site, fixtureStale("")...)
		}))
		if len(s.problems) > 0 {
			t.Fatalf("problems:\n%s", strings.Join(s.problems, "\n"))
		}
		if home := string(s.out["index.html"]); strings.Contains(home, "shot-note") {
			t.Error("a note is rendered without a note in the list")
		}
	})
	cases := []struct {
		name, want string
		edit       func(repo, siteDir string)
	}{
		{"unlisted stale medium", "media.json term.txt: taken with extractors-7, but the code is extractors-8", func(repo, site string) {
			bumpVersion(t, repo)
			staleList(t, site, fixtureStale("")[:2]...)
		}},
		{"listed medium no longer stale", "stale-media.json hero.png: taken with extractors-7, the code's version, so it is no longer stale", func(_, site string) {
			staleList(t, site, fixtureStale("")[0])
		}},
		{"listed with another version", `stale-media.json hero.png: taken_with "extractors-6", but media.json records extractors-7`, func(repo, site string) {
			bumpVersion(t, repo)
			e := fixtureStale("")
			e[0].TakenWith = "extractors-6"
			staleList(t, site, e...)
		}},
		{"listed file not in the manifest", "stale-media.json gone.png: no such entry in media.json", func(repo, site string) {
			bumpVersion(t, repo)
			staleList(t, site, append(fixtureStale(""), staleEntry{File: "gone.png", TakenWith: "extractors-7", Checked: "x"})...)
		}},
		{"listed without its check", "stale-media.json hero.png: say what its caption and alt text were checked against", func(repo, site string) {
			bumpVersion(t, repo)
			e := fixtureStale("")
			e[0].Checked = ""
			staleList(t, site, e...)
		}},
		{"note on a dark twin", "stale-media.json hero-dark.png: a dark twin shows no note", func(repo, site string) {
			bumpVersion(t, repo)
			e := fixtureStale("")
			e[1].Note = "In v0.2 it differs."
			staleList(t, site, e...)
		}},
		{"note with an unknown number", "no-such-number", func(repo, site string) {
			bumpVersion(t, repo)
			staleList(t, site, fixtureStale("In v0.2 {no-such-number} calls.")...)
		}},
		{"duplicate entry", "stale-media.json: duplicate entry hero.png", func(repo, site string) {
			bumpVersion(t, repo)
			staleList(t, site, append(fixtureStale(""), fixtureStale("")[0])...)
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { expectProblem(t, c.want, c.edit) })
	}
}
