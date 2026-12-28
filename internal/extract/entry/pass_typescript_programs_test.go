package entry_test

import (
	"context"
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
)

// tsProgram is a generated program: its files by repository path.
type tsProgram struct {
	name  string
	files map[string]string
}

// tsLinkPrograms parses and links each program on its own (the index's
// TypeScript facts, module resolver and entry pass), in the inferred tier
// switched on by the test override with the TypeScript fact tier on (the
// "fact-tier" mode: entry.SetTypeScriptFactTier; TypeScript ships without
// one), and returns its records.
func tsLinkPrograms(t *testing.T, programs []tsProgram) [][]contract.Node {
	t.Helper()
	return tsLinkProgramsMode(t, programs, true)
}

// tsLinkProgramsMode is tsLinkPrograms with the TypeScript fact tier on
// (factTier) or as shipped (off).
func tsLinkProgramsMode(t *testing.T, programs []tsProgram, factTier bool) [][]contract.Node {
	t.Helper()
	defer entry.SetTypeScriptFactTier(factTier)()
	var jobs []parse.Job
	type ref struct{ prog, file string }
	var refs []ref
	for _, p := range programs {
		for name, src := range p.files {
			lang := ""
			switch path.Ext(name) {
			case ".ts", ".mts", ".cts":
				lang = "typescript"
			case ".tsx":
				lang = "tsx"
			case ".js", ".mjs", ".cjs", ".jsx":
				lang = "javascript"
			default:
				continue
			}
			jobs = append(jobs, parse.Job{Language: lang, Source: []byte(src)})
			refs = append(refs, ref{p.name, name})
		}
	}
	results, err := parse.Batch(context.Background(), jobs, parse.Options{CacheDir: parsetest.CacheDir(t)})
	if err != nil {
		t.Fatal(err)
	}
	parsed := map[ref]facts.Facts{}
	for i, r := range results {
		if r.Root == nil {
			t.Fatalf("%s %s: no tree", refs[i].prog, refs[i].file)
		}
		f := typescript.Extract(refs[i].file, jobs[i].Source, r.Root)
		if r.SyntaxError {
			f = typescript.RefuseSyntaxError(f)
		}
		parsed[refs[i]] = f
	}
	defer entry.SetInferredOverride(0.8)()
	var out [][]contract.Node
	for _, p := range programs {
		files := map[string]facts.Facts{}
		sources := map[string][]byte{}
		for name, src := range p.files {
			sources[name] = []byte(src)
			if f, ok := parsed[ref{p.name, name}]; ok {
				files[name] = f
			} else {
				files[name] = facts.Facts{Exports: map[string]string{}}
			}
		}
		resolver := typescript.NewModuleResolver(files, sources)
		ts := map[string]facts.Facts{}
		for name, f := range files {
			if f.TypeScript != nil {
				ts[name] = f
			}
		}
		nodes, _, _ := entry.Link(entry.Input{TypeScript: ts, Modules: resolver, Sources: sources})
		out = append(out, nodes)
	}
	return out
}

// tsRecordLines renders records for comparison (identity, attributes
// without the site hashes).
func tsRecordLines(nodes []contract.Node) []string {
	var out []string
	for _, n := range nodes {
		keys := make([]string, 0, len(n.Attributes))
		for k := range n.Attributes {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var b strings.Builder
		b.WriteString(n.Identity)
		for _, k := range keys {
			if k == "refinement" {
				continue
			}
			b.WriteString(" " + k + "=")
			b.WriteString(strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(fmtAny(n.Attributes[k]), "\n", " "), "  ", " ")))
		}
		out = append(out, b.String())
	}
	sort.Strings(out)
	return out
}

func fmtAny(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return x
	case []any:
		var parts []string
		for _, e := range x {
			parts = append(parts, fmtAny(e))
		}
		return "[" + strings.Join(parts, ",") + "]"
	case bool:
		if x {
			return "true"
		}
		return "false"
	}
	return "?"
}

const tsPkgCommander = `{"name":"p","version":"1.0.0","type":"module","dependencies":{"commander":"15.1.0"}}`
const tsPkgYargs = `{"name":"p","version":"1.0.0","type":"module","dependencies":{"yargs":"18.2.0"}}`
const tsPkgServer = `{"name":"p","version":"1.0.0","type":"module","dependencies":{"@modelcontextprotocol/server":"2.4.0"}}`

// TestEntryAPIAuditTSPrograms is the program-level half of the API audit
// test: every member of a tracked object that the audit classes
// no-effect, called on a proven object, leaves the program's claims
// unchanged; every member it classes refuse, and every member it does not
// list, makes the object unread (no claim of it). Read members are covered
// by round 0 and the grammar programs.
func TestEntryAPIAuditTSPrograms(t *testing.T) {
	members, _ := entry.TSAPITables()
	type kind struct {
		prefix, pkg, release string
		program              func(call string) string
		claims               func([]contract.Node) bool
	}
	commander := kind{"commander|Command|", tsPkgCommander, "15.1.0", func(call string) string {
		return "import { program } from \"commander\";\nfunction runA() {}\nprogram.command(\"a\").action(runA);\n" + call + "\nprogram.parse();\n"
	}, nil}
	yargs := kind{"yargs|YargsInstance|", tsPkgYargs, "18.2.0", func(call string) string {
		return "import yargs from \"yargs\";\nimport { hideBin } from \"yargs/helpers\";\nfunction runA() {}\nconst y = yargs(hideBin(process.argv));\ny.command(\"a\", \"a\", () => {}, runA);\n" + call + "\ny.parse();\n"
	}, nil}
	server := kind{"@modelcontextprotocol/server|McpServer|", tsPkgServer, "2.4.0", func(call string) string {
		return "import { McpServer } from \"@modelcontextprotocol/server\";\nimport { StdioServerTransport } from \"@modelcontextprotocol/server/stdio\";\nfunction h() { return { content: [] }; }\nconst server = new McpServer({ name: \"s\", version: \"1\" });\nconst t = server.registerTool(\"a\", { title: \"A\" }, h);\n" + call + "\nawait server.connect(new StdioServerTransport());\n"
	}, nil}
	handle := server
	handle.prefix = "@modelcontextprotocol/server|RegisteredTool|"
	receivers := map[string]string{"commander|Command|": "program", "yargs|YargsInstance|": "y", "@modelcontextprotocol/server|McpServer|": "server", "@modelcontextprotocol/server|RegisteredTool|": "t"}
	var programs []tsProgram
	type want struct{ member, class string }
	var wants []want
	var kinds []kind
	base := map[string]int{}
	for _, k := range []kind{commander, yargs, server, handle} {
		base[k.prefix] = len(programs)
		programs = append(programs, tsProgram{name: k.prefix + "base", files: map[string]string{"package.json": k.pkg, "cli.js": k.program("")}})
		wants = append(wants, want{"", ""})
		kinds = append(kinds, k)
		var names []string
		for key := range members {
			if strings.HasPrefix(key, k.prefix) {
				names = append(names, strings.TrimPrefix(key, k.prefix))
			}
		}
		sort.Strings(names)
		for _, m := range names {
			e := members[k.prefix+m]
			if e.Class == "read" || strings.HasPrefix(m, "[") || strings.ContainsAny(m, "$#") {
				continue
			}
			lo, _ := entryParseRelease(e.Lo)
			hi, _ := entryParseRelease(e.Hi)
			r, _ := entryParseRelease(k.release)
			if r < lo || r > hi {
				continue
			}
			call := receivers[k.prefix] + "." + m + "();"
			programs = append(programs, tsProgram{name: k.prefix + m, files: map[string]string{"package.json": k.pkg, "cli.js": k.program(call)}})
			wants = append(wants, want{m, e.Class})
			kinds = append(kinds, k)
		}
	}
	got := tsLinkPrograms(t, programs)
	checked := 0
	for i, p := range programs {
		if wants[i].member == "" {
			if len(got[i]) == 0 {
				t.Fatalf("%s: the base program claims nothing", p.name)
			}
			continue
		}
		b := strings.Join(tsRecordLines(got[base[kinds[i].prefix]]), "\n")
		g := strings.Join(tsRecordLines(got[i]), "\n")
		switch wants[i].class {
		case "no-effect":
			if g != b {
				t.Errorf("%s (no-effect): claims changed:\n%s\nbase:\n%s", p.name, g, b)
			}
		case "refuse":
			if g == b {
				t.Errorf("%s (refuse): claims unchanged", p.name)
			}
		}
		checked++
	}
	if checked < 250 {
		t.Errorf("%d members checked", checked)
	}
	t.Logf("%d members checked on programs", checked)
}

// entryParseRelease orders a release "x.y.z" as one number.
func entryParseRelease(s string) (int, bool) {
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return 0, false
	}
	n := 0
	for _, p := range parts {
		v := 0
		for _, c := range p {
			v = v*10 + int(c-'0')
		}
		n = n*1000 + v
	}
	return n, true
}

// tsGrammarCase is one generated program of the grammar audit's test
// 4.1 c: a read or refused kind (or field form) holding a registration of
// the command "a" (handler runA) on commander's program, and the verdicts
// the program may get: "a" (claimed, unconditional, handler runA), "acond"
// (claimed conditional), "aunproven" (claimed with the handler not
// proven), "noa" (the program is claimed without "a"), "none" (nothing).
type tsGrammarCase struct {
	row, file, code string
	want            []string
}

const tsReg = `program.command("a").action(runA);`

