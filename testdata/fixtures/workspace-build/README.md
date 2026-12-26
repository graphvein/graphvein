Synthetic workspace for the workspace build rows (WS-1 to WS-4 and WS-U of
docs/lang/typescript-structure.md, "Workspace build outputs"). Every package
is unbuilt: `dist` is what its bundler configuration would write. Each
source exports `here`, its own path, which the opt-in oracle reads back from
the real build.
