# ADR 0105 - Website feature pages and WebP screenshots

**Status:** Accepted (delegated review, 2026-12-13; released with v0.4.0, export pull request graphvein/graphvein#47, CI green)

## Context

The website (ADR 0091) showed every feature as a row on the home page
("What it does"): a sentence and one cropped screenshot each. With CLI
commands and MCP tools as entry points the list grew past what a reader
scans, and the home page loaded about 2.6 MB of PNG screenshots, each
served at its capture size (2880 px wide, or its crop) whatever the
screen.

The developer chose, from two end-to-end mockups (2026-12-10), a home page
whose hero and number band stay as they are, followed by a map of what
Graphvein answers: eight cards in three groups ("Understand a codebase",
"Change it safely", "Check the answers, use them from an agent"), each card
an icon, a label of one to four words, the reader's question and at most
one detail line, linking to one page per feature. Each feature page has the
same layout: the features on the side, a facts box, short sections with two
or three screenshots or transcripts, and "What it does not do".

## Options considered

1. Keep the rows and add one for CLI and MCP. Rejected: the page was
   already too long to scan, and each feature had room for one screenshot.
2. Feature pages as Markdown docs pages. Rejected: docs pages have no
   screenshot manifest, number check or theme twins, and the copy would
   not be checked like the home page's.
3. Feature pages generated from a content file, like the home page
   (chosen).

For the images:

1. Keep PNG only. Rejected: the bytes above.
2. Encode WebP in the build. Rejected: Go's standard library has no WebP
   encoder, and a third-party encoder (cgo or a large pure-Go port) would
   be a new dependency of the site module for one step.
3. Commit WebP copies written by a small script, and have the build check
   them (chosen).

## Decision

- `site/content/features.json` holds the map (groups, in order) and the
  eight pages. The build renders `/features/<name>/` for each and the map on
  the home page, and checks: each page in exactly one group, a known icon,
  a label of one to four words, a question, at least two screenshots or
  transcripts, a "What it does not do" list, and links that resolve. Its
  sentences are checked like `home.json`'s: numbers only as registry
  placeholders, and the feature pages are part of the number check.
- `site/tools/webp.py` (Python 3 with Pillow; not needed to build the site)
  writes, next to each screenshot PNG and for its crop box, WebP copies at
  800, 1200 and 1800 px (an image narrower than 1800 px also at its own
  width, never larger; quality 82), and records in the screenshot's
  `media.json` entry the PNG's SHA-256, the crop box and the widths. The
  build refuses a missing copy, a copy of another width (read from the
  WebP header), a copy left over at a width not recorded, and copies made
  from another PNG or crop box.
- Pages serve each screenshot as a `picture` of the WebP copies (srcset by
  width) with the PNG as the fallback, with width and height set; every
  image is lazy except the hero, which loads at once with high priority.
  The lightbox shows the 1800 px WebP copy at once and swaps in the full
  PNG when it has loaded.
- The header gains a "Features" link to the map.

## Consequences

- The repository holds about six WebP files per screenshot. They are
  generated files; the build's check, not review, keeps them current.
- Retaking a screenshot needs one more step (`python3 site/tools/webp.py`),
  which the build's message names.
- The hero's two theme variants both load at once (the page cannot know
  which one the reader's theme shows before the style sheet applies); the
  WebP copy keeps that cost small.

## Known gaps

- The check reads only the WebP header's width; it does not decode the
  image, so a copy of the right width made from another picture by hand
  would pass while its recorded hash matches.
- Browsers without WebP support load the PNG at full size.