// tsGrammarCases are the programs, one per read and refused row.
var tsGrammarCases = []tsGrammarCase{
	{"TSG-8", "cli.ts", "abstract class K { m() {} }\n" + tsReg, []string{"a"}},
	{"TSG-10", "cli.ts", "class K { constructor(public x: number) {} }\nnew K(1);\n" + tsReg, []string{"a"}},
	{"TSG-13", "cli.js", tsReg, []string{"a"}},
	{"TSG-14", "cli.js", "const xs = [1, 2];\n" + tsReg, []string{"a"}},
	{"TSG-15", "cli.js", "const [x, y] = [1, 2];\n" + tsReg, []string{"a"}},
	{"TSG-17", "cli.js", "const f = () => { " + tsReg + " };\nf();", []string{"a"}},
	{"TSG-18", "cli.ts", "(program as any).command(\"a\").action(runA);", []string{"a"}},
	{"TSG-21", "cli.js", "let x;\nx = 1;\n" + tsReg, []string{"a"}},
	{"TSG-22", "cli.js", "function f(p = 1) { " + tsReg + " }\nf();", []string{"a"}},
	{"TSG-23", "cli.js", "let n = 1;\nn += 1;\n" + tsReg, []string{"a"}},
	{"TSG-24", "cli.js", "await Promise.resolve();\n" + tsReg, []string{"a", "acond"}},
	{"TSG-25", "cli.js", "const n = 1 + 2;\n" + tsReg, []string{"a"}},
	{"TSG-26", "cli.js", "for (;;) { break; }\n" + tsReg, []string{"a", "acond"}},
	{"TSG-27", "cli.js", tsReg, []string{"a"}},
	{"TSG-29", "cli.js", "try { JSON.parse(\"x\"); } catch (e) { " + tsReg + " }", []string{"acond", "none", "noa"}},
	{"TSG-30", "cli.js", "const K = class { m() {} };\n" + tsReg, []string{"a"}},
	{"TSG-31", "cli.js", "class K { m() { " + tsReg + " } }\nnew K().m();", []string{"noa", "none", "aunproven", "acond"}},
	{"TSG-32", "cli.js", "class K {}\n" + tsReg, []string{"a"}},
	{"TSG-33", "cli.js", "class B {}\nclass K extends B {}\n" + tsReg, []string{"a"}},
	{"TSG-34", "cli.js", "class K { static { " + tsReg + " } }", []string{"a", "none", "noa", "acond"}},
	{"TSG-36", "cli.js", "const o = { [\"k\"]: 1 };\n" + tsReg, []string{"a"}},
	{"TSG-41", "cli.js", "for (const x of [1]) { continue; }\n" + tsReg, []string{"a", "acond"}},
	{"TSG-43", "cli.ts", "function d(c: any) { return c; }\n@d class K {}\n" + tsReg, []string{"a", "acond"}},
	{"TSG-45", "cli.js", "do { " + tsReg + " } while (false);", []string{"acond", "none", "noa"}},
	{"TSG-46", "cli.js", "if (process.env.X) {} else { " + tsReg + " }", []string{"acond"}},
	{"TSG-48", "cli.ts", "enum E { A = 1 }\n" + tsReg, []string{"a"}},
	{"TSG-49", "cli.ts", "enum E { A }\n" + tsReg, []string{"a"}},
	{"TSG-50", "cli.ts", "enum E { A }\n" + tsReg, []string{"a"}},
	{"TSG-51", "cli.js", "program.command(\"\\u0061\").action(runA);", []string{"a"}},
	{"TSG-53", "cli.js", "const k = 1;\nexport { k };\n" + tsReg, []string{"a"}},
	{"TSG-54", "cli.js", "const k = 1;\nexport { k as kk };\n" + tsReg, []string{"a"}},
	{"TSG-55", "cli.js", "export const k = 1;\n" + tsReg, []string{"a"}},
	{"TSG-56", "cli.js", tsReg, []string{"a"}},
	{"TSG-57", "cli.ts", "class B {}\nclass K extends B {}\n" + tsReg, []string{"a"}},
	{"TSG-59", "cli.js", "const f = false;\n" + tsReg, []string{"a"}},
	{"TSG-60", "cli.js", "class K { x = 1; }\nnew K();\n" + tsReg, []string{"a", "acond"}},
	{"TSG-61", "cli.js", "try { } finally { " + tsReg + " }", []string{"a", "acond"}},
	{"TSG-63", "cli.js", "for (const k in { x: 1 }) { " + tsReg + " }", []string{"none", "noa", "acond"}},
	{"TSG-64", "cli.js", "for (let i = 0; i < 1; i++) { " + tsReg + " }", []string{"none", "noa", "acond"}},
	{"TSG-65", "cli.js", "function f(a, b) { " + tsReg + " }\nf(1, 2);", []string{"a"}},
	{"TSG-66", "cli.js", "f();\nfunction f() { " + tsReg + " }", []string{"a"}},
	{"TSG-67", "cli.js", "const f = function () { " + tsReg + " };\nf();", []string{"a"}},
	{"TSG-70", "cli.js", "const g = function* () { " + tsReg + " };\ng();", []string{"noa", "none"}},
	{"TSG-71", "cli.js", "function* g() { " + tsReg + " }\ng();", []string{"noa", "none"}},
	{"TSG-76", "cli.js", "const x = 1;\n" + tsReg, []string{"a"}},
	{"TSG-77", "cli.js", "if (process.env.X) { " + tsReg + " }", []string{"acond"}},
	{"TSG-79", "cli.js", "import(\"./other.js\");\n" + tsReg, []string{"a", "acond"}},
	{"TSG-80", "cli.ts", "namespace N { export const x = 1; }\nimport y = N.x;\n" + tsReg, []string{"a", "acond"}},
	{"TSG-82", "cli.js", tsReg, []string{"a"}},
	{"TSG-83", "cli.ts", "import fs = require(\"fs\");\n" + tsReg, []string{"a", "acond"}},
	{"TSG-84", "cli.js", tsReg, []string{"a"}},
	{"TSG-85", "cli.js", tsReg, []string{"a"}},
	{"TSG-89", "cli.ts", "function id<T>(x: T) { return x; }\nconst f = id<number>;\n" + tsReg, []string{"a"}},
	{"TSG-92", "cli.ts", "namespace N { export const x = 1; }\n" + tsReg, []string{"a", "acond"}},
	{"TSG-94", "cli.jsx", "const el = <div id=\"x\" />;\n" + tsReg, []string{"a"}},
	{"TSG-96", "cli.jsx", "const el = <div>x</div>;\n" + tsReg, []string{"a"}},
	{"TSG-97", "cli.jsx", "const el = <div>{1}</div>;\n" + tsReg, []string{"a"}},
	{"TSG-99", "cli.jsx", "const el = <div></div>;\n" + tsReg, []string{"a"}},
	{"TSG-100", "cli.jsx", "const el = <br />;\n" + tsReg, []string{"a"}},
	{"TSG-102", "cli.js", "outer: for (const x of [1]) { break outer; }\n" + tsReg, []string{"a", "acond"}},
	{"TSG-103", "cli.js", "const c = program.command(\"a\");\nc.action(runA);", []string{"a"}},
	{"TSG-107", "cli.js", tsReg, []string{"a"}},
	{"TSG-109", "cli.js", "const o = { m() { " + tsReg + " } };\no.m();", []string{"a", "none", "noa", "acond", "aunproven"}},
	{"TSG-111", "cli.ts", "declare module \"x\" { export const y: number; }\n" + tsReg, []string{"a"}},
	{"TSG-112", "cli.js", tsReg, []string{"a"}},
	{"TSG-113", "cli.js", "export * as ns from \"./other.js\";\n" + tsReg, []string{"a", "acond"}},
	{"TSG-114", "cli.js", "import * as o from \"./other.js\";\n" + tsReg, []string{"a", "acond"}},
	{"TSG-115", "cli.ts", "namespace A.B { export const x = 1; }\n" + tsReg, []string{"a", "acond"}},
	{"TSG-117", "cli.js", "const d = new Date();\n" + tsReg, []string{"a", "acond"}},
	{"TSG-118", "cli.ts", "program!.command(\"a\").action(runA);", []string{"a"}},
	{"TSG-119", "cli.js", "const n = null;\n" + tsReg, []string{"a"}},
	{"TSG-120", "cli.js", "const n = 1;\n" + tsReg, []string{"a"}},
	{"TSG-121", "cli.js", "program.command(\"a\", { hidden: false }).action(runA);", []string{"a"}},
	{"TSG-122", "cli.js", "const { x = 1 } = {};\n" + tsReg, []string{"a"}},
	{"TSG-123", "cli.js", "const { x } = { x: 1 };\n" + tsReg, []string{"a"}},
	{"TSG-127", "cli.js", "program?.command(\"a\").action(runA);", []string{"a"}},
	{"TSG-128", "cli.ts", "function f(x?: number) { " + tsReg + " }\nf();", []string{"a"}},
	{"TSG-131", "cli.js", "program.command(\"a\", { isDefault: false }).action(runA);", []string{"a"}},
	{"TSG-132", "cli.js", "const { x: y } = { x: 1 };\n" + tsReg, []string{"a"}},
	{"TSG-133", "cli.js", "(program).command(\"a\").action(runA);", []string{"a"}},
	{"TSG-136", "cli.js", "class K { #x = 1; }\n" + tsReg, []string{"a"}},
	{"TSG-137", "cli.js", tsReg, []string{"a"}},
	{"TSG-138", "cli.js", tsReg, []string{"a"}},
	{"TSG-140", "cli.ts", "class K { x = 1; }\nnew K();\n" + tsReg, []string{"a", "acond"}},
	{"TSG-145", "cli.ts", "function f(x: number) { " + tsReg + " }\nf(1);", []string{"a"}},
	{"TSG-146", "cli.js", "const [x, ...rest] = [1, 2];\n" + tsReg, []string{"a"}},
	{"TSG-148", "cli.js", "function f() { return; " + tsReg + " }\nf();", []string{"noa"}},
	{"TSG-149", "cli.ts", "(program satisfies object).command(\"a\").action(runA);", []string{"a"}},
	{"TSG-150", "cli.js", "(0, program.command(\"a\").action(runA));", []string{"a"}},
	{"TSG-151", "cli.js", "const x = 1;\nconst o = { x };\n" + tsReg, []string{"a"}},
	{"TSG-152", "cli.js", "const { x } = { x: 1 };\n" + tsReg, []string{"a"}},
	{"TSG-153", "cli.js", "const xs = [...[1]];\n" + tsReg, []string{"a", "acond"}},
	{"TSG-154", "cli.js", "{ " + tsReg + " }", []string{"a"}},
	{"TSG-155", "cli.js", "l: for (;;) { break l; }\n" + tsReg, []string{"a", "acond"}},
	{"TSG-156", "cli.js", tsReg, []string{"a"}},
	{"TSG-157", "cli.js", tsReg, []string{"a"}},
	{"TSG-158", "cli.js", "program[\"command\"](\"a\").action(runA);", []string{"a"}},
	{"TSG-159", "cli.js", "class B { m() {} }\nclass K extends B { m() { super.m(); } }\n" + tsReg, []string{"a"}},
	{"TSG-160", "cli.js", "switch (process.env.X) { case \"y\": " + tsReg + " }", []string{"acond"}},
	{"TSG-161", "cli.js", "switch (process.env.X) { case \"y\": " + tsReg + " }", []string{"acond"}},
	{"TSG-162", "cli.js", "switch (process.env.X) { default: " + tsReg + " }", []string{"acond", "a"}},
	{"TSG-163", "cli.js", "switch (1) { default: }\n" + tsReg, []string{"a"}},
	{"TSG-165", "cli.js", "program.command(`a`).action(runA);", []string{"a"}},
	{"TSG-166", "cli.js", "const s = `${1}`;\n" + tsReg, []string{"a"}},
	{"TSG-168", "cli.js", "process.env.X ? " + strings.TrimSuffix(tsReg, ";") + " : 0;", []string{"acond"}},
	{"TSG-169", "cli.js", "function f() { return this; }\n" + tsReg, []string{"a"}},
	{"TSG-171", "cli.js", "if (process.env.X) { throw new Error(\"x\"); }\n" + tsReg, []string{"a"}},
	{"TSG-172", "cli.js", "const t = true;\n" + tsReg, []string{"a"}},
	{"TSG-173", "cli.js", "try { " + tsReg + " } catch (e) {}", []string{"acond"}},
	{"TSG-178", "cli.ts", "(<any>program).command(\"a\").action(runA);", []string{"a"}},
	{"TSG-185", "cli.js", "const n = -1;\n" + tsReg, []string{"a"}},
	{"TSG-186", "cli.js", "const u = undefined;\n" + tsReg, []string{"a"}},
	{"TSG-188", "cli.js", "let i = 0;\ni++;\n" + tsReg, []string{"a"}},
	{"TSG-189", "cli.js", "{ using x = null; }\n" + tsReg, []string{"a", "acond"}},
	{"TSG-190", "cli.js", "var v = 1;\n" + tsReg, []string{"a"}},
	{"TSG-191", "cli.js", "const v = 1;\n" + tsReg, []string{"a"}},
	{"TSG-192", "cli.js", "while (process.env.X) { " + tsReg + " }", []string{"acond", "none", "noa"}},
	{"TSG-193", "cli.cjs", "const { program } = require(\"commander\");\nfunction runA() {}\nwith ({}) { " + tsReg + " }\nprogram.parse();", []string{"none"}},
	{"TSG-194", "cli.js", "function* g() { yield 1; }\n" + tsReg, []string{"a"}},
	{"TSG-195", "cli.js", "function reg(p) { p.command(\"a\").action(runA); }\nreg(program);", []string{"a"}},
	{"TSG-196", "cli.cjs", "const { program } = require(\"commander\");\nfunction runA() {}\neval(\"1\");\n" + tsReg + "\nprogram.parse();", []string{"a", "acond", "none"}},
	{"TSG-197", "cli.js", "new Function(\"return 1\");\n" + tsReg, []string{"a", "acond", "none"}},
	{"TSG-198", "cli.js", "const fs = [() => 1];\nfs[0]();\n" + tsReg, []string{"a", "acond"}},
	{"TSG-199", "cli.js", "function reg(p) { p.command(\"a\").action(runA); }\nreg.call(null, program);", []string{"none", "noa"}},
	{"TSG-200", "cli.js", "const f = null;\nf?.(program.command(\"a\").action(runA));", []string{"noa", "none"}},
	{"TSG-201", "cli.js", "const tag = (s) => s;\ntag`x`;\n" + tsReg, []string{"a", "acond"}},
	{"TSG-202", "cli.js", "process.exit(0);\n" + tsReg, []string{"none"}},
	{"TSG-203", "cli.js", tsReg + "\n" + tsReg, []string{"none"}},
	{"TSG-204", "cli.js", "function late() { program.command(\"b\").action(runA); }\nprogram.parse();\nlate();\n" + tsReg, []string{"noa", "none"}},
	{"TSG-205", "cli.js", "setTimeout(() => { " + tsReg + " }, 0);", []string{"noa", "none"}},
	{"TSG-206", "cli.js", "async function f() { await 0; " + tsReg + " }\nf();", []string{"noa", "none"}},
	{"TSG-207", "cli.js", "const none = null;\nnone?.command(\"a\").action(runA);", []string{"noa", "none"}},
	{"TSG-208", "cli.js", "program.command(\"a\").action(runA);\nconst o = program.opts();", []string{"a"}},
	{"TSG-209", "cli.js", "const k = \"command\";\nprogram[k](\"a\").action(runA);", []string{"none"}},
	{"TSG-210", "cli.js", "const none = null;\nnone?.[\"command\"](\"a\");\n" + tsReg, []string{"a"}},
	{"TSG-211", "cli.js", "process.env.X && " + tsReg, []string{"acond"}},
	{"TSG-212", "cli.js", "let c = null;\nc ??= " + tsReg, []string{"a", "none"}},
	{"TSG-213", "cli.js", "false ? " + strings.TrimSuffix(tsReg, ";") + " : 0;", []string{"noa"}},
	{"TSG-214", "cli.js", "if (false) { " + tsReg + " }", []string{"noa"}},
	{"TSG-215", "cli.js", "while (true) { break; }\n" + tsReg, []string{"a", "acond"}},
	{"TSG-216", "cli.js", "for (let i = 0; i < 0; " + strings.TrimSuffix(tsReg, ";") + ") {}", []string{"noa", "none", "acond"}},
	{"TSG-217", "cli.js", "for (;;) {}\n" + tsReg, []string{"noa", "none"}},
	{"TSG-218", "cli.js", "switch (1) { case " + strings.TrimSuffix(tsReg, ";") + ": }", []string{"a", "acond", "none"}},
	{"TSG-219", "cli.ts", "function f(p: unknown = " + strings.TrimSuffix(tsReg, ";") + ") {}\nf(1);", []string{"noa", "none"}},
	{"TSG-220", "cli.ts", "function f(p?: unknown) {}\nf();\n" + tsReg, []string{"a"}},
	{"TSG-221", "cli.js", "function f(p = " + strings.TrimSuffix(tsReg, ";") + ") {}\nf(1);", []string{"noa", "none"}},
	{"TSG-222", "cli.js", "const { x = " + strings.TrimSuffix(tsReg, ";") + " } = { x: 1 };", []string{"noa", "none", "acond", "a"}},
	{"TSG-223", "cli.js", "program.command(\"a\", { __proto__: { hidden: true } }).action(runA);", []string{"a", "aunproven", "none"}},
	{"TSG-224", "cli.js", "const k = \"hidden\";\nprogram.command(\"a\", { [k]: true }).action(runA);", []string{"a", "aunproven", "none"}},
	{"TSG-225", "cli.js", "program.command(\"a\", { get hidden() { return false; } }).action(runA);", []string{"a", "aunproven", "none"}},
	{"TSG-226", "cli.js", "import { Command } from \"commander\";\nclass Mine extends Command {}\nconst m = new Mine();\nm.command(\"a\").action(runA);\nm.parse();", []string{"noa", "none"}},
	{"TSG-227", "cli.ts", "import { Command } from \"commander\";\nclass Mine extends Command {}\nconst m = new Mine();\nm.command(\"a\").action(runA);\nm.parse();", []string{"noa", "none"}},
	{"TSG-228", "cli.js", "const c = program.command(\"a\").action(runA);\ndelete c.parent;", []string{"none", "noa"}},
	{"TSG-229", "cli.cjs", "'use strict';\nconst { program } = require(\"commander\");\nfunction runA() {}\n" + tsReg + "\nprogram.parse();", []string{"a"}},
	{"TSG-230", "cli.cjs", "const { program } = require(\"commander\");\nfunction runA() {}\nif (process.env.X) { function g() { " + tsReg + " } }\nprogram.parse();", []string{"noa", "none"}},
	{"TSG-231", "cli.cjs", "const { program } = require(\"commander\");\nfunction runA() {}\nfunction f(p) { arguments[0] = null; p.command(\"a\").action(runA); }\nf(program);\nprogram.parse();", []string{"none", "noa"}},
	{"TSG-232", "cli.js", "function f() { const program = { command() { return { action() {} }; } }; program.command(\"b\"); }\nf();\n" + tsReg, []string{"a", "acond"}},
	{"TSG-233", "cli.cjs", "const { program } = require(\"commander\");\nfunction runA() {}\nglobalThis.p = program;\n" + tsReg + "\nprogram.parse();", []string{"none"}},
	{"TSG-234", "cli.js", "var v = 1;\nvar v = 2;\n" + tsReg, []string{"a"}},
	{"TSG-235", "cli.js", "import \"./cycle.js\";\n" + tsReg, []string{"a", "acond"}},
	{"TSG-236", "cli.js", "import { createRequire } from \"node:module\";\nconst require = createRequire(import.meta.url);\nconst c2 = require(\"commander\");\n" + tsReg, []string{"a", "acond", "none", "aunproven"}},
	{"TSG-237", "cli.js", tsReg + "\nconst = ;", []string{"none"}},
}

