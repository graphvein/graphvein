# entry-ts-round0

T104 round 0 for the TypeScript entry rows (ADR 0103): one directory per
run-confirmed probe of the reviews of the TypeScript family (commander,
@commander-js/extra-typings, yargs, the MCP SDK v1 and v2), and per class
of forms the TypeScript audits cover from the start (`cls-*`: lazily
evaluated operands, evaluation order, deferred work, unreachable
registrations, startup checks, library code inside the repository,
identifier and property forms, build output, matching modes,
process-level inputs). Each is its own npm package, so that a
package-wide refusal changes only its probe. The round-0 manifest (an
internal record of the project) gives per probe the run-time truth and the
allowed verdicts (fact and inferred tier: the truth, or a refusal; a probe
that breaks an assumption from outside the repository may name it); the
same truth is public in `entry-ts-round0.truth.jsonl`.

The fixtures are indexed, never installed or run, by the tests: no
`node_modules` is committed except `cls-committed-nm/_node_modules` (an
inert name; the oracle restores `node_modules`), which holds a small
package written for the probe that only looks like commander. The oracle
(`scripts/oracle/entry_ts/run.sh`) runs each probe in scratch against the
release its `package.json` pins (commander 15.1.0, yargs 18.2.0,
@modelcontextprotocol/sdk 1.32.2, @modelcontextprotocol/server 2.4.0;
@commander-js/extra-typings 14.0.0 with commander 14.0.3; commander
2.20.3 and 9.0.0 for the two probes written for them) and at the other
behaviour lines' representatives, with the real `parse` (one process per
command path) and, for MCP servers, a real client over the SDK's
in-memory transport.

