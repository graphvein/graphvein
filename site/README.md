# Graphvein website

The static website of Graphvein: a home page and the public docs, built by
a small Go program in this folder (its own module; the only dependency is
goldmark). Design, hosting and checks: [ADR 0091](../docs/adr/0091-project-website.md);
feature pages and WebP screenshots: [ADR 0105](../docs/adr/0105-website-feature-pages-and-webp.md).

## Build

From this folder, with Go 1.24 or newer:

```bash
go run . -out dist        # writes dist/ (ignored by Git)
go run . -preview -out dist  # a draft: open places and stale media are marked, not refused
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
- no page and no file of `docs/releases/` has an open place, written
  `[[pending: what belongs there]]`;
- the comparison with other tools has all seven kinds of question, and its
  charts are drawn only when every tool has a verdict for every question;
- every link inside the site and every fragment resolves;
- the README's `<!-- site:lead -->` block equals the lead and the line
  under it in `content/home.json`, and the status section and table are
  read from the README's `site:status` and `site:status-table` blocks.

## Where things are

| Path | What |
|---|---|
| `site.json` | the public-repository switch (`public_repository`, on since the first release) and the site address (`site_url`, the canonical address used for canonical links and the social image) |
| `content/home.json` | every sentence of the home page; numbers only as `{id}` placeholders. `show` switches three parts: `bars` (one bar per project instead of the block on the checked links), `chart` (the comparison with other tools) and `tokens` (a line on tokens in that chart) |
| `content/features.json` | the three close-ups under "What you can ask it", the map of what Graphvein answers (groups and cards) and the feature pages (`/features/<name>/`), checked like `home.json` |
| `content/numbers.json` | the number registry: id, text shown, evidence file, exact quote |
| `content/comparison.json` | the comparison with other tools: the one source of the home page's chart and of `/how-we-measured/`: verdicts, items, tokens and cost, filled by `tools/comparison.py`. `publish: false` leaves both out |
| `content/how-we-measured.md` | the text of `/how-we-measured/`; `{name}` places are filled from `comparison.json` |
| `content/media.json` | the manifest of every picture, transcript and clip, with the hero clip (`hero`, `hero_video`), the tour of the features page (`tour`) and the social image |
| `content/docs.json` | which docs become pages, the withheld pages, the docs sidebar |
| `media/` | screenshots (PNG) and their WebP copies, the transcripts and the social preview image |
| `theme/` | templates, style sheet, `site.js` (theme switch and screenshot lightbox), the star-count script, logo and icons |
| `tools/pictures.cjs` | takes every picture, transcript and clip of the site and the README from one binary (Node and Playwright, git, ffmpeg, Python 3 with Pillow) |
| `tools/scenes.cjs` | what it takes: the repositories at their pins, each picture's steps, crop box, caption, alt text and the words these rely on |
| `tools/clip.cjs` | films the hero clip: the trace of the built home page, then parts of screenshots of the app; run by `pictures.cjs` |
| `tools/comparison.py` | writes a run's tables into `content/comparison.json` (Python 3) |
| `tools/webp.py` | writes the WebP copies of every screenshot and records them in `content/media.json` (Python 3 with Pillow; Go has no WebP encoder) |
| `tools/social.cjs` | renders `media/social.png` from the lead and the clip's first frame (Node and Playwright) |
| `tools/check-layout.cjs` | the local layout check run by `scripts/check-site.sh` |
| `testdata/fixture/` | a small repository and site for the tests (no ignore files, no renamed paths) |
| `testdata/golden/` | the fixture's generated output; update with `go test -run TestFixtureGolden -update` and review the diff |

## Retaking the pictures

Every picture, transcript and clip comes from one command, run with the
release build:

```sh
node site/tools/pictures.cjs --binary bin/graphvein --work /tmp/pictures
```

It checks the repositories out at their pins, indexes and serves each one,
and writes the files, their crops and a `report.json` into
`/tmp/pictures/media`. No code of the repositories is run. The website does
not change yet. `--only` takes single scenes or repositories, `--keep-index`
reuses the indexes, `--repos DIR` copies from checkouts that are already
there, and `--index` checks out and indexes without taking pictures.

Each scene in `tools/scenes.cjs` lists the words its caption and alt text
rely on. When the picture does not show one of them, the run says so and
ends with status 1: look at the picture, then correct the texts or the
steps. Look at the crops of a clean run too, in light and dark: the check
reads words, not looks.

Then run the same command with `--keep-index --apply`. It copies the files
into `media/` and `docs/images/`, writes the manifest, empties
`content/stale-media.json`, and makes the WebP copies and the social image.
It changes nothing when a scene is missing or failed.

## Adding pictures

The first screen shows the trace of `content/home.json` as text. The hero
clip lies over it and starts with the same picture: `hero_video` names four
variants (light and dark, wide and narrow), each a WebM and an MP4 file, and
`hero` the still of the first frame. `site.js` adds the variant that fits
the page's theme and width, only when the reader has not asked for reduced
motion, Save-Data is off and the connection is not 2g or 3g. After a change
of the trace, film the clip again (`--only hero`): it compares the names,
lines and marks of the trace with the index and stops when one differs.
`tour` names the longer clip of `/features/`, recorded with `scripts/hero`.

A feature page names its screenshots in `content/features.json`. After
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