// TestEntryGrammarAuditTSPrograms is test 4.1 c of the grammar audit: one
// generated program per read and refused row, each checked against the
// verdicts the row allows (claimed exactly, conditional, without the
// command, or nothing). With the audit present (the private tree), every
// read and refused row has its program (TestTSGrammarProgramsAudit in
// the audit records checks the ids).
func TestEntryGrammarAuditTSPrograms(t *testing.T) {
	var programs []tsProgram
	for _, c := range tsGrammarCases {
		files := map[string]string{"package.json": tsPkgCommander, "other.js": "export const o = 1;\n"}
		code := c.code
		if !strings.HasSuffix(c.file, ".cjs") && !strings.Contains(code, "from \"commander\"") {
			code = "import { program } from \"commander\";\nfunction runA() {}\n" + code
		}
		if !strings.Contains(code, ".parse()") {
			code += "\nprogram.parse();\n"
		}
		if strings.Contains(code, "cycle.js") {
			files["cycle.js"] = "import \"./cli.js\";\nexport const c = 1;\n"
		}
		files[c.file] = code
		programs = append(programs, tsProgram{name: c.row, files: files})
	}
	got := tsLinkPrograms(t, programs)
	for i, c := range tsGrammarCases {
		outcome := tsOutcome(got[i])
		ok := false
		for _, w := range c.want {
			ok = ok || w == outcome
		}
		if !ok {
			t.Errorf("%s: %s, want one of %v:\n%s", c.row, outcome, c.want, strings.Join(tsRecordLines(got[i]), "\n"))
		}
	}
	rows := map[string]bool{}
	for _, c := range tsGrammarCases {
		if rows[c.row] {
			t.Errorf("%s has two programs", c.row)
		}
		rows[c.row] = true
	}
	if len(rows) != 162 {
		t.Errorf("%d programs, the audit has 162 read and refused rows (checked against the audit by TestTSGrammarProgramsAudit)", len(rows))
	}
}

// tsOutcome classifies a program's records by its command "a".
func tsOutcome(nodes []contract.Node) string {
	if len(nodes) == 0 {
		return "none"
	}
	for _, n := range nodes {
		view, _ := entry.InferredView(n)
		path, _ := view.Attributes["path"].([]any)
		if len(path) != 1 || path[0] != "a" {
			continue
		}
		if c, _ := view.Attributes["conditional"].(bool); c {
			return "acond"
		}
		if view.Attributes["handler"] == entry.HandlerFunction && strings.HasSuffix(view.Attributes["handler_identity"].(string), "#runA") {
			return "a"
		}
		return "aunproven"
	}
	return "noa"
}

// TestEntryTB3RowsTSPrograms runs one generated program per form of the
// rows unit TB3 added or narrowed (test 4.1 c): ECM-U4 (configureHelp and
// configureOutput), EMT-K3 (serveStdio) and EMT-U4, GTS-13 (an import()
// of a name bound to a literal), GTS-39 (a relative module the repository
// does not hold) and the TSG-197 forms
// (a method named eval on another object; eval on the global object, also
// through a binding; a vm function).
func TestEntryTB3RowsTSPrograms(t *testing.T) {
	cm := func(call string) string {
		return "import { program } from \"commander\";\nimport vm from \"node:vm\";\nfunction runA() {}\nprogram.command(\"a\").action(runA);\n" + call + "\nprogram.parse();\n"
	}
	srv := func(body string) string {
		return "import { McpServer } from \"@modelcontextprotocol/server\";\nimport { serveStdio } from \"@modelcontextprotocol/server/stdio\";\nfunction h() { return { content: [] }; }\n" + body
	}
	cases := []struct {
		name, pkg, code string
		// want: "base" (the claims of the program without the call), "none"
		// (nothing claimed), "inferred" (claimed, every record inferred
		// only), "tool" (one unconditional tool a, a fact record).
		want string
	}{
		{"ECM-U4 configureHelp literal", tsPkgCommander, cm("program.configureHelp({ sortSubcommands: true, subcommandTerm: (c) => c.name() });"), "base"},
		{"ECM-U4 configureOutput literal", tsPkgCommander, cm("program.configureOutput({ writeErr: (s) => program.help(), outputError: (s, w) => w(s) });"), "base"},
		{"ECM-U4 visibleCommands", tsPkgCommander, cm("program.configureHelp({ visibleCommands: (c) => c.commands });"), "none"},
		{"ECM-U4 no argument", tsPkgCommander, cm("program.configureHelp().visibleCommands = (c) => c.commands;"), "none"},
		{"ECM-U4 not in place", tsPkgCommander, cm("const cfg = { sortSubcommands: true };\nprogram.configureHelp(cfg);"), "none"},
		{"TSG-197 method eval", tsPkgCommander, cm("const client = { eval(s) { return s.length; } };\nclient.eval(\"return 1\");"), "base"},
		{"TSG-197 globalThis.eval", tsPkgCommander, cm("globalThis.eval(\"1\");"), "inferred"},
		// The global object bound to a name may reach a built-in's
		// prototype: closed list 3b refuses the program (startup shapes).
		{"TSG-197 global alias", tsPkgCommander, cm("const g = globalThis;\ng.eval(\"1\");"), "none"},
		{"TSG-197 vm", tsPkgCommander, cm("vm.runInThisContext(\"1\");"), "inferred"},
		{"EMT-K3 serveStdio", tsPkgServer, srv("serveStdio(() => {\n  const s = new McpServer({ name: \"s\", version: \"1\" });\n  s.registerTool(\"a\", { title: \"A\" }, h);\n  return s;\n});\n"), "tool"},
		{"EMT-K3 async factory", tsPkgServer, srv("async function make(ctx) {\n  const s = new McpServer({ name: \"s\", version: \"1\" });\n  s.registerTool(\"a\", { title: \"A\" }, h);\n  return s;\n}\nserveStdio(make);\n"), "tool"},
		{"GTS-13 literal specifier", tsPkgCommander, cm("export const prog = program;\nimport(\"left-pad\");"), "nonempty"},
		{"GTS-13 name bound to a literal", tsPkgCommander, cm("export const prog = program;\nconst n = \"left-pad\";\nimport(n);"), "same:GTS-13 literal specifier"},
		{"GTS-13 other specifier", tsPkgCommander, cm("export const prog = program;\nimport(process.env.X);"), "none"},
		{"GTS-39 missing module", tsPkgCommander, cm("export const prog = program;\nawait import(\"./generated/missing.js\");"), "ea5"},
		{"GTS-39 missing static import", tsPkgCommander, "import \"./generated/git-commit.js\";\n" + cm("export const prog = program;"), "ea5"},
		{"EMT-U4 factory no function", tsPkgServer, srv("function make() {\n  const s = new McpServer({ name: \"s\", version: \"1\" });\n  s.registerTool(\"a\", { title: \"A\" }, h);\n  return s;\n}\nserveStdio(make());\n"), "none"},
	}
	programs := []tsProgram{{name: "base", files: map[string]string{"package.json": tsPkgCommander, "cli.js": cm("")}}}
	for _, c := range cases {
		programs = append(programs, tsProgram{name: c.name, files: map[string]string{"package.json": c.pkg, "cli.js": c.code}})
	}
	got := tsLinkPrograms(t, programs)
	base := strings.Join(tsRecordLines(got[0]), "\n")
	if base == "" {
		t.Fatal("the base program claims nothing")
	}
	byName := map[string]string{}
	for i, c := range cases {
		nodes := got[i+1]
		lines := strings.Join(tsRecordLines(nodes), "\n")
		byName[c.name] = lines
		if other, ok := strings.CutPrefix(c.want, "same:"); ok {
			if lines != byName[other] {
				t.Errorf("%s: claims %s, want those of %s:\n%s", c.name, lines, other, byName[other])
			}
			continue
		}
		switch c.want {
		case "nonempty":
			if len(nodes) == 0 {
				t.Errorf("%s: claims nothing", c.name)
			}
		case "ea5":
			if len(nodes) == 0 {
				t.Errorf("%s: claims nothing", c.name)
			}
			for _, n := range nodes {
				if a, _ := n.Attributes["assumes"].([]any); n.Attributes["tier"] != entry.TierInferred || !slices.Contains(a, any("EA-5")) {
					t.Errorf("%s: %s is no inferred record resting on EA-5", c.name, n.Identity)
				}
			}
		case "base":
			if lines != base {
				t.Errorf("%s: claims changed:\n%s\nbase:\n%s", c.name, lines, base)
			}
		case "none":
			if len(nodes) != 0 {
				t.Errorf("%s: claims %s, want none", c.name, lines)
			}
		case "inferred":
			if len(nodes) == 0 {
				t.Errorf("%s: claims nothing", c.name)
			}
			for _, n := range nodes {
				if n.Attributes["tier"] != entry.TierInferred {
					t.Errorf("%s: %s is no inferred-only record", c.name, n.Identity)
				}
				if a, _ := n.Attributes["assumes"].([]any); !slices.Contains(a, any("EA-1")) {
					t.Errorf("%s: %s does not rest on EA-1 (%v)", c.name, n.Identity, a)
				}
			}
		case "tool":
			if len(nodes) != 1 || nodes[0].Kind != entry.KindTool || nodes[0].Attributes["name"] != "a" ||
				nodes[0].Attributes["conditional"] != false || nodes[0].Attributes["tier"] != nil || nodes[0].Attributes["program_file"] != "cli.js" {
				t.Errorf("%s: claims %s, want the fact tool a", c.name, lines)
			}
		}
	}
}