Handlers print `ran <name>`; MCP handlers also return a text result. A
`serveStdio` program (TS-C serve-stdio) builds its server when the first
message arrives on its standard input: the oracle writes an `initialize`
request there (the truth entry's `stdin`). A server a command's handler
starts (TS-C mcp-in-command, TS-C mcp-in-handler) runs with the command's
words after the program (the truth entry's `argv`). A program a package
script runs (TS-C ts-node-singleton: ts-node, node, tsx) runs through that
script (the truth entry's `script`); a probe whose bins import compiled
output (TS-C built-output, TS-C built-define) runs its `build` script
first. The process-entry guard probes (TS-C module-parent, TS-C
main-guard, `cls-guard-*`) run a module as its own program through a
script (`node`, `tsx`, `ts-node`, `babel-node` with the probe's
`babel.config.json`), with `-r` and `--import` preloads, and through a
symbolic link the script makes in the oracle's work copy (`ln -sf`; no
link is committed). These probes get the tools (TypeScript 5.9.3, tsup
8.5.1, esbuild 0.27.0, ts-node 10.9.2, tsx 4.21.0, dotenv 16.6.1,
@babel/node 7.28.0 with @babel/core, @babel/preset-env and
@babel/preset-typescript 7.28.5; `run.sh` installs them) beside the
release under test; no output of a build is committed. TS-C
module-parent and TS-C main-guard are the probes of the TC adjudication
(a bin requires a module whose root is registered only under
`!module.parent` or `require.main === module`), with named handlers and
a subcommand added so that a wrong claim shows.
The `rt-*` probes are the forms of review RT (unit TF2), written from
its notes with named handlers where a wrong handler must show, and
`cls-tdz` and `cls-known-throw` their variants and near misses. `RT A7
v3` declares commander 11.1.0 and overrides it with 15.1.0 in
`pnpm-workspace.yaml`: the oracle runs it at 15.1.0, the release pnpm 10
installs. `RT A6 g3b` names a bin target nothing writes: every run fails.
`RT A5 t1` and `RT A8 t2` run through their package scripts with ts-node.
Every program here was written for this directory (from the review notes'
descriptions or for the class probes); no third-party text.

| directory | probe | origin |
|---|---|---|
| `revets-f1` | REVETS F1 | written from the notes |
| `revets-f2` | REVETS F2 | written from the notes |
| `revets-f3` | REVETS F3 | written from the notes |
| `revets-f4` | REVETS F4 | written from the notes |
| `revets-f5` | REVETS F5 | written from the notes |
| `revets-f6` | REVETS F6 | written from the notes |
| `revets-f7` | REVETS F7 | written from the notes |
| `revets-f8` | REVETS F8 | written from the notes |
| `revets-f9` | REVETS F9 | written from the notes |
| `revets-f10` | REVETS F10 | written from the notes |
| `revets-f11` | REVETS F11 | written from the notes |
| `revets-f12` | REVETS F12 | written from the notes |
| `revets-f13` | REVETS F13 | written from the notes |
| `revets-f14` | REVETS F14 | written from the notes |
| `revets-f15` | REVETS F15 | written from the notes |
| `revets-f16` | REVETS F16 | written from the notes |
| `revets-f16-yargs` | REVETS F16-yargs | written from the notes |
| `revets-f16-mcp` | REVETS F16-mcp | written from the notes |
| `revets-f17` | REVETS F17 | written from the notes |
| `revets-f18` | REVETS F18 | written from the notes |
| `revets-f19` | REVETS F19 | written from the notes |
| `revets-f20` | REVETS F20 | written from the notes |
| `revets-f20-mcp` | REVETS F20-mcp | written from the notes |
| `revets-f21` | REVETS F21 | written from the notes |
| `revets-f22` | REVETS F22 | written from the notes |
| `revets-f22-mcp` | REVETS F22-mcp | written from the notes |
| `revets-f23` | REVETS F23 | written from the notes |
| `revets-f24` | REVETS F24 | written from the notes |
| `revets-f25` | REVETS F25 | written from the notes |
| `revets2-g1` | REVETS2 G1 | written from the notes |
| `revets2-g1-c9` | REVETS2 G1-c9 | written from the notes |
| `revets2-g2` | REVETS2 G2 | written from the notes |
| `revets2-g3` | REVETS2 G3 | written from the notes |
| `revets2-g3-m6` | REVETS2 G3-m6 | written from the notes |
| `revets2-g4` | REVETS2 G4 | written from the notes |
| `revets2-g4-c11` | REVETS2 G4-c11 | written from the notes |
| `revets2-g4-y4` | REVETS2 G4-y4 | written from the notes |
| `revets2-g5` | REVETS2 G5 | written from the notes |
| `revets2-g6` | REVETS2 G6 | written from the notes |
| `revets2-g7` | REVETS2 G7 | written from the notes |
| `revets2-g7-m5` | REVETS2 G7-m5 | written from the notes |
| `revets2-g8` | REVETS2 G8 | written from the notes |
| `revets2-g8-y2` | REVETS2 G8-y2 | written from the notes |
| `revets2-g8-m4` | REVETS2 G8-m4 | written from the notes |
| `revets2-g9` | REVETS2 G9 | written from the notes |
| `revets2-g9-y6` | REVETS2 G9-y6 | written from the notes |
| `revets2-g10` | REVETS2 G10 | written from the notes |
| `revets2-g11-m3` | REVETS2 G11-m3 | written from the notes |
| `revets2-g11-c13` | REVETS2 G11-c13 | written from the notes |
| `revets2-g11-y1` | REVETS2 G11-y1 | written from the notes |
| `revets2-g12` | REVETS2 G12 | written from the notes |
| `revets2-g13` | REVETS2 G13 | written from the notes |
| `revets2-g14` | REVETS2 G14 | written from the notes |
| `revets2-g14-m9` | REVETS2 G14-m9 | written from the notes |
| `revets2-g15` | REVETS2 G15 | written from the notes |
| `cls-lazy` | TS-C lazy | written for TA2 |
| `cls-order-esm` | TS-C order-esm | written for TA2 |
| `cls-hoist-await` | TS-C hoist-await | written for TA2 |
| `cls-cjs-cache` | TS-C cjs-cache | written for TA2 |
| `cls-deferred` | TS-C deferred | written for TA2 |
| `cls-throw` | TS-C throw | written for TA2 |
| `cls-dead` | TS-C dead | written for TA2 |
| `cls-option-clash` | TS-C option-clash | written for TA2 |
| `cls-yargs-describe-true` | TS-C yargs-describe-true | written for TA2 |
| `cls-prompt-dup` | TS-C prompt-dup | written for TA2 |
| `cls-vendored` | TS-C vendored | written for TA2 |
| `cls-committed-nm` | TS-C committed-node-modules | written for TA2 |
| `cls-ident` | TS-C ident | written for TA2 |
| `cls-compiled-output` | TS-C compiled-output | written for TA2 |
| `cls-case` | TS-C case | written for TA2 |
| `cls-yargs-help-word` | TS-C yargs-help-word | written for TA2 |
| `cls-preload` | TS-C preload | written for TA2 |
| `cls-range-ea2` | TS-C range-ea2 | written for TA2 |
| `cls-v2-basic` | TS-C v2-basic | written for TA2 |
| `cls-v2-dup` | TS-C v2-dup | written for TA2 |
| `cls-serve-stdio` | TS-C serve-stdio | written for TB3 |
| `cls-configure-help` | TS-C configure-help | written for TB3 |
| `cls-lite-importer` | TS-C lite-importer | written for TB3 |
| `cls-eval-method` | TS-C eval-method | written for TB3 |
| `cls-ts-node-singleton` | TS-C ts-node-singleton | written for TB4 |
| `cls-built-output` | TS-C built-output | written for TB4 |
| `cls-built-define` | TS-C built-define | written for TB4 |
| `cls-mcp-in-command` | TS-C mcp-in-command | written for TB4 |
| `cls-mcp-in-handler` | TS-C mcp-in-handler | written for TB4 |
| `cls-module-parent` | TS-C module-parent | adapted from the TC adjudication's probe |
| `cls-main-guard` | TS-C main-guard | adapted from the TC adjudication's probe |
| `cls-guard-cjs` | TS-C guard-cjs | written for TF1 |
| `cls-guard-esm` | TS-C guard-esm | written for TF1 |
| `cls-guard-esm-load` | TS-C guard-esm-load | written for TF1 |
| `cls-guard-preload` | TS-C guard-preload | written for TF1 |
| `cls-guard-entry` | TS-C guard-entry | written for TF1 |
| `cls-guard-built` | TS-C guard-built | written for TF1 |
| `cls-guard-read` | TS-C guard-read | written for TF1 |
| `rt-a1-c1` | RT A1 c1 | written from the RT notes |
| `rt-a1-c2` | RT A1 c2 | written from the RT notes |
| `cls-tdz` | TS-C tdz | written for TF2 |
| `rt-a2` | RT A2 | written from the RT notes (named handlers) and for TF2 |
| `rt-a3-y1` | RT A3 y1 | written from the RT notes |
| `rt-a4-c21` | RT A4 c21 | written from the RT notes |
| `rt-a4-m1` | RT A4 m1 | written from the RT notes |
| `rt-a5-t1` | RT A5 t1 | written from the RT notes |
| `rt-a6-g3` | RT A6 g3 | written from the RT notes |
| `rt-a6-g3b` | RT A6 g3b | written from the RT notes |
| `rt-a7-v3` | RT A7 v3 | written from the RT notes |
| `rt-a8-t2` | RT A8 t2 | written from the RT notes |
| `rt-a9-y8` | RT A9 y8 | written from the RT notes |
| `rt-a10-m7` | RT A10 m7 | written from the RT notes |
| `rt-a10-m8` | RT A10 m8 | written from the RT notes |
| `rt-a11` | RT A11 | written from the RT notes |
| `cls-known-throw` | TS-C known-throw | written for TF2 |
| `rt-a12` | RT A12 | written from the RT notes and for TF2 |
| `rt-a12-nimp` | RT A12 n-imp | written from the RT notes |
| `cls-launched` | TS-C launched | written for TF2 (the gemini-cli losses of unit TC) |
| `cls-loop` | TS-C loop | written for TF2 (the umami loss of unit TC) |
| `rt-c-f1` | RT C f1 | written from the RT notes |
| `tf3-end-m1` | TF3 end m1 | written for TF3 (the open classes TF2 listed) |
| `tf3-end-m2` | TF3 end m2 | written for TF3 |
| `tf3-end-c1` | TF3 end c1 | written for TF3 |
| `tf3-end-t1` | TF3 end t1 | written for TF3 |
| `tf3-await` | TF3 await | written for TF3 |
| `tf3-absent` | TF3 absent | written for TF3 |
| `tf3-absent-settled` | TF3 absent settled | written for TF3 |
| `tf3-project` | TF3 project | written for TF3 |
| `tf3-check` | TF3 check | written for TF3 |
| `tf4-jobs-m1` | TF4 jobs m1 | written for TF4 (the confident-wrong-fact classes TF3 listed) |
| `tf4-jobs-m2` | TF4 jobs m2 | written for TF4 |
| `tf4-jobs-m3` | TF4 jobs m3 | written for TF4 |
| `tf4-jobs-c1` | TF4 jobs c1 | written for TF4 |
| `tf4-cjs-tsc` | TF4 cjs tsc | written for TF4 |
| `tf4-cjs-node16` | TF4 cjs node16 | written for TF4 |
| `tf4-cjs-bundle` | TF4 cjs bundle | written for TF4 |
| `tf4-cjs-unproven` | TF4 cjs unproven | written for TF4 |
| `tf4-yargs-factory` | TF4 yargs factory | written for TF4 |
| `tv-argv-arguments` | TV A8 argv-arguments | written for review TV; added by unit TS1 |
| `tv-argv-arr-destr` | TV A8 argv-arr-destr | written for review TV; added by unit TS1 |
| `tv-argv-comma` | TV A8 argv-comma | written for review TV; added by unit TS1 |
| `tv-argv-computed-var` | TV A8 argv-computed-var | written for review TV; added by unit TS1 |
| `tv-argv-esm-import` | TV A8 argv-esm-import | written for review TV; added by unit TS1 |
| `tv-argv-fn-return` | TV A8 argv-fn-return | written for review TV; added by unit TS1 |
| `tv-argv-getbuiltin` | TV A8 argv-getbuiltin | written for review TV; added by unit TS1 |
| `tv-argv-mainmodule` | TV A8 argv-mainmodule | written for review TV; added by unit TS1 |
| `tv-argv-module-require` | TV A8 argv-module-require | written for review TV; added by unit TS1 |
| `tv-argv-nested-fn-store` | TV A8 argv-nested-fn-store | written for review TV; added by unit TS1 |
| `tv-argv-or` | TV A8 argv-or | written for review TV; added by unit TS1 |
| `tv-argv-ternary` | TV A8 argv-ternary | written for review TV; added by unit TS1 |
| `tv-argv-this` | TV A8 argv-this | written for review TV; added by unit TS1 |
| `tv-aw-optional` | TV A9 aw-optional | written for review TV; added by unit TS1 |
| `tv-cm-proto-ctor` | TV A11 cm-proto-ctor | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-cm-proto-direct` | TV A11 cm-proto-direct | written for review TV; added by unit TS1 |
| `tv-cm-proto-isdefault-alias` | TV A11 cm-proto-isdefault-alias | written for review TV; added by unit TS1 |
| `tv-end-catch-param-b` | TV A6 end-catch-param-b | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-end-catch-throws-b` | TV A6 end-catch-throws-b | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-end-rethrow-b` | TV A6 end-rethrow-b | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-esm-dirname` | TV A15 esm-dirname | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-esm-exports` | TV A15 esm-exports | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-esm-module-exports` | TV A15 esm-module-exports | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-esm-require` | TV A15 esm-require | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-esm-require-main` | TV A15 esm-require-main | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-g16-declonly` | TV A16 g16-declonly | written for review TV; added by unit TS1 |
| `tv-g16-noemit` | TV A16 g16-noemit | written for review TV; added by unit TS1 |
| `tv-g16-outfile` | TV A16 g16-outfile | written for review TV; added by unit TS1 |
| `tv-g16-ts6-rootdir` | TV A16 g16-ts6-rootdir | written for review TV; added by unit TS1 |
| `tv-gd-esm-filename` | TV A15 gd-esm-filename | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-gd-esm-module-parent` | TV A15 gd-esm-module-parent | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-gs-shebang-only` | TV A21 gs-shebang-only | written for review TV; added by unit TS1 |
| `tv-gs-workflow-only` | TV A21 gs-workflow-only | written for review TV; added by unit TS1 |
| `tv-ln-cjs-named` | TV A13 ln-cjs-named | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-ln-cycle-star` | TV A13 ln-cycle-star | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-ln-dyn` | TV A14 ln-dyn | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-ln-star-ambiguous` | TV A13 ln-star-ambiguous | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-ln-ts-mixed` | TV A13 ln-ts-mixed | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-ln-yargs-hidebin` | TV A13 ln-yargs-hidebin | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-loop-iter-proto` | TV A12 loop-iter-proto | written for review TV; added by unit TS1 |
| `tv-loop-iter-proto-values` | TV A12 loop-iter-proto-values | written for review TV; added by unit TS1 |
| `tv-mc-tool-throw-after` | TV A2 mc-tool-throw-after | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-nl-if-ne-throw` | TV A7 nl-if-ne-throw | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-nl-if-true-bind` | TV A7 nl-if-true-bind | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-nl-stmt` | TV A2 nl-stmt | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-nl-undef-var-stmt` | TV A2 nl-undef-var-stmt | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-nl-var-stmt` | TV A2 nl-var-stmt | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-ob-dowhile-bind` | TV A7 ob-dowhile-bind | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-ob-fn-ifelse` | TV A7 ob-fn-ifelse | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-ob-if-true-tdz` | TV A7 ob-if-true-tdz | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-ob-ifelse-bind` | TV A7 ob-ifelse-bind | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-ob-switch-default-bind` | TV A7 ob-switch-default-bind | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-ob-ternary-lit` | TV A7 ob-ternary-lit | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-pm-bun-patch` | TV A17 pm-bun-patch | written for review TV; added by unit TS1 |
| `tv-pm-pnpmfile` | TV A17 pm-pnpmfile | written for review TV; added by unit TS1 |
| `tv-pre-node-r` | TV A19 pre-node-r | written for review TV; added by unit TS1 |
| `tv-pre-node-r-guard` | TV A19 pre-node-r-guard | written for review TV; added by unit TS1 |
| `tv-pre-npmrc` | TV A19 pre-npmrc | written for review TV; added by unit TS1 |
| `tv-tdz-class-field` | TV A1 tdz-class-field | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-tdz-cycle` | TV A1 tdz-cycle | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-tdz-destr-default` | TV A1 tdz-destr-default | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-tdz-extends` | TV A1 tdz-extends | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-tdz-switch` | TV A1 tdz-switch | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-thr-bigint` | TV A5 thr-bigint | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-thr-const-assign` | TV A5 thr-const-assign | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-thr-destr-null` | TV A3 thr-destr-null | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-thr-destr-undef-param` | TV A3 thr-destr-undef-param | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-thr-in-prim` | TV A5 thr-in-prim | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-thr-instanceof` | TV A5 thr-instanceof | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-thr-spread-null` | TV A5 thr-spread-null | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-thr-str-length-call` | TV A4 thr-str-length-call | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-thr-sym-new` | TV A4 thr-sym-new | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-thr-void` | TV A2 thr-void | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-tn-baseurl` | TV A20 tn-baseurl | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-tn-export-env` | TV A18 tn-export-env | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-tn-export-opts` | TV A18 tn-export-opts | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-tn-export-semi` | TV A18 tn-export-semi | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-tn-extends-array2` | TV A20 tn-extends-array2 | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-tn-paths` | TV A20 tn-paths | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-y-desc-proto` | TV A10 y-desc-proto | written for review TV; added by unit TS1 |
| `tv-y-desc-proto-getproto` | TV A10 y-desc-proto-getproto | written for review TV; added by unit TS1 |
| `tv-cm-proto-assign` | TV A11 cm-proto-assign | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-cm-proto-computed` | TV A11 cm-proto-computed | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-cm-proto-fn-proto` | TV A11 cm-proto-fn-proto | written for review TV; added by unit TS1 |
| `tv-cm-proto-getproto` | TV A11 cm-proto-getproto | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-cm-proto-globalthis` | TV A11 cm-proto-globalthis | written for review TV; added by unit TS1 |
| `tv-cm-proto-in-dep` | TV A11 cm-proto-in-dep | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-pre-node-import` | TV A19 pre-node-import | written for review TV; added by unit TS1 |
| `tv-pre-node-require-long` | TV A19 pre-node-require-long | written for review TV; added by unit TS1 |
| `tv-pre-env-inline` | TV A19 pre-env-inline | written for review TV; added by unit TS1 |
| `tv-pre-export-nodeopts` | TV A19 pre-export-nodeopts | written for review TV; added by unit TS1 |
| `tv-mu-schema-literal` | TV B mu-schema-literal | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-ob-if-true-undeclared` | TV B ob-if-true-undeclared | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-rq-yargs-helpers-default` | TV B rq-yargs-helpers-default | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-tdz-cycle2` | TV B tdz-cycle2 | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-thr-json` | TV B thr-json | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `tv-thr-new-arrow` | TV B thr-new-arrow | written for review TV; added by unit TS1 (tagged: EA-3 may break) |
| `ts2-b1-error-proto` | TS2 B1 error-proto | written by unit TS2: a new key on Error.prototype (row TSS-B1, inferred under EA-1) |
| `ts2-b1-error-proto-esm` | TS2 B1 error-proto-esm | written by unit TS2: util.inherits of Error and a new key on Error.prototype in an imported module (row TSS-B1) |
| `ts2-b-events-proto` | TS2 B events-proto | written by unit TS2: a write to EventEmitter.prototype (row TSS-B, refused) |
| `ts2-b-object-proto` | TS2 B object-proto | written by unit TS2: a write to Object.prototype beside a new key on Error.prototype (row TSS-B, refused) |
| `ts2-g16-composite` | TS2 g16-composite | written by unit TS2: a bin naming the output of a composite project without rootDir (closed list 3e) |
| `ts2-g16-commondir` | TS2 g16-commondir | written by unit TS2: a bin naming tsc's output without rootDir, the inputs' common directory the configuration's (closed list 3e) |
| `ts4-ea7-babel-free` | TS4 ea7-babel-free | written by unit TS4: babel-node and the probe's `babel.config.json` run an order-free module (closed list 3d, EA-7) |
| `ts4-ea7-babel-break` | TS4 ea7-babel-break | written by unit TS4: a repository Babel plugin renames the command under babel-node (EA-7 broken) |
| `ts4-ea7-option-free` | TS4 ea7-option-free | written by unit TS4: node with an unread option runs an order-free module (closed list 3d, EA-7) |
| `ts4-ea7-loader-free` | TS4 ea7-loader-free | written by unit TS4: node with `--loader ts-node/esm` runs a plain ES module (closed list 3d, EA-7) |
| `ts4-near-listed` | TS4 near-listed | written by unit TS4: node with a listed option: a way the rows read, no EA-7 |
| `ts4-b3-setproto-call` | TS4 b3-setproto-call | written by unit TS4: setPrototypeOf of a method's result (row TSS-B3) |
| `ts4-b3-forms` | TS4 b3-forms | written by unit TS4: assign onto a field, `__proto__` and getPrototypeOf writes on a parameter, a parameter's prototype written (row TSS-B3) |
| `ts4-b4-handed` | TS4 b4-handed | written by unit TS4: Array handed to a package's constructor in a function never called (row TSS-B4) |
| `ts4-near-getproto-kept` | TS4 near-getproto-kept | written by unit TS4: Command.prototype kept from getPrototypeOf and its parse replaced (row TSS-B, refused) |
| `ts4-near-assign-getproto` | TS4 near-assign-getproto | written by unit TS4: assign onto getPrototypeOf of a commander object (row TSS-B, refused) |
| `ts4-near-patch-export` | TS4 near-patch-export | written by unit TS4: a parameter's prototype written, commander's Command handed to that function (row TSS-B, refused) |

`../entry-ts-round0.oracle.jsonl` is the oracle's own record of every run
(`scripts/oracle/entry_ts/run.sh`, 2026-12-08 and 2026-12-09 for the
process-entry guard probes and the probes of units TF2, TF3 and TF4, Node
24.22.2; the runs of review TV, 2026-12-09, copied for the probes `tv-*`,
and one run of `tv-pre-node-r-guard`'s bin by unit TS1; the probes `ts2-*` of
unit TS2 and `ts4-*` of unit TS4, 2026-12-09 (the runs of the `ts3-*`
probes of unit TS3 are not recorded here): 1450 observations, each probe
at its pinned release and at every behaviour line's representative
release). `TestEntryRound0TS` checks the TypeScript
pass against the public truth, and `TestEntryOracleLinesTS` re-pins each
probe to every observed release and checks the pass against what that
release served.

Probes `tv-*` (unit TS1): every A and B probe of review TV. Probes tagged
"EA-3 may break" throw in every run (or break the program's startup):
the fact tier must refuse; an inferred claim may stand only under EA-3.
The `tv-g16-*`, `tv-pm-*` and `tv-gs-*` probes were confirmed outside the
oracle driver (a tsc build, bun and pnpm installs, two runners): only a
refusal stands.

Probes `ts3-*` (unit TS3): EA-7 and its near misses. `ts3-ea7-script`
and `ts3-ea7-break` build their bin with a repository script
(`node build.mjs`, esbuild's API; the second renames the command in the
output, so EA-7 does not hold there and an inferred claim naming it may
differ from the truth); `ts3-ea7-tsup` with a tsup configuration whose
`loader` the rows do not read; `ts3-ea7-runners`, `ts3-ea7-option` and
`ts3-ea7-babel` start an order-dependent module with node and tsx, with
an unread node option, and with babel-node and the probe's
`babel.config.json`. The near misses refuse in both tiers:
`ts3-near-readbuild` (a read tsc build writes `lib/`, the bin names
`dist/`) and `ts3-near-disagree` (ts-node in CommonJS mode and tsx run
the same module in different orders). `ts3-b2-*`, `ts3-b-compare` and
`ts3-argv-elem` are the closed-list 3a and 3b forms of the same unit
(`Object.setPrototypeOf(this, ..)` in a constructor, the same on what
`getPrototypeOf` returns for a commander program, a prototype compared
with `===`, `process.argv[1]` handed to `path.resolve`).

Probes `ts4-*` (unit TS4): a runner, option or loader the rows do not
read puts every claim on EA-7 also where the order does not depend on the
format (`ts4-ea7-*`; `ts4-ea7-babel-break` applies a repository Babel
plugin that renames the command, so EA-7 does not hold there), while a
listed node option needs none (`ts4-near-listed`); reflective writes on
values the pass cannot identify rest on EA-1 (`ts4-b3-*`, row TSS-B3), a
built-in handed to a package's function on EA-1 and EA-5 (`ts4-b4-handed`,
row TSS-B4: the function is never called, the package is not installed
beside the probe), and the near misses that write Command.prototype
through getPrototypeOf or a parameter refuse in both tiers. The Babel
probes run with @babel/preset-env only.

Probes `ts5-*` (unit TS5), written from the probes of review TV2. The
`ts5-ep-*` programs are not valid for the runtime that starts them: an
early error the grammar accepts (`ts5-ep-redecl`,
`ts5-ep-export-undeclared`), a parameter property under Node's type
stripping (`ts5-ep-paramprop`), a node option value node refuses
(`ts5-ep-option-value`, run through its package script), a tsc build
with `noEmitOnError` that writes nothing (`ts5-ep-build-fails`: its
`src/reg.ts` has a type error on purpose), tsc output that keeps a
`paths` specifier (`ts5-ep-tsc-paths`), `import.meta` in a `.cjs` file
(`ts5-ep-cjs-import-meta`), an extensionless import in an ES module
(`ts5-ep-esm-extless`) and a `require` of a path only a `.ts` file has
(`ts5-ep-require-ts-only`). Every run fails before the program's code
runs; the standing premise EP-1 covers them (the manifest's allowed
breaks name it), so a claim on them is accepted in either tier. The
other probes run: console writers whose arguments run code
(`ts5-con-fmt`, `ts5-mc-con-fmt`) and a near miss with plain data
(`ts5-con-plain`); async functions that resolve with a thenable
(`ts5-thenable-ret`, `ts5-mc-thenable-throw`) and one returning plain
data (`ts5-async-plain`); a store on `module.exports` that hits a setter
(`ts5-setter-export`); an MCP server info with a throwing getter
(`ts5-mc-serverinfo-getter`) and one of plain data
(`ts5-mc-serverinfo-plain`); package `imports` and `exports` conditions
and Node's file lookup that pick another file than the TypeScript
resolver (`ts5-imp-cond-*`, `ts5-self-cond-node`: the require of the
package's own name, `ts5-res-js-over-ts`: `reg.js` beside `reg.ts`,
`ts5-res-cjs-dir-index`: `reg/index.js` beside `reg/index.ts`, `ts5-main-types`: a directory whose package.json names `types` before `main`); the
module format Node picks (`ts5-fmt-type-module`: `require` in a `"type":
"module"` package, `ts5-fmt-import-meta`: `import.meta` makes a typeless
`.js` file an ES module); bundles that drop a registration
(`ts5-bd-tsup-pure`: a `/* @__PURE__ */` call, `ts5-bd-esbuild-sideeffects`:
a side-effect import in a `"sideEffects": false` package); and a cycle of
named re-exports (`ts5-ln-cycle-named`). Handlers here are inline arrows
that print `ran <name>`.
The oracle ran every `ts5-*` probe at each behaviour line's
representative release and found no line that differs from the selected
release (the manifest's `oracle_runs`); `entry-ts-round0.oracle.jsonl`
keeps their observations at the selected release only, so that
`TestEntryOracleLinesTS` stays within the test timeout.
