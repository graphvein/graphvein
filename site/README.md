# Graphvein website

The static website of Graphvein: a home page and the public docs, built by
a small Go program in this folder (its own module; the only dependency is
goldmark). Design, hosting and checks: [ADR 0091](../docs/adr/0091-project-website.md);
feature pages and WebP screenshots: [ADR 0105](../docs/adr/0105-website-feature-pages-and-webp.md).

## Build

From this folder, with Go 1.24 or newer:

```bash
go run . -out dist        # writes dist/ (ignored by Git)
go test ./...             # fixture golden, failing-check cases, the real site
```

The build reads only files of the public snapshot (paths listed in
`scripts/public-exclude.txt` are refused) and writes nothing when a check
fails:

- every number on the home, feature, download, status and explanation pages comes from
  `content/numbers.json`, whose quotes must appear in their evidence files;
- every image has an entry in `content/media.json`, and screenshots and
  transcripts carry the extractor version of `internal/index/index.go`,
  unless `content/stale-media.json` lists the file: each entry names the
  version it was taken with, what its caption and alt text were checked
  against, and, when the picture shows something the current release does
  differently, the note shown under it. A listed file that is no longer
  stale fails the build, so the list is emptied once the media are
  retaken;
- every screenshot has its WebP copies (`tools/webp.py`) at the widths
  recorded in its entry, made from the current PNG and crop box;
- every feature page is in one group of the map, with a card label of one
  to four words, two or more screenshots or transcripts and a "What it
  does not do" list;
- no page names a private path, an internal record (the pattern of
  `scripts/check-public-tree.sh`) or, in its prose (code is skipped), how
  the work behind the project is organised; docs pages that do are listed under `withheld` in
  `content/docs.json` until their text is edited;
- every link inside the site and every fragment resolves;
- the README's `<!-- site:lead -->` block equals the lead and the line
  under it in `content/home.json`, and the status section and table are
  read from the README's `site:status` and `site:status-table` blocks.

## Where things are

| Path | What |
|---|---|
| `site.json` | the public-repository switch (`public_repository`, on since the first release) and the site address (`site_url`, the canonical address used for canonical links and the social image) |
| `content/home.json` | every sentence of the home page; numbers only as `{id}` placeholders |
| `content/features.json` | the map of what Graphvein answers (groups and cards) and the feature pages (`/features/<name>/`), checked like `home.json` |
| `content/numbers.json` | the number registry: id, text shown, evidence file, exact quote |
| `content/media.json` | the screenshot manifest: hero, social image, terminal transcript, gallery, every image |
| `content/docs.json` | which docs become pages, the withheld pages, the docs sidebar |
| `media/` | screenshots (PNG) and their WebP copies, the transcripts and the social preview image |
| `theme/` | templates, style sheet, `site.js` (theme switch and screenshot lightbox), the star-count script, logo and icons |
| `tools/webp.py` | writes the WebP copies of every screenshot and records them in `content/media.json` (Python 3 with Pillow; Go has no WebP encoder) |
| `tools/social.cjs` | renders `media/social.png` from the lead and the hero (Node and Playwright) |
| `tools/check-layout.cjs` | the local layout check run by `scripts/check-site.sh` |
| `testdata/fixture/` | a small repository and site for the tests (no ignore files, no renamed paths) |
| `testdata/golden/` | the fixture's generated output; update with `go test -run TestFixtureGolden -update` and review the diff |

To swap the hero or add gallery images, add the file to `media/` with its
manifest entry and change `hero` or `gallery` in `content/media.json`.
The hero can be a clip: `hero_video` names a WebM and an MP4 file of
`media/`, each with an entry of kind `video`, and `hero` its poster (a
screenshot entry without a dark twin, since the clip has one theme). The
page shows the poster at once; `site.js` adds the video's sources, WebM
first, only when the reader has not asked for reduced motion, Save-Data
is off and the connection is not 2g or 3g, and `scripts/check-site.sh`
checks both cases. A
feature page names its screenshots in `content/features.json`. After
adding or retaking a screenshot, run `python3 site/tools/webp.py` (the
build fails until then): pages serve the WebP copies at 800, 1200 and
1800 px with the PNG as fallback, and the lightbox shows the largest copy
until the PNG has loaded. A
`crop` box (x, y, w, h in source pixels) on an entry makes the build show
that part in the feature rows, linked to the whole screenshot.
Screenshots come in two themes: the light entry names its twin in
`dark` (same view, viewport and crop box), and the page shows the one
opposite to its own theme. Mark a screenshot of a demo edit with
`demo_edit: true`; its caption must say it is a demo edit.
After changing the lead, run `node tools/social.cjs` so the social image
shows it (the build fails until then).