// TestEntryTB4RowsTSPrograms runs one generated program per form of the
// rows unit TB4 added (test 4.1 c): EYA-K3 (the yargs 17.x singleton,
// read when package scripts run the file with ts-node and the tsconfig
// chain proves CommonJS output with esModuleInterop, GTS-22, GTS-44, or
// when a CommonJS module requires yargs), a destructured `argv` (EYA-K1),
// GTS-46 (compiled output mapped to its source by the package's build)
// and EMT-K4 (a server a command's handler starts).
func TestEntryTB4RowsTSPrograms(t *testing.T) {
	const y17 = `"yargs":"17.7.2"`
	pkg := func(typ, deps, scripts string) string {
		out := `{"name":"p","version":"1.0.0"`
		if typ != "" {
			out += `,"type":"` + typ + `"`
		}
		if scripts != "" {
			out += `,"scripts":{` + scripts + `}`
		}
		return out + `,"dependencies":{` + deps + `},"devDependencies":{"ts-node":"10.9.2","typescript":"5.9.3"}}`
	}
	cjsConfig := `{"compilerOptions":{"module":"commonjs","esModuleInterop":true}}`
	single := "import yargs from \"yargs\";\nfunction runA() {}\nyargs.command(\"a\", \"a\", {}, runA);\nyargs.parse();\n"
	tsNode := func(config, script, code string) map[string]string {
		return map[string]string{"package.json": pkg("", y17, `"go":"`+script+`"`), "tsconfig.json": config, "cli.ts": code}
	}
	cm := "import { Command } from \"commander\";\nfunction runA() {}\nconst program = new Command();\nprogram.command(\"a\").action(runA);\nprogram.parse();\n"
	built := func(scripts string, extra map[string]string) map[string]string {
		files := map[string]string{
			"package.json": `{"name":"p","version":"1.0.0","type":"module","bin":{"p":"bin/cli.js"},"scripts":{` + scripts + `},"dependencies":{"commander":"15.1.0"}}`,
			"bin/cli.js":   "#!/usr/bin/env node\nimport \"../dist/cli.js\";\n",
			"src/cli.ts":   cm,
		}
		for k, v := range extra {
			files[k] = v
		}
		return files
	}
	cases := []struct {
		name  string
		files map[string]string
		// want: "cmd" (command a claimed), "cmdea5" (claimed, every record
		// inferred or refined under EA-5), "none", "tool" (tool t claimed,
		// inferred, conditional, started by command mcp).
		want string
	}{
		{"EYA-K3 ts-node", tsNode(cjsConfig, "ts-node cli.ts", single), "cmd"},
		{"EYA-K3 ts-node extends", map[string]string{"package.json": pkg("", y17, `"go":"ts-node -T cli.ts"`), "base.json": `{"compilerOptions":{"esModuleInterop":true}}`,
			"tsconfig.json": `{"extends":"./base.json"}`, "cli.ts": single}, "cmd"},
		{"EYA-K3 no interop", tsNode(`{"compilerOptions":{"module":"commonjs"}}`, "ts-node cli.ts", single), "none"},
		{"EYA-K3 module esnext", tsNode(`{"compilerOptions":{"module":"esnext","esModuleInterop":true}}`, "ts-node cli.ts", single), "none"},
		{"EYA-K3 ts-node section", tsNode(`{"compilerOptions":{"module":"commonjs","esModuleInterop":true},"ts-node":{"esm":true}}`, "ts-node cli.ts", single), "none"},
		{"EYA-K3 --esm", tsNode(cjsConfig, "ts-node --esm cli.ts", single), "none"},
		{"EYA-K3 compiler options", tsNode(cjsConfig, "ts-node -O {} cli.ts", single), "none"},
		{"EYA-K3 node runner", tsNode(cjsConfig, "node cli.ts", single), "none"},
		{"EYA-K3 two runners", map[string]string{"package.json": pkg("", y17, `"go":"ts-node cli.ts","go2":"node cli.ts"`), "tsconfig.json": cjsConfig, "cli.ts": single}, "none"},
		{"EYA-K3 module package", map[string]string{"package.json": pkg("module", y17, `"go":"ts-node cli.ts"`), "tsconfig.json": cjsConfig, "cli.ts": single}, "none"},
		{"EYA-K3 repository preload", tsNode(cjsConfig, "ts-node -r ./pre.js cli.ts", single), "none"},
		{"EYA-K3 package preload", tsNode(cjsConfig, "ts-node -r dotenv/config cli.ts", single), "cmdea5"},
		{"EYA-K3 yargs 18", map[string]string{"package.json": pkg("", `"yargs":"18.2.0"`, `"go":"ts-node cli.ts"`), "tsconfig.json": cjsConfig, "cli.ts": single}, "none"},
		{"EYA-K3 require", map[string]string{"package.json": pkg("", y17, ""), "cli.js": "const yargs = require(\"yargs\");\nfunction runA() {}\nyargs.command(\"a\", \"a\", {}, runA).parse();\n"}, "cmd"},
		{"EYA-K3 require in a module package", map[string]string{"package.json": pkg("module", y17, ""), "cli.js": "const yargs = require(\"yargs\");\nfunction runA() {}\nyargs.command(\"a\", \"a\", {}, runA).parse();\n"}, "none"},
		{"EYA-K1 destructured argv", map[string]string{"package.json": pkg("", `"yargs":"18.2.0"`, ""), "cli.js": "import yargs from \"yargs\";\nimport { hideBin } from \"yargs/helpers\";\nfunction runA() {}\nconst { argv } = yargs(hideBin(process.argv)).command(\"a\", \"a\", {}, runA);\n"}, "cmd"},
		{"EYA-K1 destructured other key", map[string]string{"package.json": pkg("", `"yargs":"18.2.0"`, ""), "cli.js": "import yargs from \"yargs\";\nimport { hideBin } from \"yargs/helpers\";\nfunction runA() {}\nconst { argv, other } = yargs(hideBin(process.argv)).command(\"a\", \"a\", {}, runA);\n"}, "none"},
		{"GTS-46 tsup command line", built(`"build":"tsup src/cli.ts --format esm"`, nil), "cmd"},
		{"GTS-46 tsup configuration", built(`"build":"tsup"`, map[string]string{"tsup.config.ts": "import { defineConfig } from \"tsup\";\nexport default defineConfig({ entry: [\"src/cli.ts\"], format: [\"esm\"] });\n"}), "cmd"},
		{"GTS-46 tsup cjs default", built(`"build":"tsup src/cli.ts"`, nil), "none"},
		{"GTS-46 tsup onSuccess", built(`"build":"tsup"`, map[string]string{"tsup.config.ts": "export default { entry: [\"src/cli.ts\"], format: \"esm\", onSuccess: \"node x.js\" };\n"}), "none"},
		{"GTS-46 tsup define", built(`"build":"tsup"`, map[string]string{"tsup.config.ts": "export default { entry: [\"src/cli.ts\"], format: \"esm\", define: { X: \"1\" } };\n"}), "none"},
		{"GTS-46 tsup function configuration", built(`"build":"tsup"`, map[string]string{"tsup.config.ts": "export default () => ({ entry: [\"src/cli.ts\"], format: \"esm\" });\n"}), "cmd"},
		{"GTS-46 tsup function configuration reading its options", built(`"build":"tsup"`, map[string]string{"tsup.config.ts": "import { defineConfig } from \"tsup\";\nexport default defineConfig((options) => ({ clean: !options.watch, entry: [\"src/cli.ts\"], format: [\"esm\"] }));\n"}), "cmd"},
		{"GTS-46 tsup function configuration choosing the entry", built(`"build":"tsup"`, map[string]string{"tsup.config.ts": "export default (options) => ({ entry: options.watch ? [\"src/other.ts\"] : [\"src/cli.ts\"], format: \"esm\" });\n"}), "none"},
		{"GTS-46 tsup async function configuration", built(`"build":"tsup"`, map[string]string{"tsup.config.ts": "export default async () => ({ entry: [\"src/cli.ts\"], format: \"esm\" });\n"}), "none"},
		{"GTS-46 tsup onSuccess copying a stylesheet", built(`"build":"tsup"`, map[string]string{"tsup.config.ts": "import { copyFileSync } from \"fs\";\nexport default { entry: [\"src/cli.ts\"], format: \"esm\", onSuccess: async () => { copyFileSync(\"src/a.css\", \"dist/a.css\"); } };\n"}), "cmd"},
		{"GTS-46 tsup onSuccess copying a module", built(`"build":"tsup"`, map[string]string{"tsup.config.ts": "import { copyFileSync } from \"fs\";\nexport default { entry: [\"src/cli.ts\"], format: \"esm\", onSuccess: async () => { copyFileSync(\"src/x.js\", \"dist/cli.js\"); } };\n"}), "none"},
		{"GTS-46 tsup onSuccess doing more", built(`"build":"tsup"`, map[string]string{"tsup.config.ts": "import { copyFileSync } from \"fs\";\nexport default { entry: [\"src/cli.ts\"], format: \"esm\", onSuccess: async () => { copyFileSync(\"src/a.css\", \"dist/a.css\"); console.log(1); } };\n"}), "none"},
		{"GTS-46 two sources", built(`"build":"tsup src/cli.ts --format esm","build2":"esbuild other.ts --bundle --outfile=dist/cli.js"`, map[string]string{"other.ts": cm}), "none"},
		{"GTS-46 writer tool", built(`"build":"tsup src/cli.ts --format esm && rollup -c"`, nil), "none"},
		{"GTS-46 repository script", built(`"build":"tsup src/cli.ts --format esm","post":"node scripts/fix.js"`, map[string]string{"scripts/fix.js": "console.log(1);\n"}), "none"},
		{"GTS-46 esbuild", built(`"build":"esbuild src/cli.ts --bundle --platform=node --outdir=dist"`, nil), "cmd"},
		{"GTS-46 esbuild without bundle", built(`"build":"esbuild src/cli.ts --platform=node --outdir=dist"`, nil), "none"},
		{"GTS-46 esbuild define", built(`"build":"esbuild src/cli.ts --bundle --define:X=1 --outfile=dist/cli.js"`, nil), "none"},
		{"GTS-46 tsc", built(`"build":"tsc -p tsconfig.build.json"`, map[string]string{"tsconfig.build.json": `{"compilerOptions":{"outDir":"dist","rootDir":"src","module":"nodenext"},"include":["src"]}`}), "cmd"},
		{"GTS-46 tsc without rootDir", built(`"build":"tsc -p tsconfig.build.json"`, map[string]string{"tsconfig.build.json": `{"compilerOptions":{"outDir":"dist","module":"nodenext"},"include":["src"]}`}), "none"},
		{"GTS-46 tsc noEmit", built(`"build":"tsc -p tsconfig.build.json"`, map[string]string{"tsconfig.build.json": `{"compilerOptions":{"outDir":"dist","rootDir":"src","noEmit":true},"include":["src"]}`}), "none"},
		{"GTS-46 output and source both loaded", built(`"build":"tsup src/cli.ts --format esm"`, map[string]string{"bin/cli.js": "#!/usr/bin/env node\nimport \"../src/cli.ts\";\nimport \"../dist/cli.js\";\n"}), "cmd"},
		{"EMT-K4 commander action", map[string]string{"package.json": `{"name":"p","version":"1.0.0","type":"module","dependencies":{"commander":"15.1.0","@modelcontextprotocol/server":"2.4.0"}}`,
			"cli.js": "import { Command } from \"commander\";\nimport { McpServer } from \"@modelcontextprotocol/server\";\nimport { serveStdio } from \"@modelcontextprotocol/server/stdio\";\nfunction h() { return { content: [] }; }\nfunction make() {\n  const s = new McpServer({ name: \"s\", version: \"1\" });\n  s.registerTool(\"t\", { title: \"T\" }, h);\n  return s;\n}\nconst program = new Command();\nprogram.command(\"mcp\").action(() => serveStdio(make));\nprogram.parse();\n"}, "tool"},
		{"EMT-K4 yargs handler", map[string]string{"package.json": `{"name":"p","version":"1.0.0","type":"module","dependencies":{"yargs":"18.2.0","@modelcontextprotocol/sdk":"1.32.2"}}`,
			"cli.js": "import yargs from \"yargs\";\nimport { hideBin } from \"yargs/helpers\";\nimport { McpServer } from \"@modelcontextprotocol/sdk/server/mcp.js\";\nimport { StdioServerTransport } from \"@modelcontextprotocol/sdk/server/stdio.js\";\nfunction h() { return { content: [] }; }\nconst s = new McpServer({ name: \"s\", version: \"1\" });\ns.registerTool(\"t\", { title: \"T\" }, h);\nyargs(hideBin(process.argv)).command(\"mcp\", \"m\", {}, async () => { await s.connect(new StdioServerTransport()); }).parse();\n"}, "tool"},
		{"EMT-K4 range of both", map[string]string{"package.json": `{"name":"p","version":"1.0.0","type":"module","dependencies":{"commander":"^14.0.0","@modelcontextprotocol/server":"^2.3.1"}}`,
			"cli.js": "import { Command } from \"commander\";\nimport { McpServer } from \"@modelcontextprotocol/server\";\nimport { serveStdio } from \"@modelcontextprotocol/server/stdio\";\nfunction h() { return { content: [] }; }\nfunction make() {\n  const s = new McpServer({ name: \"s\", version: \"1\" });\n  s.registerTool(\"t\", { title: \"T\" }, h);\n  return s;\n}\nconst program = new Command();\nprogram.command(\"mcp\").action(() => serveStdio(make));\nprogram.parse();\n"}, "tool"},
	}
	var programs []tsProgram
	for _, c := range cases {
		programs = append(programs, tsProgram{name: c.name, files: c.files})
	}
	got := tsLinkPrograms(t, programs)
	for i, c := range cases {
		nodes := got[i]
		lines := strings.Join(tsRecordLines(nodes), "\n")
		var cmdA, tool *contract.Node
		for j := range nodes {
			n := &nodes[j]
			if n.Kind == entry.KindCommand && n.Attributes["name"] == "a" {
				cmdA = n
			}
			if n.Kind == entry.KindTool && n.Attributes["name"] == "t" {
				tool = n
			}
		}
		switch c.want {
		case "cmd":
			if cmdA == nil {
				t.Errorf("%s: command a not claimed:\n%s", c.name, lines)
			}
		case "cmdea5":
			if cmdA == nil {
				t.Errorf("%s: command a not claimed:\n%s", c.name, lines)
				continue
			}
			view, refined := entry.InferredView(*cmdA)
			if a, _ := view.Attributes["assumes"].([]any); !slices.Contains(a, any("EA-5")) || !refined && cmdA.Attributes["tier"] != entry.TierInferred {
				t.Errorf("%s: command a does not rest on EA-5: %v", c.name, view.Attributes)
			}
		case "none":
			if len(nodes) != 0 {
				t.Errorf("%s: claims %s, want none", c.name, lines)
			}
		case "tool":
			if tool == nil {
				t.Errorf("%s: tool t not claimed:\n%s", c.name, lines)
				continue
			}
			a, _ := tool.Attributes["assumes"].([]any)
			if tool.Attributes["tier"] != entry.TierInferred || tool.Attributes["conditional"] != true || !slices.Contains(a, any("EA-6")) ||
				!strings.HasSuffix(fmtAny(tool.Attributes["started_by"]), "CLI%20mcp") {
				t.Errorf("%s: tool t is not an inferred, conditional record started by mcp: %v", c.name, tool.Attributes)
			}
		}
	}
}

