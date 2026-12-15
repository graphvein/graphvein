# Hero clip

Scripts that record the short clip at the top of the README and the
website: a scripted walk through `graphvein serve` on a real repository,
with a small caption per step. They are not part of the build or the tests;
run them by hand when the UI changes enough that the clip no longer shows
it.

| File | What |
|---|---|
| `record.cjs` | opens the app in Chromium (Playwright, 1440 x 900, light theme), runs a scenario and captures every screen change as a PNG frame with its time |
| `scenes.cjs` | the scenarios, one per repository: which views, which clicks, which captions |
| `encode.sh` | turns one recording, or several joined in order, into `clip.webm`, `clip.mp4`, `clip.webp` (README), `poster.png` and `poster.webp`, and one key frame per scene (`keys/`) |

## Repositories

| Scenario | Repository | Commit | Licence |
|---|---|---|---|
| `langflow` | github.com/langflow-ai/langflow | `504c02fc47e76087b82b0e7cbe4186e9cdd916d4` | MIT |
| `open-webui` | github.com/open-webui/open-webui | `f8e9e6cef585b4bb83029d717ac4bef47ddb2a28` | Open WebUI License (BSD-3-Clause with a branding clause) |

The scenarios name routes and components of these commits. After moving to
a newer commit, check that they still exist: `record.cjs` stops with an
error when a target is missing.

## Recording

Needs a release build of Graphvein (the sidebar's version lines are hidden,
other version text is not), Node with the `playwright` package and
Chromium (set `NODE_PATH` when playwright is installed outside a
`node_modules` on the search path), and ffmpeg built with libvpx, libx264
and libwebp.

```bash
git clone https://github.com/langflow-ai/langflow.git /tmp/hero/langflow
git -C /tmp/hero/langflow checkout 504c02fc47e76087b82b0e7cbe4186e9cdd916d4
graphvein index /tmp/hero/langflow
graphvein serve /tmp/hero/langflow --addr 127.0.0.1:7420 &

node scripts/hero/record.cjs langflow http://127.0.0.1:7420 /tmp/hero/out/langflow
bash scripts/hero/encode.sh /tmp/hero/out/langflow
```

The published clip is langflow followed by Open WebUI: record both, then
join them (the first recording's first frame becomes the poster):

```bash
bash scripts/hero/encode.sh /tmp/hero/out/final /tmp/hero/out/langflow /tmp/hero/out/open-webui
```

Keep the output folder outside the repository. Serve each repository from
its own config folder (`XDG_CONFIG_HOME` on Linux) when you record more
than one, so the sidebar's workspace list shows only the one in the clip.

The clip's pace does not depend on the machine: the time spent waiting for
the server or the page is cut from the clip (all but its last 0.3 s), while
pointer moves, typing and the deliberate pauses keep their length. Set
`HERO_DEBUG=1` to print how long each step took.

`encode.sh` takes `WIDTH` (default 900), `WEBP_FPS` (20) and
`WEBP_QUALITY` (90) for the README WebP; the joined 49 s clip comes to
about 1.4 MB at the defaults (keep it under 3 MB: lower `WEBP_FPS` first).

## Captions

Each caption names what the screen shows in three to six words, with no
claim the screen does not back. Change them in `scenes.cjs`.
