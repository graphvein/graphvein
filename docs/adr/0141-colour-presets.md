# ADR 0141 - Colour presets with fixed meaning colours

**Status:** Accepted (delegated review, 2026-12-28)
**Date:** 2026-12-27

## Context

The app has one look: an indigo brand colour on zinc greys. Indigo on zinc is
the starting point of many component kits, so the app looks like many others at
first sight. Users can choose light or dark, but no other colours.

Most colours in the app carry a meaning: transports, call statuses, methods,
freshness, confidence. They have to stay readable and distinguishable, also for
colour-blind readers.

## Options considered

1. **Free choice of the brand colour.** Any choice can collide with a meaning
   colour or fall below the needed contrast, and nobody would have checked it.
2. **A new default without a choice.** Changes the first impression, but takes
   today's look away from people who are used to it.
3. **A short list of presets, one of them the new default** (chosen). Every
   preset is checked in light and dark before it ships. Today's look stays as
   one of them.

## Decision

- A preset sets the neutrals, the brand family, the code and graph grounds and
  the corner radius. It sets no colour that carries a meaning; those are the
  same in every preset.
- The presets are Ink (the default), Paper, Forest and Indigo (the look before
  the presets). Light, dark and system stay a separate choice. A Plum preset was
  drawn and dropped: plum marks what the user's agent wrote (`--agent*`).
- The root element carries `data-preset` beside `data-theme`. The choice is kept
  in this browser under `graphvein.preset.v1`; an absent key or an unknown value
  means the default. A chosen default is stored too, so it stays when a later
  version has another default.
  `public/theme.js` sets both attributes before the first paint.
- The brand colour carries no meaning of its own. The places where it does today
  (database links, links from another project, the "precise" mark) get tokens of
  their own (`--sql*`, `--across*`, `--precise*`) with the values they had. Two
  new meanings have theirs as well: `--agent*` and `--login-none*` (no login
  check seen).
- The preset rules match any element that carries `data-preset`, so the previews
  in Settings take their colours from the same rules.
- A test (`web/src/styles/presets.test.ts`) reads the stylesheet and checks every preset in both themes: contrast
  of all text and icon pairs, the distance between the brand and the meaning
  colours, the same for three kinds of colour blindness, and that a preset sets
  exactly its own tokens.
- There is one logo, its shape unchanged, on the solid colour `#23498b`. It does
  not change with the preset.
- The website uses Ink: a solid ground, small corners, no glow. Its headings are
  set in Source Serif 4 (SIL Open Font License 1.1), served by the site itself;
  its text and the app keep their fonts. The footer therefore says "no scripts or
  fonts from other sites" where ADR 0091 had "no third-party scripts or fonts".

## Consequences

- A new preset is one block of values. The test decides whether it may ship.
- A new meaning colour has to be checked against every preset.
- Pictures of the app in the documentation show the default preset and are
  retaken when the default changes.
- Everyone who has not chosen sees the new default after the update.

## Known gaps

- The distance of 24 between the brand and every bar colour cannot be reached in
  the dark theme by any hue that reads as a colour, except olive tones close to
  the warning colours. The rule is therefore 24 to the coloured statuses and 15
  to every bar. Indigo has a named exception: its brand is the colour of
  database links and stands near the CLI colour.
- Some meaning colours are close to each other (MCP and linked: 16.6 in light,
  13.1 in dark). Presets do not change that; a word stands beside each.