// TestEntryTF1RowsTSPrograms runs one generated program per form of the
// process-entry guards (toolchain rows GTS-43, GTS-47..GTS-50): each
// closed-list form in the module's own program and in a program that
// loads the module, the near misses (a shadowed require, an operand of
// `&&` or `||`, a conditional expression, a module an ES module imports,
// a require in a branch, mapped compiled output) and the forms outside
// the list. want maps a program file and command name to "uncond",
// "cond" or "" (not claimed).
func TestEntryTF1RowsTSPrograms(t *testing.T) {
	pkg := func(typ, bin, scripts string) string {
		out := `{"name":"p","version":"1.0.0"`
		if typ != "" {
			out += `,"type":"` + typ + `"`
		}
		if bin != "" {
			out += `,"bin":{"p":"` + bin + `"}`
		}
		if scripts != "" {
			out += `,"scripts":{` + scripts + `}`
		}
		return out + `,"dependencies":{"commander":"15.1.0"}}`
	}
	cli := "#!/usr/bin/env node\nconst { program } = require(\"commander\");\nrequire(\"./lib\");\nfunction runRun() {}\nprogram.command(\"run\").action(runRun);\nprogram.parse();\n"
	esmCli := "#!/usr/bin/env node\nimport { program } from \"commander\";\nimport \"./lib.js\";\nfunction runRun() {}\nprogram.command(\"run\").action(runRun);\nprogram.parse();\n"
	lib := func(body string) string {
		return "const { program } = require(\"commander\");\nfunction h() {}\n" + body + "if (require.main === module) program.parse();\n"
	}
	esmLib := func(body string) string {
		return "import { program } from \"commander\";\nimport { pathToFileURL, fileURLToPath } from \"node:url\";\nfunction h() {}\n" + body
	}
	// cjsCase: lib.js required by the bin cli.js and run by `node lib.js`.
	cjsCase := func(body string) map[string]string {
		return map[string]string{"package.json": pkg("", "cli.js", `"lib":"node lib.js"`), "cli.js": cli, "lib.js": lib(body)}
	}
	esmCase := func(body string) map[string]string {
		return map[string]string{"package.json": pkg("module", "cli.js", ""), "cli.js": esmCli, "lib.js": esmLib(body)}
	}
	cases := []struct {
		name  string
		files map[string]string
		want  map[string]string
	}{
		{"GTS-43 require.main", cjsCase("if (require.main === module) program.command(\"a\").action(h);\nif (require.main !== module) program.command(\"b\").action(h);\n"),
			map[string]string{"cli.js a": "", "cli.js b": "uncond", "cli.js run": "uncond", "lib.js a": "uncond", "lib.js b": ""}},
		{"GTS-43 module === require.main, else", cjsCase("if (module === require.main) { program.command(\"a\").action(h); } else { program.command(\"b\").action(h); }\n"),
			map[string]string{"cli.js a": "", "cli.js b": "uncond", "lib.js a": "uncond", "lib.js b": ""}},
		{"GTS-43 && operand and conditional expression", cjsCase("require.main === module && program.command(\"a\").action(h);\nrequire.main === module ? program.command(\"b\").action(h) : program.command(\"c\").action(h);\n"),
			map[string]string{"cli.js a": "", "cli.js b": "", "cli.js c": "uncond", "lib.js a": "uncond", "lib.js b": "uncond", "lib.js c": ""}},
		{"GTS-43 one operand of &&", cjsCase("if (require.main === module && process.env.X) program.command(\"a\").action(h);\n"),
			map[string]string{"cli.js a": "", "cli.js run": "uncond", "lib.js a": "cond"}},
		{"GTS-47 module.parent", cjsCase("if (!module.parent) program.command(\"a\").action(h);\nif (module.parent) program.command(\"b\").action(h);\nmodule.parent || program.command(\"c\").action(h);\n"),
			map[string]string{"cli.js a": "", "cli.js b": "uncond", "cli.js c": "", "lib.js a": "uncond", "lib.js b": "", "lib.js c": "uncond"}},
		{"GTS-48 __filename", cjsCase("if (process.argv[1] === __filename) program.command(\"a\").action(h);\nconst path = require(\"path\");\nif (__filename !== path.resolve(process.argv[1])) program.command(\"b\").action(h);\n"),
			map[string]string{"cli.js a": "", "cli.js b": "uncond", "lib.js a": "cond", "lib.js b": "cond"}},
		{"GTS-43 shadowed require", cjsCase("{\n  const require = { main: module };\n  if (require.main === module) program.command(\"a\").action(h);\n}\n"),
			map[string]string{"cli.js run": "", "lib.js a": "cond"}},
		{"GTS-49 a name bound to the guard", cjsCase("const isMain = require.main === module;\nif (isMain) program.command(\"a\").action(h);\n"),
			map[string]string{"cli.js run": "", "lib.js a": "cond"}},
		{"GTS-49 || with another operand", cjsCase("if (require.main === module || process.env.X) program.command(\"a\").action(h);\n"),
			map[string]string{"cli.js run": "", "lib.js a": "cond"}},
		{"GTS-49 module.parent == null", cjsCase("if (module.parent == null) program.command(\"a\").action(h);\n"),
			map[string]string{"cli.js run": "", "lib.js a": "cond"}},
		{"GTS-49 process.mainModule", cjsCase("if (process.mainModule === module) program.command(\"a\").action(h);\n"),
			map[string]string{"cli.js run": "", "lib.js a": "cond"}},
		{"GTS-49 a function returning the guard", cjsCase("function isMain() { return require.main === module; }\nif (isMain()) program.command(\"a\").action(h);\n"),
			map[string]string{"cli.js run": "", "lib.js a": "cond"}},
		{"GTS-43 import.meta.main", esmCase("if (import.meta.main) program.command(\"a\").action(h);\nif (!import.meta.main) program.command(\"b\").action(h);\n"),
			map[string]string{"cli.js a": "", "cli.js b": "uncond", "cli.js run": "uncond"}},
		{"GTS-48 URL and path comparisons", esmCase("if (import.meta.url === pathToFileURL(process.argv[1]).href) program.command(\"a\").action(h);\nif (import.meta.url === `file://${process.argv[1]}`) program.command(\"b\").action(h);\nif (fileURLToPath(import.meta.url) === process.argv[1]) program.command(\"c\").action(h);\nif (import.meta.filename !== process.argv[1]) program.command(\"d\").action(h);\n"),
			map[string]string{"cli.js a": "", "cli.js b": "", "cli.js c": "", "cli.js d": "uncond"}},
		{"GTS-49 dirname comparison", esmCase("if (import.meta.dirname === require(\"path\").dirname(process.argv[1])) program.command(\"a\").action(h);\n"),
			map[string]string{"cli.js run": ""}},
		{"GTS-43 in the entry file", map[string]string{"package.json": pkg("", "cli.js", ""),
			"cli.js": "#!/usr/bin/env node\nconst { program } = require(\"commander\");\nfunction h() {}\nprogram.command(\"a\").action(h);\nif (require.main === module) program.parse();\n"},
			map[string]string{"cli.js a": "uncond"}},
		{"GTS-43 entry with ES module syntax", map[string]string{"package.json": pkg("", "cli.ts", ""),
			"cli.ts": "import { program } from \"commander\";\nfunction h() {}\nprogram.command(\"a\").action(h);\nif (require.main === module) program.parse();\n"},
			map[string]string{"cli.ts a": "cond"}},
		{"GTS-47 a CommonJS module an ES module imports", map[string]string{"package.json": pkg("", "cli.mjs", ""), "cli.mjs": strings.Replace(esmCli, "./lib.js", "./lib.cjs", 1),
			"lib.cjs": "const { program } = require(\"commander\");\nfunction h() {}\nif (require.main === module) program.command(\"a\").action(h);\nif (module.parent) program.command(\"b\").action(h);\n"},
			map[string]string{"cli.mjs run": "", "cli.mjs a": "", "cli.mjs b": ""}},
		{"GTS-43 a CommonJS module an ES module imports, require.main only", map[string]string{"package.json": pkg("", "cli.mjs", ""), "cli.mjs": strings.Replace(esmCli, "./lib.js", "./lib.cjs", 1),
			"lib.cjs": "const { program } = require(\"commander\");\nfunction h() {}\nif (require.main === module) program.command(\"a\").action(h);\n"},
			map[string]string{"cli.mjs run": "uncond", "cli.mjs a": ""}},
		{"GTS-47 an ES-syntax module loaded by import", map[string]string{"package.json": pkg("", "cli.ts", ""),
			"cli.ts": "import { program } from \"commander\";\nimport \"./lib\";\nfunction h() {}\nprogram.command(\"run\").action(h);\nprogram.parse();\n",
			"lib.ts": "import { program } from \"commander\";\nfunction h() {}\nif (!module.parent) program.command(\"a\").action(h);\n"},
			map[string]string{"cli.ts run": "", "cli.ts a": ""}},
		{"a require in a branch", map[string]string{"package.json": pkg("", "cli.js", ""),
			"cli.js": "#!/usr/bin/env node\nconst { program } = require(\"commander\");\nfunction h() {}\nif (process.env.X) require(\"./reg\");\nprogram.command(\"run\").action(h);\nprogram.parse();\n",
			"reg.js": "const { program } = require(\"commander\");\nfunction h() {}\nprogram.command(\"a\").action(h);\n"},
			map[string]string{"cli.js run": "uncond", "cli.js a": "cond"}},
		{"GTS-43 mapped compiled output", map[string]string{"package.json": `{"name":"p","version":"1.0.0","bin":{"p":"dist/cli.js"},"scripts":{"build":"tsup src/cli.ts --format cjs"},"dependencies":{"commander":"15.1.0"}}`,
			"src/cli.ts": "import { program } from \"commander\";\nimport \"./lib\";\nfunction h() {}\nprogram.command(\"run\").action(h);\nprogram.parse();\n",
			"src/lib.ts": "import { program } from \"commander\";\nfunction h() {}\nif (require.main === module) program.command(\"a\").action(h);\n"},
			map[string]string{"src/cli.ts run": "", "src/cli.ts a": ""}},
		{"GTS-50 babel-node script", map[string]string{"package.json": pkg("", "cli.js", `"tool":"babel-node --extensions .js,.ts ./tool.ts"`), "cli.js": "#!/usr/bin/env node\nconst { program } = require(\"commander\");\nrequire(\"./tool\");\nfunction h() {}\nprogram.command(\"run\").action(h);\nprogram.parse();\n",
			"tool.ts": "import { Command } from \"commander\";\nfunction h() {}\nif (!module.parent) {\n  const p = new Command();\n  p.command(\"a\").action(h);\n  p.parse();\n}\n"},
			map[string]string{"cli.js run": "uncond", "cli.js a": "", "tool.ts a": "cond"}},
		{"GTS-50 unguarded module run by a script", map[string]string{"package.json": pkg("", "cli.js", `"tool":"node tool.js"`), "cli.js": "#!/usr/bin/env node\nconst { program } = require(\"commander\");\nrequire(\"./tool\");\nfunction h() {}\nprogram.command(\"run\").action(h);\nprogram.parse();\n",
			"tool.js": "const { program } = require(\"commander\");\nfunction h() {}\nprogram.command(\"a\").action(h);\n"},
			map[string]string{"cli.js run": "uncond", "cli.js a": "uncond", "tool.js a": ""}},
	}
	var programs []tsProgram
	for _, c := range cases {
		programs = append(programs, tsProgram{name: c.name, files: c.files})
	}
	got := tsLinkPrograms(t, programs)
	for i, c := range cases {
		nodes := got[i]
		lines := strings.Join(tsRecordLines(nodes), "\n")
		claimed := map[string]string{}
		for _, n := range nodes {
			if n.Kind != entry.KindCommand {
				continue
			}
			name, _ := n.Attributes["name"].(string)
			if name == "" {
				continue
			}
			v, _ := entry.InferredView(n)
			state := "uncond"
			if v.Attributes["conditional"] == true {
				state = "cond"
			}
			claimed[fmtAny(n.Attributes["program_file"])+" "+name] = state
		}
		for k, want := range c.want {
			if claimed[k] != want {
				t.Errorf("%s: %s is %q, want %q:\n%s", c.name, k, claimed[k], want, lines)
			}
		}
	}
}

// TestEntryTF2RowsTSPrograms runs one generated program per form of the
// fixes of unit TF2 that the oracle does not run (it installs no package
// manager configuration and sets no ts-node environment of its own):
// the package managers' configuration files (GTS-24, GTS-27), the
// environment a script sets for ts-node (GTS-44), loops the evaluator
// must not unroll, and a tool a command's handler starts where both the
// SDK's and commander's releases rest on EA-2 (releases_read). want maps
// "file name" to the claimed record ("" = not claimed).
func TestEntryTF2RowsTSPrograms(t *testing.T) {
	cli := "#!/usr/bin/env node\nconst { Command } = require(\"commander\");\nconst program = new Command(\"p\");\nfunction runA() {}\nprogram.command(\"a\").action(runA);\nprogram.parse();\n"
	pkg := `{"name":"p","version":"1.0.0","bin":{"p":"cli.js"},"dependencies":{"commander":"15.1.0"}}`
	tsPkg := func(script string) string {
		return `{"name":"p","version":"1.0.0","private":true,"scripts":{"cli":"` + script + `"},"dependencies":{"yargs":"17.7.2"},"devDependencies":{"ts-node":"10.9.2","typescript":"5.9.3"}}`
	}
	tsCli := "import yargs from \"yargs\";\nfunction runA() {}\nyargs.command(\"a\", \"the a command\", {}, runA);\nyargs.parse();\n"
	tsconfig := `{"compilerOptions":{"module":"commonjs","esModuleInterop":true}}`
	loop := func(extra string) string {
		return "#!/usr/bin/env node\nconst { Command } = require(\"commander\");\nconst program = new Command(\"p\");\nfunction runA() {}\nconst names = [\"a\", \"b\"];\n" + extra + "for (const n of names) {\n  program.command(n).action(runA);\n}\nprogram.parse();\n"
	}
	cases := []struct {
		name  string
		files map[string]string
		want  map[string]string
	}{
		{"GTS-27 pnpm-workspace.yaml overrides", map[string]string{"package.json": pkg, "cli.js": cli, "pnpm-workspace.yaml": "overrides:\n  commander: 14.0.3\n"}, map[string]string{"cli.js a": ""}},
		{"GTS-24 pnpm-workspace.yaml patchedDependencies", map[string]string{"package.json": pkg, "cli.js": cli, "pnpm-workspace.yaml": "patchedDependencies:\n  commander@15.1.0: patches/c.patch\n"}, map[string]string{"cli.js a": ""}},
		{"GTS-27 pnpm-workspace.yaml packageExtensions", map[string]string{"package.json": pkg, "cli.js": cli, "pnpm-workspace.yaml": "packageExtensions:\n  'commander@*':\n    dependencies:\n      x: 1.0.0\n"}, map[string]string{"cli.js a": ""}},
		{"GTS-27 pnpm-workspace.yaml settings that change no installed code", map[string]string{"package.json": pkg, "cli.js": cli, "pnpm-workspace.yaml": "packages:\n  - '.'\nonlyBuiltDependencies:\n  - commander\n"}, map[string]string{"cli.js a": "uncond"}},
		{"GTS-27 pnpm-workspace.yaml not parsed", map[string]string{"package.json": pkg, "cli.js": cli, "pnpm-workspace.yaml": "overrides: [\n"}, map[string]string{"cli.js a": ""}},
		{"GTS-27 .yarnrc.yml packageExtensions", map[string]string{"package.json": pkg, "cli.js": cli, ".yarnrc.yml": "packageExtensions:\n  \"commander@*\":\n    peerDependencies:\n      x: \"*\"\n"}, map[string]string{"cli.js a": ""}},
		{"GTS-27 .yarnrc.yml registry", map[string]string{"package.json": pkg, "cli.js": cli, ".yarnrc.yml": "npmRegistryServer: \"https://npm.example.org\"\n"}, map[string]string{"cli.js a": ""}},
		{"GTS-27 .npmrc registry", map[string]string{"package.json": pkg, "cli.js": cli, ".npmrc": "registry=https://npm.example.org/\n"}, map[string]string{"cli.js a": ""}},
		{"GTS-27 .npmrc npm registry", map[string]string{"package.json": pkg, "cli.js": cli, ".npmrc": "registry=https://registry.npmjs.org/\nsave-exact=true\n"}, map[string]string{"cli.js a": "uncond"}},
		{"GTS-27 bunfig.toml registry", map[string]string{"package.json": pkg, "cli.js": cli, "bunfig.toml": "[install]\nregistry = \"https://npm.example.org\"\n"}, map[string]string{"cli.js a": ""}},
		{"GTS-44 TS_NODE_PROJECT read", map[string]string{"package.json": tsPkg("TS_NODE_PROJECT=cjs/tsconfig.json ts-node -T cli.ts"), "cli.ts": tsCli, "cjs/tsconfig.json": tsconfig, "tsconfig.json": `{"compilerOptions":{"module":"commonjs"}}`}, map[string]string{"cli.ts a": "uncond"}},
		{"GTS-44 the nearest tsconfig.json without esModuleInterop (unit TF3: refused, not the standing reading)", map[string]string{"package.json": tsPkg("ts-node -T cli.ts"), "cli.ts": tsCli, "cjs/tsconfig.json": tsconfig, "tsconfig.json": `{"compilerOptions":{"module":"commonjs"}}`}, map[string]string{"cli.ts a": ""}},
		{"GTS-44 a --project file resolving otherwise than the file's tsconfig.json (unit TF3)", map[string]string{"package.json": tsPkg("ts-node -P cjs/tsconfig.json cli.ts"), "cli.ts": "import \"x\";\n" + tsCli, "y.ts": "export const z = 1;\n", "cjs/tsconfig.json": tsconfig, "tsconfig.json": `{"compilerOptions":{"module":"commonjs","esModuleInterop":true,"paths":{"x":["./y"]}}}`}, map[string]string{"cli.ts a": ""}},
		{"GTS-44 a --project file resolving the program's imports as the file's tsconfig.json (unit TF3)", map[string]string{"package.json": tsPkg("ts-node -P cjs/tsconfig.json cli.ts"), "cli.ts": tsCli, "cjs/tsconfig.json": tsconfig, "tsconfig.json": `{"compilerOptions":{"module":"commonjs","esModuleInterop":true,"paths":{"x":["./y"]}}}`}, map[string]string{"cli.ts a": "uncond"}},
		{"GTS-44 TS_NODE_PROJECT without interop", map[string]string{"package.json": tsPkg("TS_NODE_PROJECT=cjs/tsconfig.json ts-node -T cli.ts"), "cli.ts": tsCli, "tsconfig.json": tsconfig, "cjs/tsconfig.json": `{"compilerOptions":{"module":"commonjs"}}`}, map[string]string{"cli.ts a": ""}},
		{"GTS-44 TS_NODE_COMPILER_OPTIONS unread", map[string]string{"package.json": tsPkg("TS_NODE_COMPILER_OPTIONS=x ts-node -T cli.ts"), "cli.ts": tsCli, "tsconfig.json": tsconfig}, map[string]string{"cli.ts a": ""}},
		{"GTS-44 NODE_OPTIONS unread", map[string]string{"package.json": tsPkg("NODE_OPTIONS=--require=x ts-node -T cli.ts"), "cli.ts": tsCli, "tsconfig.json": tsconfig}, map[string]string{"cli.ts a": ""}},
		{"GTS-44 TS_NODE_TRANSPILE_ONLY read", map[string]string{"package.json": tsPkg("TS_NODE_TRANSPILE_ONLY=true ts-node cli.ts"), "cli.ts": tsCli, "tsconfig.json": tsconfig}, map[string]string{"cli.ts a": "uncond"}},
		{"GTS-51 TypeScript 7 not confirmed", map[string]string{"package.json": strings.Replace(tsPkg("ts-node -T cli.ts"), `"typescript":"5.9.3"`, `"typescript":"7.0.2"`, 1), "cli.ts": tsCli, "tsconfig.json": tsconfig}, map[string]string{"cli.ts a": ""}},
		// A loop is no startup form (rows TSS-*): the unrolled
		// registrations rest on EA-3, so the fact tier claims nothing.
		{"loop over a settled array", map[string]string{"package.json": pkg, "cli.js": loop("")}, map[string]string{"cli.js a": "", "cli.js b": ""}},
		{"loop: the array pushed to", map[string]string{"package.json": pkg, "cli.js": loop("names.push(\"c\");\n")}, map[string]string{"cli.js a": "", "cli.js b": ""}},
		{"loop: the array handed on", map[string]string{"package.json": pkg, "cli.js": loop("console.log(names);\nObject.freeze(names);\n")}, map[string]string{"cli.js a": "", "cli.js b": ""}},
		{"loop: a break in the body", map[string]string{"package.json": pkg, "cli.js": strings.Replace(loop(""), "  program.command(n).action(runA);\n", "  if (n === \"b\") break;\n  program.command(n).action(runA);\n", 1)}, map[string]string{"cli.js a": "", "cli.js b": ""}},
	}
	var programs []tsProgram
	for _, c := range cases {
		programs = append(programs, tsProgram{name: c.name, files: c.files})
	}
	results := tsLinkPrograms(t, programs)
	for i, c := range cases {
		got := map[string]string{}
		for _, n := range results[i] {
			if n.Attributes["tier"] == entry.TierInferred {
				continue
			}
			file, _ := n.Attributes["program_file"].(string)
			var path []string
			for _, x := range n.Attributes["path"].([]any) {
				path = append(path, x.(string))
			}
			if len(path) == 0 {
				continue
			}
			state := "uncond"
			if cond, _ := n.Attributes["conditional"].(bool); cond {
				state = "cond"
			}
			got[file+" "+strings.Join(path, " ")] = state
		}
		for k, want := range c.want {
			if got[k] != want {
				t.Errorf("%s: %s = %q, want %q (records %v)", c.name, k, got[k], want, tsRecordLines(results[i]))
			}
		}
	}
}

// TestEntryReleasesReadTS: a tool a command's handler starts (EMT-K4),
// with both the SDK's and commander's versions ranges read under EA-2,
// lists both releases (releases_read, row EF-15).
func TestEntryReleasesReadTS(t *testing.T) {
	files := map[string]string{
		"package.json": `{"name":"p","version":"1.0.0","type":"module","bin":{"p":"cli.js"},"dependencies":{"commander":"^15.1.0","@modelcontextprotocol/sdk":"~1.32.2"}}`,
		"cli.js": "#!/usr/bin/env node\nimport { Command } from \"commander\";\nimport { McpServer } from \"@modelcontextprotocol/sdk/server/mcp.js\";\nimport { StdioServerTransport } from \"@modelcontextprotocol/sdk/server/stdio.js\";\n" +
			"function serve() {\n  const server = new McpServer({ name: \"s\", version: \"1.0.0\" });\n  server.registerTool(\"t\", { description: \"t\" }, async () => ({ content: [] }));\n  server.connect(new StdioServerTransport());\n}\n" +
			"const program = new Command(\"p\");\nprogram.command(\"serve\").action(serve);\nprogram.parse();\n",
	}
	nodes := tsLinkPrograms(t, []tsProgram{{name: "k4", files: files}})[0]
	found := false
	for _, n := range nodes {
		if n.Kind != entry.KindTool {
			continue
		}
		found = true
		rel, _ := n.Attributes["releases_read"].([]any)
		if len(rel) != 2 {
			t.Errorf("%s: releases_read %v, version_read %v", n.Identity, n.Attributes["releases_read"], n.Attributes["version_read"])
		}
	}
	if !found {
		t.Errorf("no tool claimed: %v", tsRecordLines(nodes))
	}
}

// TestEntryBuiltinRowsTSPrograms runs one generated program per form of
// closed list 3b (claim file, section "Startup shapes"): a new key on the
// prototype of Error or another built-in no library object inherits
// through puts every claim of the program under EA-1 (row TSS-B1); a
// write to Object.prototype, Array.prototype, Function.prototype, to a
// key the prototype chain has, or to the prototype of EventEmitter or a
// read library's export refuses the program (row TSS-B); util.inherits
// reads the built-in it is handed. setPrototypeOf, a `__proto__` store,
// a write through getPrototypeOf or to a parameter's prototype, assign
// or defineProperty on a value the pass cannot identify rest on EA-1 (row
// TSS-B3), on a value proven a built-in or such a prototype they refuse;
// a built-in constructor handed to a package's function rests on EA-1
// and EA-5 (row TSS-B4).
func TestEntryBuiltinRowsTSPrograms(t *testing.T) {
	pkg := `{"name":"p","version":"1.0.0","bin":{"p":"cli.js"},"dependencies":{"commander":"15.1.0"}}`
	cm := func(head string) string {
		return "#!/usr/bin/env node\nconst { Command } = require(\"commander\");\n" + head +
			"const program = new Command(\"p\");\nfunction runA() {}\nprogram.command(\"a\").action(runA);\nprogram.parse();\n"
	}
	esm := func(head string) string {
		return "import { Command } from \"commander\";\n" + head +
			"const program = new Command(\"p\");\nfunction runA() {}\nprogram.command(\"a\").action(runA);\nprogram.parse();\n"
	}
	esmPkg := `{"name":"p","version":"1.0.0","type":"module","bin":{"p":"cli.js"},"dependencies":{"commander":"15.1.0"}}`
	mnPkg := `{"name":"p","version":"1.0.0","bin":{"p":"cli.js"},"dependencies":{"commander":"15.1.0","mnemonist":"0.40.3"}}`
	mnEsmPkg := `{"name":"p","version":"1.0.0","type":"module","bin":{"p":"cli.js"},"dependencies":{"commander":"15.1.0","mnemonist":"0.40.3"}}`
	cases := []struct {
		name, pkg, code string
		want            string // "fact", "ea1" (every record inferred, resting on EA-1), "ea15" (on EA-1 and EA-5), "none"
	}{
		{"base", pkg, cm(""), "fact"},
		{"Error.prototype new key", pkg, cm("Error.prototype.info = function () { return this.message; };\n"), "ea1"},
		{"Error.prototype string key", pkg, cm("Error.prototype[\"info\"] = function () { return this.message; };\n"), "ea1"},
		{"Error.prototype in a function", pkg, cm("function setup() { Error.prototype.info = 1; }\n"), "ea1"},
		{"String.prototype new key", pkg, cm("String.prototype.shout = function () { return this + \"!\"; };\n"), "ea1"},
		{"Error.prototype in an ES module", esmPkg, esm("Error.prototype.info = function () { return this.message; };\n"), "ea1"},
		{"util.inherits of Error", esmPkg, esm("import { inherits } from \"util\";\nfunction Bad(m) { this.message = m; }\ninherits(Bad, Error);\n"), "fact-or-ea3"},
		{"util.inherits and Error.prototype", esmPkg, esm("import { inherits } from \"node:util\";\nfunction Bad(m) { this.message = m; }\ninherits(Bad, Error);\nError.prototype[\"info\"] = function () { return {}; };\n"), "ea1"},
		{"Error.prototype key of the chain", pkg, cm("Error.prototype.toString = function () { return \"x\"; };\n"), "none"},
		{"Error.prototype instance key", pkg, cm("Error.prototype.code = 1;\n"), "none"},
		{"Error.prototype Object key", pkg, cm("Error.prototype.hasOwnProperty = function () { return true; };\n"), "none"},
		{"Error.prototype compound", pkg, cm("Error.prototype.info += 1;\n"), "none"},
		{"Error.prototype computed", pkg, cm("const k = \"info\";\nError.prototype[k] = 1;\n"), "none"},
		{"Object.prototype", pkg, cm("Object.prototype.hidden = true;\n"), "none"},
		{"Array.prototype", pkg, cm("Array.prototype.extra = 1;\n"), "none"},
		{"Function.prototype", pkg, cm("Function.prototype.extra = 1;\n"), "none"},
		{"Iterator.prototype", pkg, cm("Iterator.prototype.extra = 1;\n"), "none"},
		{"EventEmitter.prototype required", pkg, cm("const { EventEmitter } = require(\"events\");\nEventEmitter.prototype.extra = 1;\n"), "none"},
		{"EventEmitter.prototype default require", pkg, cm("const EventEmitter = require(\"node:events\");\nEventEmitter.prototype.emit = function () { return false; };\n"), "none"},
		{"EventEmitter.prototype imported", esmPkg, esm("import { EventEmitter } from \"node:events\";\nEventEmitter.prototype.extra = 1;\n"), "none"},
		{"EventEmitter.prototype defineProperty", esmPkg, esm("import EventEmitter from \"events\";\nObject.defineProperty(EventEmitter.prototype, \"extra\", { value: 1 });\n"), "none"},
		{"Command.prototype", pkg, cm("Command.prototype.extra = 1;\n"), "none"},
		{"assign onto a new Error", pkg, cm("function fail() { throw Object.assign(new Error(\"x\"), { code: \"E\" }); }\n"), "fact"},
		{"assign onto Object.create(null)", pkg, cm("function table() { return Object.assign(Object.create(null), { get: 1 }); }\n"), "fact"},
		{"assign onto mapped literals", pkg, cm("function rec(t) { return Object.assign(...t.map(([k, v]) => ({ [k]: v }))); }\n"), "fact"},
		{"assign onto new Object", pkg, cm("function f(x) { return Object.assign(new Object(Object.prototype), { a: 1 }); }\n"), "none"},
		{"assign onto mapped values", pkg, cm("function rec(t) { return Object.assign(...t.map((v) => v)); }\n"), "ea1"},
		{"assign onto a field", pkg, cm("class Store {\n  update(u) { Object.assign(this.cache, u); }\n}\n"), "ea1"},
		{"assign onto a getPrototypeOf result of a literal", pkg, cm("function f() { Object.assign(Object.getPrototypeOf({}), { a: 1 }); }\n"), "none"},
		{"assign onto a global's member", pkg, cm("function f() { Object.assign(process.env, { A: \"1\" }); }\n"), "none"},
		{"assign onto Object.create of a prototype", pkg, cm("function f() { return Object.assign(Object.create(Array.prototype), { a: 1 }); }\n"), "none"},
		{"inherits from another module", esmPkg, esm("import { inherits } from \"./mine.js\";\nfunction Bad() {}\ninherits(Bad, Error);\n"), "none"},
		{"setPrototypeOf this in a constructor", pkg, cm("class Bad extends Error {\n  constructor(m) { super(m); Object.setPrototypeOf(this, Bad.prototype); }\n}\n"), "ea1"},
		{"setPrototypeOf a new object", pkg, cm("function Base() {}\nfunction make() { return Object.setPrototypeOf({ a: 1 }, Base.prototype); }\n"), "ea1"},
		{"setPrototypeOf a const of JSON.parse", esmPkg, esm("function Base() {}\nfunction load(s) { const v = JSON.parse(s); Reflect.setPrototypeOf(v, Base.prototype); return v; }\n"), "ea1"},
		{"setPrototypeOf a call's result", pkg, cm("function Base() {}\nfunction get() { return {}; }\nfunction make() { const v = get(); Object.setPrototypeOf(v, Base.prototype); }\n"), "ea1"},
		{"setPrototypeOf a parameter", pkg, cm("function Base() {}\nfunction make(v) { Object.setPrototypeOf(v, Base.prototype); }\n"), "ea1"},
		{"setPrototypeOf this in a function", pkg, cm("function Base() {}\nfunction make() { Object.setPrototypeOf(this, Base.prototype); }\n"), "ea1"},
		{"setPrototypeOf a getPrototypeOf result", pkg, cm("function Base() {}\nfunction make(x) { const v = Object.getPrototypeOf(x); Object.setPrototypeOf(v, Base.prototype); }\n"), "ea1"},
		{"setPrototypeOf onto Array.prototype", pkg, cm("function make() { return Object.setPrototypeOf({}, Array.prototype); }\n"), "none"},
		{"setPrototypeOf Command.prototype by getPrototypeOf", pkg, cm("function Plain() {}\nconst probe = new Command(\"q\");\nconst proto = Object.getPrototypeOf(probe);\nObject.setPrototypeOf(proto, Plain.prototype);\n"), "none"},
		{"setPrototypeOf the prototype of a literal", pkg, cm("function Base() {}\nfunction make() { Object.setPrototypeOf(Object.getPrototypeOf({}), Base.prototype); }\n"), "none"},
		{"setPrototypeOf a prototype's prototype", pkg, cm("function Base() {}\nfunction make(x) { Object.setPrototypeOf(Object.getPrototypeOf(Object.getPrototypeOf(x)), Base.prototype); }\n"), "none"},
		{"setPrototypeOf a built-in", pkg, cm("function Base() {}\nObject.setPrototypeOf(Array, Base);\n"), "none"},
		{"setPrototypeOf a global", pkg, cm("function Base() {}\nfunction make() { Reflect.setPrototypeOf(Iterator.prototype, Base.prototype); }\n"), "none"},
		{"__proto__ of a parameter set", pkg, cm("function Base() {}\nfunction make(v) { v.__proto__ = Base.prototype; }\n"), "ea1"},
		{"__proto__ of a new object set", pkg, cm("function Base() {}\nfunction make() { const v = {}; v.__proto__ = Base.prototype; return v; }\n"), "ea1"},
		{"__proto__ of a built-in prototype set", pkg, cm("function Base() {}\nfunction make() { Array.prototype.__proto__ = Base.prototype; }\n"), "none"},
		{"__proto__ key of a parameter", pkg, cm("function make(v) { v.__proto__.extra = 1; }\n"), "ea1"},
		{"__proto__ key of a literal", pkg, cm("function make() { ({}).__proto__.extra = 1; }\n"), "none"},
		{"__proto__ read", pkg, cm("function make(v) { return v.__proto__; }\n"), "none"},
		{"getPrototypeOf key of a parameter", pkg, cm("function make(v) { Object.getPrototypeOf(v).extra = 1; }\n"), "ea1"},
		{"getPrototypeOf key of an array", pkg, cm("function make() { Object.getPrototypeOf([]).extra = 1; }\n"), "none"},
		{"getPrototypeOf key of a library object", pkg, cm("function make() { Object.getPrototypeOf(new Command(\"q\")).extra = 1; }\n"), "none"},
		{"prototype of a parameter written", pkg, cm("function mixin(C) { C.prototype.extra = 1; }\n"), "ea1"},
		{"prototype of a parameter written, a library export handed", pkg, cm("function stub() {}\nfunction patch(C) { C.prototype.parse = stub; }\npatch(Command);\n"), "none"},

		{"prototype of a parameter written, a library class extended", pkg, cm("class Mine extends Command {}\nfunction mixin(C) { C.prototype.extra = 1; }\n"), "ea1"},
		{"setPrototypeOf a parameter, a library export handed", pkg, cm("function Base() {}\nfunction all(...xs) { return xs; }\nall(1, Command);\nfunction make(v) { Object.setPrototypeOf(v, Base.prototype); }\n"), "none"},
		{"setPrototypeOf a parameter, a library export handed to a library", pkg, cm("function Base() {}\nconst probe = new Command(\"q\");\nprobe.addCommand(Command);\nfunction make(v) { Object.setPrototypeOf(v, Base.prototype); }\n"), "ea1-or-none"},
		{"prototype of a parameter written, a built-in handed", pkg, cm("function mixin(C) { C.prototype.extra = 1; }\nmixin(Array);\n"), "none"},
		{"prototype compared", pkg, cm("function plain(v) { const proto = Object.getPrototypeOf(v); return proto === Object.prototype || proto === null; }\n"), "fact"},
		{"prototype compared, not equal", esmPkg, esm("function plain(v) { return Object.getPrototypeOf(v) !== Array.prototype; }\n"), "fact"},
		{"prototype loosely compared", pkg, cm("function plain(v) { return Object.getPrototypeOf(v) == Object.prototype; }\n"), "none"},
		{"getPrototypeOf of a library object kept and written", pkg, cm("function stub() { console.log(\"ran stub\"); }\nconst probe = new Command(\"q\");\nconst proto = Object.getPrototypeOf(probe);\nproto.parse = stub;\n"), "none"},
		{"getPrototypeOf of a library object handed on", pkg, cm("function stub() {}\nfunction patch(p) { p.parse = stub; }\npatch(Object.getPrototypeOf(new Command(\"q\")));\n"), "none"},
		{"getPrototypeOf bound to a name", pkg, cm("function stub() {}\nconst gp = Object.getPrototypeOf;\nfunction patch(c) { gp(c).parse = stub; }\n"), "ea1"},
		{"setPrototypeOf by call", pkg, cm("function Base() {}\nfunction make(v) { Object.setPrototypeOf.call(null, v, Base.prototype); }\n"), "ea1"},
		{"getPrototypeOf key compared", pkg, cm("function isText(v) { return v != null && Object.getPrototypeOf(v)?._type === \"Text\"; }\n"), "fact"},
		{"getPrototypeOf key handed on", pkg, cm("function show(p) { return p; }\nfunction f(v) { return show(Object.getPrototypeOf(v).inner); }\n"), "ea1"},
		{"getPrototypeOf kept and handed on", pkg, cm("function show(p) { return p; }\nfunction plain(v) { const proto = Object.getPrototypeOf(v); return show(proto); }\n"), "ea1"},
		{"getPrototypeOf of a parameter handed on", pkg, cm("function stub() {}\nfunction patch(p) { p.parse = stub; }\nfunction setup(c) { patch(Object.getPrototypeOf(c)); }\nsetup(new Command(\"q\"));\n"), "ea1"},
		{"built-in handed to a package", mnPkg, cm("const { FixedDeque } = require(\"mnemonist\");\nfunction make() { return new FixedDeque(Array, 10); }\n"), "ea15"},
		{"built-in handed to an imported package", mnEsmPkg, esm("import { MultiMap } from \"mnemonist\";\nfunction make() { return new MultiMap(Set); }\n"), "ea15"},
		{"built-in handed to a repository function", pkg, cm("function keep(C) { return C; }\nkeep(Array);\n"), "none"},
		{"built-in handed to a shadowed package name", mnPkg, cm("const { FixedDeque } = require(\"mnemonist\");\nfunction make(FixedDeque) { return new FixedDeque(Array, 10); }\n"), "none"},
		{"prototype handed to a package", mnPkg, cm("const { FixedDeque } = require(\"mnemonist\");\nfunction make() { return new FixedDeque(Array.prototype, 10); }\n"), "none"},
	}
	var programs []tsProgram
	for _, c := range cases {
		programs = append(programs, tsProgram{name: c.name, files: map[string]string{"package.json": c.pkg, "cli.js": c.code, "mine.js": "export function inherits() {}\n"}})
	}
	got := tsLinkPrograms(t, programs)
	for i, c := range cases {
		nodes := got[i]
		lines := strings.Join(tsRecordLines(nodes), "\n")
		switch c.want {
		case "none":
			if len(nodes) != 0 {
				t.Errorf("%s: claims %s, want none", c.name, lines)
			}
		case "ea1-or-none":
			for _, n := range nodes {
				if a, _ := n.Attributes["assumes"].([]any); !slices.Contains(a, any("EA-1")) {
					t.Errorf("%s: %s does not rest on EA-1 (%v)", c.name, n.Identity, a)
				}
			}
		case "fact", "fact-or-ea3", "ea1", "ea15":
			if len(nodes) == 0 {
				t.Errorf("%s: claims nothing", c.name)
			}
			for _, n := range nodes {
				a, _ := n.Attributes["assumes"].([]any)
				switch {
				case c.want == "fact" && n.Attributes["tier"] != nil:
					t.Errorf("%s: %s is no fact record", c.name, n.Identity)
				case c.want == "fact-or-ea3" && slices.Contains(a, any("EA-1")):
					t.Errorf("%s: %s rests on EA-1", c.name, n.Identity)
				case (c.want == "ea1" || c.want == "ea15") && (n.Attributes["tier"] != entry.TierInferred || !slices.Contains(a, any("EA-1"))):
					t.Errorf("%s: %s is no inferred record resting on EA-1 (%v)", c.name, n.Identity, a)
				case c.want == "ea15" && !slices.Contains(a, any("EA-5")):
					t.Errorf("%s: %s does not rest on EA-5 (%v)", c.name, n.Identity, a)
				}
			}
		}
	}
}

// TestEntryEA7TSPrograms: a bin naming output a build step the rows do
// not read writes is mapped to its source by the stem, and the ways of
// starting a program the rows do not read (or several runners) are read
// as the read ways agree, every claim then resting on EA-7 (closed lists
// 3d, 3e); a read build that does not write the target, a package without
// any build step and read runners that disagree still refuse. A program
// started by a runner, option or loader the rows do not read (babel-node,
// --loader, an unread node or tsx option) rests on EA-7 also where its
// order does not depend on the format; with read ways only it needs none.
func TestEntryEA7TSPrograms(t *testing.T) {
	cli := "import { Command } from \"commander\";\nfunction runA(): void {}\nconst program = new Command(\"c\");\nprogram.command(\"a\").action(runA);\nprogram.parse();\n"
	server := "import { McpServer } from \"@modelcontextprotocol/sdk/server/mcp.js\";\nimport { StdioServerTransport } from \"@modelcontextprotocol/sdk/server/stdio.js\";\n" +
		"const server = new McpServer({ name: \"s\", version: \"1.0.0\" });\nserver.registerTool(\"t\", { description: \"d\" }, async () => ({ content: [] }));\nawait server.connect(new StdioServerTransport());\n"
	ordered := "import { Command } from \"commander\";\nconst program = new Command(\"c\");\nimport { addA } from \"./reg.mjs\";\naddA(program);\nprogram.parse();\n"
	reg := "export function runA() {}\nexport function addA(program) { program.command(\"a\").action(runA); }\n"
	orderedTS := "import { Command } from \"commander\";\nimport { mark } from \"./mark\";\nmark();\nimport { addA } from \"./reg\";\nconst program = new Command(\"c\");\naddA(program);\nprogram.parse();\n"
	regTS := "import { Command } from \"commander\";\nexport function runA(): void {}\nexport function addA(program: Command): void { program.command(\"a\").action(runA); }\n"
	pkg := func(extra string) string {
		return `{"name":"p","version":"1.0.0",` + extra + `"dependencies":{"commander":"15.1.0","@modelcontextprotocol/sdk":"1.32.2"},"devDependencies":{"ts-node":"10.9.2","typescript":"5.9.3"}}`
	}
	tsconfig := `{"compilerOptions":{"module":"commonjs","esModuleInterop":true,"target":"es2019"}}`
	cases := []struct {
		name  string
		files map[string]string
		want  string // "ea7", "fact" (no record names EA-7), "none"
	}{
		{"bin by a repository script", map[string]string{"package.json": pkg(`"type":"module","bin":{"c":"dist/cli.js"},"scripts":{"build":"node build.mjs"},`), "build.mjs": "import { build } from \"esbuild\";\nawait build({});\n", "src/cli.ts": cli}, "ea7"},
		{"bin by rollup", map[string]string{"package.json": pkg(`"type":"module","bin":{"c":"lib/cli.mjs"},"scripts":{"build":"rollup -c"},`), "src/cli.ts": cli}, "ea7"},
		{"server bin by a repository script", map[string]string{"package.json": pkg(`"type":"module","bin":{"s":"dist/server.js"},"scripts":{"build":"node build.mjs"},`), "build.mjs": "import { build } from \"esbuild\";\nawait build({});\n", "src/server.ts": server}, "ea7"},
		{"bin without a build step", map[string]string{"package.json": pkg(`"type":"module","bin":{"c":"dist/cli.js"},`), "src/cli.ts": cli}, "none"},
		{"bin a read build does not write", map[string]string{"package.json": pkg(`"bin":{"c":"dist/cli.js"},"scripts":{"build":"tsc"},`), "tsconfig.json": `{"compilerOptions":{"module":"commonjs","esModuleInterop":true,"target":"es2019","rootDir":"src","outDir":"lib"},"include":["src"]}`, "src/cli.ts": cli}, "none"},
		{"bin by a script, source run by tsx", map[string]string{"package.json": pkg(`"type":"module","bin":{"c":"dist/cli.js"},"scripts":{"build":"node build.mjs","dev":"tsx src/cli.ts"},`), "build.mjs": "import { build } from \"esbuild\";\nawait build({});\n", "src/cli.ts": cli}, "fact"},
		{"bin by a script, two stems", map[string]string{"package.json": pkg(`"type":"module","bin":{"c":"dist/cli.js"},"scripts":{"build":"node build.mjs"},`), "build.mjs": "import { build } from \"esbuild\";\nawait build({});\n", "src/cli.ts": cli, "cli.ts": cli}, "none"},
		{"two runners, order-dependent", map[string]string{"package.json": pkg(`"type":"module","scripts":{"n":"node cli.mjs","t":"tsx cli.mjs"},`), "cli.mjs": ordered, "reg.mjs": reg}, "ea7"},
		{"an unread node option, order-dependent", map[string]string{"package.json": pkg(`"type":"module","scripts":{"n":"node --title=c cli.mjs"},`), "cli.mjs": ordered, "reg.mjs": reg}, "ea7"},
		{"an unread node option, order-free", map[string]string{"package.json": pkg(`"type":"module","scripts":{"n":"node --title=c cli.mjs"},`), "cli.mjs": "import { Command } from \"commander\";\nfunction runA() {}\nconst program = new Command(\"c\");\nprogram.command(\"a\").action(runA);\nprogram.parse();\n"}, "ea7"},
		{"a listed node option, order-free", map[string]string{"package.json": pkg(`"type":"module","scripts":{"n":"node --no-warnings cli.mjs"},`), "cli.mjs": "import { Command } from \"commander\";\nfunction runA() {}\nconst program = new Command(\"c\");\nprogram.command(\"a\").action(runA);\nprogram.parse();\n"}, "fact"},
		{"a loader, order-free", map[string]string{"package.json": pkg(`"type":"module","scripts":{"n":"node --loader ts-node/esm cli.mjs"},`), "cli.mjs": "import { Command } from \"commander\";\nfunction runA() {}\nconst program = new Command(\"c\");\nprogram.command(\"a\").action(runA);\nprogram.parse();\n"}, "ea7"},
		{"babel-node, order-free", map[string]string{"package.json": pkg(`"scripts":{"b":"babel-node cli.js"},`), "cli.js": "const { Command } = require(\"commander\");\nfunction runA() {}\nconst program = new Command(\"c\");\nprogram.command(\"a\").action(runA);\nprogram.parse();\n"}, "ea7"},
		{"babel-node by the #! line, order-free", map[string]string{"package.json": pkg(`"bin":{"c":"cli.js"},`), "cli.js": "#!/usr/bin/env babel-node\nconst { Command } = require(\"commander\");\nfunction runA() {}\nconst program = new Command(\"c\");\nprogram.command(\"a\").action(runA);\nprogram.parse();\n"}, "ea7"},
		{"babel-node on any file a script is given", map[string]string{"package.json": pkg(`"scripts":{"script":"babel-node --extensions .js,.ts $1"},`), "tools/cli.js": "const { Command } = require(\"commander\");\nfunction runA() {}\nconst program = new Command(\"c\");\nprogram.command(\"a\").action(runA);\nprogram.parse();\n"}, "ea7"},
		{"node on any file a script is given", map[string]string{"package.json": pkg(`"scripts":{"script":"node $1"},`), "tools/cli.js": "const { Command } = require(\"commander\");\nfunction runA() {}\nconst program = new Command(\"c\");\nprogram.command(\"a\").action(runA);\nprogram.parse();\n"}, "fact"},
		{"node by the #! line, order-free", map[string]string{"package.json": pkg(`"bin":{"c":"cli.js"},`), "cli.js": "#!/usr/bin/env node\nconst { Command } = require(\"commander\");\nfunction runA() {}\nconst program = new Command(\"c\");\nprogram.command(\"a\").action(runA);\nprogram.parse();\n"}, "fact"},
		{"tsx with an unread option, order-free", map[string]string{"package.json": pkg(`"type":"module","scripts":{"t":"tsx --conditions=dev cli.ts"},`), "cli.ts": cli}, "ea7"},
		{"babel-node, order-dependent", map[string]string{"package.json": pkg(`"scripts":{"b":"babel-node --extensions .js,.ts cli.ts"},`), "cli.ts": orderedTS, "mark.ts": "export function mark(): void {}\n", "reg.ts": regTS}, "ea7"},
		{"ts-node and tsx disagree", map[string]string{"package.json": pkg(`"scripts":{"c":"ts-node cli.ts","t":"tsx cli.ts"},`), "tsconfig.json": tsconfig, "cli.ts": orderedTS, "mark.ts": "export function mark(): void {}\n", "reg.ts": regTS}, "none"},
		{"ts-node beside an unread ts-node", map[string]string{"package.json": pkg(`"scripts":{"c":"ts-node cli.ts","d":"ts-node --compiler-options {} cli.ts"},`), "tsconfig.json": tsconfig, "cli.ts": orderedTS, "mark.ts": "export function mark(): void {}\n", "reg.ts": regTS}, "ea7"},
	}
	var programs []tsProgram
	for _, c := range cases {
		programs = append(programs, tsProgram{name: c.name, files: c.files})
	}
	got := tsLinkPrograms(t, programs)
	for i, c := range cases {
		var nodes []contract.Node
		for _, n := range got[i] {
			if n.Kind == entry.KindCommand || n.Kind == entry.KindTool {
				nodes = append(nodes, n)
			}
		}
		lines := strings.Join(tsRecordLines(nodes), "\n")
		switch c.want {
		case "none":
			if len(nodes) != 0 {
				t.Errorf("%s: claims %s, want none", c.name, lines)
			}
		case "ea7", "fact":
			if len(nodes) == 0 {
				t.Errorf("%s: claims nothing", c.name)
			}
			for _, n := range nodes {
				a, _ := n.Attributes["assumes"].([]any)
				if r, ok := n.Attributes["refinement"].(map[string]any); ok {
					a, _ = r["assumes"].([]any)
				}
				has := slices.Contains(a, any("EA-7"))
				if c.want == "ea7" && (n.Attributes["tier"] != entry.TierInferred || !has) {
					t.Errorf("%s: %s is no inferred record resting on EA-7 (%v)", c.name, n.Identity, a)
				}
				if c.want == "fact" && has {
					t.Errorf("%s: %s rests on EA-7", c.name, n.Identity)
				}
			}
		}
	}
}

// TestEntryArgvElementTSPrograms: an element of process.argv handed to a
// call (`path.resolve(process.argv[1])`) is a read of a string (closed
// list 3a): the handlers stay proven; a write of an element leaves them
// unproven.
func TestEntryArgvElementTSPrograms(t *testing.T) {
	pkg := `{"name":"p","version":"1.0.0","bin":{"p":"cli.js"},"dependencies":{"commander":"15.1.0"}}`
	cm := func(head string) string {
		return "#!/usr/bin/env node\nconst { Command } = require(\"commander\");\n" + head +
			"const program = new Command(\"p\");\nfunction runA() {}\nprogram.command(\"a\").action(runA);\nprogram.parse();\n"
	}
	cases := []struct {
		name, code string
		proven     bool
	}{
		{"element handed to a call", cm("function self(resolve) { return resolve(process.argv[1]); }\n"), true},
		{"length handed to a call", cm("function count(log) { log(process.argv.length); }\n"), true},
		{"element written", cm("function bad() { process.argv[2] = \"a\"; }\n"), false},
	}
	var programs []tsProgram
	for _, c := range cases {
		programs = append(programs, tsProgram{name: c.name, files: map[string]string{"package.json": pkg, "cli.js": c.code}})
	}
	got := tsLinkPrograms(t, programs)
	for i, c := range cases {
		found := false
		for _, n := range got[i] {
			if n.Kind != entry.KindCommand || !strings.HasSuffix(n.Identity, "CLI%20a") {
				continue
			}
			found = true
			view, _ := entry.InferredView(n)
			if proven := view.Attributes["handler"] == entry.HandlerFunction; proven != c.proven {
				t.Errorf("%s: handler %v, want proven %v", c.name, view.Attributes["handler"], c.proven)
			}
		}
		if !found {
			t.Errorf("%s: no record of a", c.name)
		}
	}
}

// TestEntryReexportCycleFuzzTS generates small ES module graphs of named
// re-exports, re-exports of imported bindings, star re-exports and local
// exports (review TV2 X1: a cycle of named re-exports overflowed the
// stack) and links each: every graph must link without a crash, and a
// graph whose imported name comes back to itself through named
// re-exports (Node: "Detected cycle while resolving name", a SyntaxError
// at link) claims nothing.
func TestEntryReexportCycleFuzzTS(t *testing.T) {
	const n = 4
	seed := uint32(2026)
	next := func(k int) int {
		seed = seed*1664525 + 1013904223
		return int(seed>>16) % k
	}
	var programs []tsProgram
	var cyclic []bool
	for i := 0; i < 160; i++ {
		// kinds[m]: 0 local export, 1 named re-export of m', 2 import and
		// export of m', 3 star re-export of m'.
		kinds := make([]int, n)
		targets := make([]int, n)
		files := map[string]string{"package.json": tsPkgCommander}
		for m := 0; m < n; m++ {
			kinds[m], targets[m] = next(4), next(n)
			var src string
			switch kinds[m] {
			case 0:
				src = "export const x = 1;\n"
			case 1:
				src = fmt.Sprintf("export { x } from \"./m%d.mjs\";\n", targets[m])
			case 2:
				src = fmt.Sprintf("import { x } from \"./m%d.mjs\";\nexport { x };\n", targets[m])
			case 3:
				src = fmt.Sprintf("export * from \"./m%d.mjs\";\n", targets[m])
			}
			files[fmt.Sprintf("m%d.mjs", m)] = src
		}
		files["cli.mjs"] = "#!/usr/bin/env node\nimport { Command } from \"commander\";\nimport { x } from \"./m0.mjs\";\nconst program = new Command(\"p\");\nprogram.command(\"a\").action(() => console.log(\"ran a\"));\nprogram.parse();\n"
		// The cycle as ResolveExport finds it from m0: follow named
		// re-exports (kinds 1 and 2) until a local export, a star or a
		// module already visited.
		seen := map[int]bool{}
		m, cycle := 0, false
		for {
			if seen[m] {
				cycle = true
				break
			}
			seen[m] = true
			if kinds[m] != 1 && kinds[m] != 2 {
				break
			}
			m = targets[m]
		}
		programs = append(programs, tsProgram{name: fmt.Sprintf("g%d", i), files: files})
		cyclic = append(cyclic, cycle)
	}
	results := tsLinkPrograms(t, programs)
	cycles := 0
	for i, nodes := range results {
		if !cyclic[i] {
			continue
		}
		cycles++
		if len(nodes) > 0 {
			t.Errorf("%s: a named re-export cycle (%v) claims %s", programs[i].name, programs[i].files, nodes[0].Identity)
		}
	}
	if cycles == 0 {
		t.Fatal("no generated graph has a cycle")
	}
}

// TestEntryInferredOnlyTSPrograms: TypeScript has no fact tier as
// shipped (developer decision 2026-12-10, entry.SetTypeScriptFactTier):
// every record of a program is inferred, names EA-3 and EA-7 besides the
// assumptions the fact-tier mode names for it, and states exactly what
// the fact-tier mode states (a fact record's parts with its refinement
// folded in); a program the fact-tier mode does not claim claims nothing.
func TestEntryInferredOnlyTSPrograms(t *testing.T) {
	cli := "#!/usr/bin/env node\nconst { Command } = require(\"commander\");\nfunction runA() {}\nconst program = new Command(\"c\");\nprogram.command(\"a\").action(runA);\nprogram.command(\"b\", { hidden: true }).alias(\"bb\");\nprogram.parse();\n"
	yargs := "#!/usr/bin/env node\nconst yargs = require(\"yargs\");\nfunction runA() {}\nyargs(process.argv.slice(2)).command(\"a\", \"A\", () => {}, runA).parse();\n"
	server := "import { McpServer } from \"@modelcontextprotocol/sdk/server/mcp.js\";\nimport { StdioServerTransport } from \"@modelcontextprotocol/sdk/server/stdio.js\";\n" +
		"const server = new McpServer({ name: \"s\", version: \"1.0.0\" });\nfunction h() { return { content: [] }; }\nserver.registerTool(\"t\", { title: \"T\", annotations: { readOnlyHint: true } }, h);\nawait server.connect(new StdioServerTransport());\n"
	pkg := func(extra, deps string) string {
		return `{"name":"p","version":"1.0.0",` + extra + `"dependencies":{` + deps + `}}`
	}
	programs := []tsProgram{
		{name: "commander pinned", files: map[string]string{"package.json": pkg(`"bin":{"c":"cli.js"},`, `"commander":"15.1.0"`), "cli.js": cli}},
		{name: "commander range (EA-2)", files: map[string]string{"package.json": pkg(`"bin":{"c":"cli.js"},`, `"commander":"^15.0.0"`), "cli.js": cli}},
		{name: "commander, a preload (EA-6)", files: map[string]string{"package.json": pkg(`"scripts":{"c":"node --require ./pre.js cli.js"},`, `"commander":"15.1.0"`), "cli.js": cli, "pre.js": "module.exports = {};\n"}},
		{name: "yargs pinned", files: map[string]string{"package.json": pkg(`"bin":{"c":"cli.js"},`, `"yargs":"17.7.2"`), "cli.js": yargs}},
		{name: "server pinned", files: map[string]string{"package.json": pkg(`"type":"module","bin":{"s":"server.js"},`, `"@modelcontextprotocol/sdk":"1.32.2"`), "server.js": server}},
		{name: "server by a stem (EA-7)", files: map[string]string{"package.json": pkg(`"type":"module","bin":{"s":"dist/server.js"},"scripts":{"build":"node build.mjs"},`, `"@modelcontextprotocol/sdk":"1.32.2"`), "build.mjs": "export {};\n", "src/server.ts": server}},
		{name: "unknown version", files: map[string]string{"package.json": pkg(`"bin":{"c":"cli.js"},`, `"commander":"latest"`), "cli.js": cli}},
	}
	factMode := tsLinkProgramsMode(t, programs, true)
	shipped := tsLinkProgramsMode(t, programs, false)
	records := func(nodes []contract.Node) map[string]contract.Node {
		out := map[string]contract.Node{}
		for _, n := range nodes {
			if n.Kind == entry.KindCommand || n.Kind == entry.KindTool {
				out[n.Identity] = n
			}
		}
		return out
	}
	strs := func(v any) []string {
		var out []string
		list, _ := v.([]any)
		for _, x := range list {
			out = append(out, fmt.Sprint(x))
		}
		return out
	}
	claimed := 0
	for i, p := range programs {
		want, got := records(factMode[i]), records(shipped[i])
		if len(want) != len(got) {
			t.Errorf("%s: fact-tier mode %d records, as shipped %d", p.name, len(want), len(got))
		}
		for id, g := range got {
			claimed++
			if g.Attributes["tier"] != entry.TierInferred {
				t.Errorf("%s: %s is a fact record as shipped", p.name, id)
			}
			if _, ok := entry.Refinement(g); ok {
				t.Errorf("%s: %s has a refinement as shipped", p.name, id)
			}
			w, ok := want[id]
			if !ok {
				t.Errorf("%s: %s claimed as shipped only", p.name, id)
				continue
			}
			view, _ := entry.InferredView(w)
			assumes := map[string]bool{"EA-3": true, "EA-7": true}
			for _, a := range strs(view.Attributes["assumes"]) {
				assumes[a] = true
			}
			var wantAssumes []string
			for a := range assumes {
				wantAssumes = append(wantAssumes, a)
			}
			sort.Strings(wantAssumes)
			if gotAssumes := strs(g.Attributes["assumes"]); !slices.Equal(gotAssumes, wantAssumes) {
				t.Errorf("%s: %s assumes %v as shipped, want %v", p.name, id, gotAssumes, wantAssumes)
			}
			for k, v := range view.Attributes {
				if k == "tier" || k == "assumes" {
					continue
				}
				if fmtAny(g.Attributes[k]) != fmtAny(v) {
					t.Errorf("%s: %s %s = %s as shipped, %s in the fact-tier mode", p.name, id, k, fmtAny(g.Attributes[k]), fmtAny(v))
				}
			}
			for k := range g.Attributes {
				// A fact record carries no tier attributes of its own.
				if _, ok := view.Attributes[k]; !ok && k != "tier" && k != "assumes" && k != "evidence" && k != "adjudicated" {
					t.Errorf("%s: %s %s only as shipped", p.name, id, k)
				}
			}
		}
	}
	if claimed < 8 {
		t.Errorf("%d records as shipped, want the programs' commands and tools", claimed)
	}
}
