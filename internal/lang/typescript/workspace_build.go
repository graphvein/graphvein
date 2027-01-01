package typescript

import (
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/parse"
)

// Workspace build outputs mapped to their sources (rows WS-1..WS-4 of
// docs/lang/typescript-structure.md, "Workspace build outputs"). A linked
// workspace package whose package.json names a build output the checkout
// does not hold (`"require": "./dist/index.cjs"`) resolves to nothing
// (workspace_entry_missing). When the package's own `build` script runs
// tsdown or tsup with one configuration file of a closed list of literal
// shapes, the output's name follows from exactly one entry of that
// configuration, and the specifier is read as that entry's source file.
// Nothing proves the build is the one that ran, so every edge read through
// the mapping is inferred, under the assumption
// BuildAssumption.

// BuildAssumption is the shown text of the assumption, with the package,
// the output, the source and the configuration's file:line filled in.
// Approved 2026-12-22.
const BuildAssumption = "the build of package <p> makes <output> from <source>, as <file:line> says"

// buildAdjudicated counts the adjudicated imports and calls edges read
// through an output of tsdown, all correct; buildConfidence is their
// evidence band ("checked": the Wilson lower bound, capped at 0.9). No edge
// through an output of tsup was adjudicated.
const (
	buildAdjudicated = 60
	buildConfidence  = 0.9
	tsupAdjudicated  = 0
	tsupConfidence   = 0.3
	// The 50 judged claims of WS-5 rest on 6 packages, the 50 of WS-6 on 1
	// configuration (docs/lang/callers.md, "Evidence").
	sourceEntryAdjudicated = 6
	sourceEntryConfidence  = 0.6
	inPlaceAdjudicated     = 1
	inPlaceConfidence      = 0.3
)

// confidence is the band of the bundler whose configuration names the
// output.
func (u BuildUse) confidence() float64 {
	switch {
	case u.InPlace:
		return inPlaceConfidence
	case strings.HasPrefix(path.Base(u.Config), "package.json:"):
		return sourceEntryConfidence
	}
	if strings.HasPrefix(path.Base(u.Config), "tsdown.") {
		return buildConfidence
	}
	return tsupConfidence
}

// EdgeBand is the evidence of one family of inferred imports and calls
// edges: the row, how many of its claims were adjudicated (all correct)
// and the confidence its edges carry.
type EdgeBand struct {
	Row         string
	Adjudicated int
	Confidence  float64
}

// EdgeBands lists the families (row MA-3, and rows WS-3 with WS-4 per
// bundler).
func EdgeBands() []EdgeBand {
	return []EdgeBand{{"MA-3", aliasAdjudicated, aliasConfidence}, {"WS-1", buildAdjudicated, buildConfidence}, {"WS-2", tsupAdjudicated, tsupConfidence}, {"WS-5", sourceEntryAdjudicated, sourceEntryConfidence}, {"WS-6", inPlaceAdjudicated, inPlaceConfidence}}
}

// workspaceBuildRow is one row of the table.
type workspaceBuildRow struct{ ID, Claim string }

// workspaceBuildRows is the Go side of the table, in document order
// (TestWorkspaceBuildContract keeps it 1:1).
var workspaceBuildRows = []workspaceBuildRow{
	{"WS-1", "the output names of a literal tsdown configuration"},
	{"WS-2", "the output names of a literal tsup configuration"},
	{"WS-3", "inferred imports edge of an import whose workspace entry is such an output"},
	{"WS-4", "inferred imports edge of a require whose workspace entry is such an output"},
	{"WS-5", "the outputs a package.json names beside the condition or field source"},
	{"WS-6", "the JavaScript file that TypeScript writes beside its source"},
	{"WS-U", "nothing: workspace_entry_missing as before"},
}

var workspaceBuildTagHook func(row string)

func workspaceBuildTag(row string) {
	if workspaceBuildTagHook != nil {
		workspaceBuildTagHook(row)
	}
}

// BuildUse is one build output read as its source.
type BuildUse struct {
	// Package is the npm name, Output and Source repository paths, Config
	// the configuration's file:line naming the entry.
	Package, Output, Source, Config string
	// InPlace: TypeScript writes the output beside its source (row WS-6).
	InPlace bool `json:",omitempty"`
}

// inPlaceAssumption is BuildAssumption for a file that TypeScript writes
// beside its source.
const inPlaceAssumption = "TypeScript compiles <source> to <output> beside it, as <file:line> sets"

// buildAssumptionShort is BuildAssumption for a list. Approved 2026-12-23.
const buildAssumptionShort = "<p>, as built, matches its source in <folder>"

// Short is buildAssumptionShort with the package and its folder.
func (u BuildUse) Short() string {
	config, _, _ := strings.Cut(u.Config, ":")
	return strings.NewReplacer("<p>", u.Package, "<folder>", path.Dir(config)).Replace(buildAssumptionShort)
}

// Text is the assumption's shown text for this output.
func (u BuildUse) Text() string {
	text := BuildAssumption
	if u.InPlace {
		text = inPlaceAssumption
	}
	return strings.NewReplacer("<p>", u.Package, "<output>", u.Output, "<source>", u.Source, "<file:line>", u.Config).Replace(text)
}

// BuildConfigFile is the reading of one tsdown.config or tsup.config file.
// It is kept in the shared re-index cache: plain values only.
type BuildConfigFile struct {
	// Unread names why the file is outside the closed list; "" when read.
	Unread  string       `json:",omitempty"`
	Entries []BuildEntry `json:",omitempty"`
	Formats []string     `json:",omitempty"`
	OutDir  string       `json:",omitempty"`
	// Platform is "" when absent; Fixed is "true", "false" or "" (absent).
	Platform string `json:",omitempty"`
	Fixed    string `json:",omitempty"`
	// Copies are the files and folders `copy` writes beside the outputs.
	Copies []BuildCopy `json:",omitempty"`
}

// BuildCopy is one element of `copy`: the base name of its source and the
// folder it is copied to ("" for outDir).
type BuildCopy struct {
	Base string
	To   string `json:",omitempty"`
}

// BuildEntry is one entry point: the name an object entry gives it (""
// for an array entry), its path as written and its line.
type BuildEntry struct {
	Name string `json:",omitempty"`
	Path string
	Line int
}

// buildTools are the bundlers of rows WS-1 and WS-2 with the declared
// ranges the naming rules were read for (tsdown 0.22.2, tsup 8.5.1).
var buildTools = map[string]*regexp.Regexp{
	"tsdown": regexp.MustCompile(`^[~^]?0\.22\.[0-9]+$`),
	"tsup":   regexp.MustCompile(`^[~^]?8\.[0-9]+\.[0-9]+$`),
}

var buildConfigExtensions = []string{".ts", ".mts", ".cts", ".js", ".mjs", ".cjs", ".json", ""}

// inertBuildKeys are the configuration keys that change neither which
// source an output is built from nor its name. Any key outside this list
// and the read ones refuses the file.
var inertBuildKeys = map[string]map[string]bool{
	"tsdown": keySet("sourcemap checks deps external noExternal define css clean minify target treeshake report logLevel publint attw unused tsconfig shims nodeProtocol skipNodeModulesBundle env watch ignoreWatch"),
	"tsup":   keySet("sourcemap clean splitting external noExternal define env minify target treeshake shims silent skipNodeModulesBundle tsconfig metafile keepNames removeNodeProtocol watch ignoreWatch platform"),
}

func keySet(names string) map[string]bool {
	out := map[string]bool{}
	for _, n := range strings.Fields(names) {
		out[n] = true
	}
	return out
}

// buildToolOf is the bundler whose configuration file name this is.
func buildToolOf(file string) string {
	base := path.Base(file)
	for tool := range buildTools {
		rest, ok := strings.CutPrefix(base, tool+".config")
		if !ok {
			continue
		}
		for _, ext := range buildConfigExtensions {
			if rest == ext {
				return tool
			}
		}
	}
	return ""
}

// BuildConfigFiles lists the configuration files the rows parse (those
// beside a package.json, in a language the parser reads).
func BuildConfigFiles(sources map[string][]byte) []string {
	var out []string
	for p := range sources {
		switch path.Ext(p) {
		case ".ts", ".mts", ".cts", ".js", ".mjs", ".cjs":
		default:
			continue
		}
		if buildToolOf(p) == "" {
			continue
		}
		if _, ok := sources[path.Join(path.Dir(p), "package.json")]; ok {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// ReadBuildConfig reads one configuration file: its single
// `export default defineConfig({…})` (defineConfig imported from the tool)
// or `export default {…}`, the object a literal without spread, computed
// key, method or repeated key. entry, format, outDir, platform and
// fixedExtension must be literals of the accepted forms, `hooks` may hold
// `build:done` only, `plugins` only @rollup/plugin-replace of `__NAME__`
// constants, and every other key must be one of inertBuildKeys. The file's
// other statements cannot change the literal.
func ReadBuildConfig(file string, root *parse.Node, syntaxError bool, err error) BuildConfigFile {
	refuse := func(why string) BuildConfigFile { return BuildConfigFile{Unread: why} }
	if err != nil || syntaxError || root == nil {
		return refuse("not parsed")
	}
	tool := buildToolOf(file)
	var exported []*parse.Node
	imports := map[string]string{} // local name → "module exported"
	for _, statement := range root.Children {
		switch statement.Kind {
		case "import_statement":
			module, ok := stringLiteral(statement.Fields["source"])
			if !ok {
				continue
			}
			walk(statement, func(n *parse.Node) bool {
				switch n.Kind {
				case "import_specifier":
					name, alias := n.Fields["name"], n.Fields["alias"]
					if name != nil && alias == nil {
						alias = name
					}
					if name != nil && alias != nil {
						imports[alias.Text] = module + " " + name.Text
					}
					return false
				case "import_clause":
					for _, c := range n.Children {
						if c.Kind == "identifier" {
							imports[c.Text] = module + " default"
						}
					}
				}
				return true
			})
		case "export_statement":
			v := statement.Fields["value"]
			if v == nil {
				return refuse("an export other than one default expression")
			}
			exported = append(exported, v)
		}
	}
	if len(exported) != 1 {
		return refuse("no single default export")
	}
	value := peelExpression(exported[0])
	if value.Kind == "call_expression" {
		callee, args := value.Fields["function"], value.Fields["arguments"]
		if callee == nil || callee.Kind != "identifier" || imports[callee.Text] != tool+" defineConfig" || args == nil {
			return refuse("the default export is not defineConfig of the tool")
		}
		list := nonCommentChildren(args)
		if len(list) != 1 {
			return refuse("defineConfig without one argument")
		}
		value = peelExpression(list[0])
	}
	if value.Kind != "object" {
		return refuse("the configuration is not an object literal")
	}
	out := BuildConfigFile{OutDir: "dist"}
	seen := map[string]bool{}
	for _, member := range value.Children {
		var key string
		var v *parse.Node
		switch member.Kind {
		case "comment":
			continue
		case "pair":
			k, ok := pairKey(member)
			if !ok {
				return refuse("a computed key")
			}
			key, v = k, peelExpression(member.Fields["value"])
		case "shorthand_property_identifier":
			key = member.Text
		default:
			return refuse("an object member of kind " + member.Kind)
		}
		if seen[key] {
			return refuse("the key " + key + " is written twice")
		}
		seen[key] = true
		if v == nil && key == "copy" && tool == "tsdown" {
			v = &parse.Node{Kind: "identifier", Text: "copy"}
		}
		if v == nil {
			if !inertBuildKeys[tool][key] {
				return refuse("the key " + key + " is a shorthand of a binding")
			}
			continue
		}
		switch key {
		case "entry":
			entries, ok := buildEntries(v)
			if ok && tool == "tsup" && v.Kind == "string" {
				// tsup 8.5.1 stops on a string entry.
				ok = false
			}
			for _, c := range v.Children {
				if k, named := pairKey(c); v.Kind == "object" && c.Kind == "pair" && named && tool == "tsdown" && strings.HasPrefix(k, "./") {
					// tsdown 0.22.2 stops on such a name.
					ok = false
				}
			}
			if !ok {
				return refuse("entry is not a literal list or map of paths")
			}
			out.Entries = entries
			continue
		case "format":
			formats, ok := buildFormats(v)
			if !ok {
				return refuse("format is not literal")
			}
			out.Formats = formats
			continue
		case "outDir":
			s, ok := stringLiteral(v)
			if !ok || !plainRelative(s) {
				return refuse("outDir is not a literal folder of the package")
			}
			out.OutDir = path.Clean(s)
			continue
		case "dts":
			if !declarationsBeside(v) {
				return refuse("dts may write declarations only")
			}
			continue
		}
		if tool == "tsdown" {
			switch key {
			case "platform":
				s, ok := stringLiteral(v)
				if !ok || s != "node" && s != "neutral" && s != "browser" {
					return refuse("platform is not literal")
				}
				out.Platform = s
				continue
			case "fixedExtension":
				if v.Kind != "true" && v.Kind != "false" {
					return refuse("fixedExtension is not literal")
				}
				out.Fixed = v.Kind
				continue
			case "hooks":
				if v.Kind != "object" {
					return refuse("hooks is not an object literal")
				}
				for _, h := range nonCommentChildren(v) {
					if k, ok := pairKey(h); h.Kind != "pair" || !ok || k != "build:done" {
						return refuse("a hook other than build:done")
					}
				}
				if !readsFilesOnly(root, imports) {
					return refuse("a hook in a file that may write files")
				}
				continue
			case "copy":
				copies, ok := buildCopies(v, root)
				if !ok {
					return refuse("copy is not a literal list")
				}
				out.Copies = copies
				continue
			case "plugins":
				if !replacePlugins(v, imports) {
					return refuse("a plugin other than a replacement of __NAME__ constants")
				}
				continue
			}
		}
		if !inertBuildKeys[tool][key] {
			return refuse("the key " + key + " is not read")
		}
	}
	if len(out.Entries) == 0 {
		return refuse("no entry")
	}
	return out
}

// declarationsBeside reports a `dts` value under which the bundler still
// writes JavaScript: a boolean, or an object literal without the options
// that write declarations only.
func declarationsBeside(v *parse.Node) bool {
	if v.Kind == "true" || v.Kind == "false" {
		return true
	}
	if v.Kind != "object" {
		return false
	}
	for _, c := range nonCommentChildren(v) {
		if k, ok := pairKey(c); c.Kind != "pair" || !ok || k == "only" || k == "emitDtsOnly" {
			return false
		}
	}
	return true
}

// buildCopies reads `copy`: a literal list, or a name a top-level `const`
// binds to one and the file only iterates over, of literal paths and
// `{ from, to }` objects.
func buildCopies(v, root *parse.Node) ([]BuildCopy, bool) {
	if v.Kind == "identifier" {
		name := v.Text
		v = nil
		for _, statement := range root.Children {
			if statement.Kind != "lexical_declaration" || !strings.HasPrefix(statement.Text, "const") {
				continue
			}
			for _, d := range statement.Children {
				if n := d.Fields["name"]; d.Kind == "variable_declarator" && n != nil && n.Kind == "identifier" && n.Text == name && d.Fields["value"] != nil {
					v = peelExpression(d.Fields["value"])
				}
			}
		}
		uses := true
		walk(root, func(n *parse.Node) bool {
			if n.Kind == "member_expression" && n.Fields["object"] != nil && n.Fields["object"].Text == name {
				p := n.Fields["property"]
				uses = uses && p != nil && (p.Text == "map" || p.Text == "forEach")
				return false
			}
			if n.Kind == "variable_declarator" && n.Fields["name"] != nil && n.Fields["name"].Text == name {
				return false
			}
			if n.Kind == "pair" {
				if k, ok := pairKey(n); ok && k == "copy" && n.Fields["value"] != nil && n.Fields["value"].Text == name {
					return false
				}
			}
			if n.Kind == "identifier" && n.Text == name {
				uses = false
			}
			return true
		})
		if !uses {
			return nil, false
		}
	}
	if v == nil || v.Kind != "array" {
		return nil, false
	}
	var out []BuildCopy
	for _, c := range nonCommentChildren(v) {
		c = peelExpression(c)
		if s, ok := stringLiteral(c); ok && plainRelative(s) {
			out = append(out, BuildCopy{Base: path.Base(s)})
			continue
		}
		if c.Kind != "object" {
			return nil, false
		}
		item, from := BuildCopy{}, false
		for _, m := range nonCommentChildren(c) {
			k, ok := pairKey(m)
			if m.Kind != "pair" || !ok {
				return nil, false
			}
			s, ok := stringLiteral(peelExpression(m.Fields["value"]))
			if !ok || !plainRelative(s) {
				return nil, false
			}
			switch k {
			case "from":
				item.Base, from = path.Base(s), true
			case "to":
				item.To = path.Clean(s)
			default:
				return nil, false
			}
		}
		if !from {
			return nil, false
		}
		out = append(out, item)
	}
	return out, true
}

// mayWrite reports whether the copy may write the output p of a package
// folder: a path segment of the output is the copied name, or the output is
// under a target the tool may take as the copy's own name.
func (c BuildCopy) mayWrite(p, outDir string) bool {
	for _, segment := range strings.Split(p, "/") {
		if segment == c.Base {
			return true
		}
	}
	return c.To != "" && (p == c.To || c.To != outDir && strings.HasPrefix(p, c.To+"/"))
}

// readingFileMembers are the members of node:fs and node:fs/promises that
// write no file content.
var readingFileMembers = keySet("access accessSync exists existsSync lstat lstatSync readdir readdirSync readFile readFileSync realpath realpathSync stat statSync utimes utimesSync")

// readsFilesOnly reports a configuration file whose code has no way to
// write a file: it imports only the bundler's defineConfig, node:path, the
// replace plugin and readingFileMembers, and names no other module loader.
func readsFilesOnly(root *parse.Node, imports map[string]string) bool {
	for _, v := range imports {
		module, name, _ := strings.Cut(v, " ")
		switch strings.TrimPrefix(module, "node:") {
		case "tsdown", "path", "@rollup/plugin-replace":
		case "fs", "fs/promises":
			if !readingFileMembers[name] {
				return false
			}
		default:
			return false
		}
	}
	ok := true
	walk(root, func(n *parse.Node) bool {
		switch n.Kind {
		case "import_require_clause":
			ok = false
		case "call_expression":
			if c := n.Fields["function"]; c != nil && c.Kind == "import" {
				ok = false
			}
		case "identifier":
			switch n.Text {
			case "require", "eval", "Function", "Bun", "Deno", "globalThis", "global", "module":
				ok = false
			}
		case "property_identifier":
			switch n.Text {
			case "getBuiltinModule", "binding", "mainModule", "constructor":
				ok = false
			}
		case "import_statement":
			for _, c := range n.Children {
				if c.Kind == "import_clause" {
					for _, m := range c.Children {
						if m.Kind == "namespace_import" {
							ok = false
						}
					}
				}
			}
			return false
		}
		return true
	})
	return ok
}

// plainRelative reports a literal path inside its folder, without glob
// characters.
func plainRelative(s string) bool {
	s = strings.TrimPrefix(s, "./")
	return s != "" && !strings.HasPrefix(s, "/") && !strings.ContainsAny(s, "\\*?[]{}!()+@") && !badSegments(strings.TrimSuffix(s, "/"))
}

// buildEntries reads `entry`: an array of literal source paths, or an
// object of literal names to literal source paths. A single string is a
// list of one.
func buildEntries(v *parse.Node) ([]BuildEntry, bool) {
	var out []BuildEntry
	add := func(name string, n *parse.Node) bool {
		s, ok := stringLiteral(n)
		if !ok || !plainRelative(s) || isDeclarationLike(s) || !hasAnySuffix(s, []string{".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs"}) || declaration(s) {
			return false
		}
		out = append(out, BuildEntry{Name: name, Path: path.Clean(s), Line: int(n.Row) + 1})
		return true
	}
	switch v.Kind {
	case "string":
		return out, add("", v) && len(out) == 1
	case "array":
		for _, c := range nonCommentChildren(v) {
			if !add("", peelExpression(c)) {
				return nil, false
			}
		}
	case "object":
		seen := map[string]bool{}
		for _, c := range nonCommentChildren(v) {
			if c.Kind != "pair" {
				return nil, false
			}
			name, ok := pairKey(c)
			if !ok || seen[name] || !plainRelative(name) || !add(name, peelExpression(c.Fields["value"])) {
				return nil, false
			}
			seen[name] = true
		}
	default:
		return nil, false
	}
	return out, len(out) > 0
}

// buildFormats reads `format`: one literal or a list of them, each a
// CommonJS or ES module format.
func buildFormats(v *parse.Node) ([]string, bool) {
	list := []*parse.Node{v}
	if v.Kind == "array" {
		list = nonCommentChildren(v)
	}
	var out []string
	for _, n := range list {
		s, _ := stringLiteral(n)
		switch s {
		case "cjs", "commonjs":
			out = append(out, "cjs")
		case "esm", "es", "module":
			out = append(out, "esm")
		default:
			return nil, false
		}
	}
	return out, len(out) > 0
}

var replacedConstant = regexp.MustCompile(`^__[A-Z0-9_]+__$`)

// replacePlugins reports a plugin list of replace({ preventAssignment,
// values: { __NAME__: … } }) calls of @rollup/plugin-replace only.
func replacePlugins(v *parse.Node, imports map[string]string) bool {
	if v.Kind != "array" {
		return false
	}
	for _, c := range nonCommentChildren(v) {
		if c.Kind != "call_expression" {
			return false
		}
		callee, args := c.Fields["function"], c.Fields["arguments"]
		if callee == nil || callee.Kind != "identifier" || imports[callee.Text] != "@rollup/plugin-replace default" || args == nil {
			return false
		}
		list := nonCommentChildren(args)
		if len(list) != 1 || list[0].Kind != "object" {
			return false
		}
		for _, m := range nonCommentChildren(list[0]) {
			key, ok := pairKey(m)
			if m.Kind != "pair" || !ok {
				return false
			}
			switch key {
			case "preventAssignment":
			case "values":
				values := m.Fields["value"]
				if values == nil || values.Kind != "object" {
					return false
				}
				for _, r := range nonCommentChildren(values) {
					if name, ok := pairKey(r); r.Kind != "pair" || !ok || !replacedConstant.MatchString(name) {
						return false
					}
				}
			default:
				return false
			}
		}
	}
	return true
}

// copyStatement is one statement of the inline copy command shape:
// `node -e` whose code only makes folders and copies literal files.
var copyStatement = regexp.MustCompile(`^(?:const fs=require\('(?:node:)?fs'\)|fs\.mkdirSync\('[^'\\]+',\{recursive:true\}\)|fs\.copyFileSync\('[^'\\]+','([^'\\]+)'\))$`)

// inlineCopies are the files a `node -e "…"` command of that shape writes.
func inlineCopies(script string) ([]string, bool) {
	code, ok := strings.CutPrefix(script, `node -e "`)
	if !ok || !strings.HasSuffix(code, `"`) {
		return nil, false
	}
	code = strings.TrimSuffix(strings.TrimSuffix(code, `"`), ";")
	var out []string
	for _, statement := range strings.Split(code, ";") {
		m := copyStatement.FindStringSubmatch(strings.TrimSpace(statement))
		if m == nil || strings.ContainsAny(statement, "\"$`") {
			return nil, false
		}
		if m[1] != "" {
			out = append(out, path.Clean(m[1]))
		}
	}
	return out, true
}

// leavesOutputs reports a build in which nothing that runs after the
// bundler writes or removes one of the outputs (paths in the package
// folder dir), or puts a file beside them that Node would load instead: a
// tsc that emits no JavaScript, a run of a script made of such commands,
// or an inline copy of literal files.
func (r *ModuleResolver) leavesOutputs(dir string, pkg jsonValue, tool string, outputs map[string]bool) bool {
	scripts, _ := pkg.get("scripts")
	build, _ := scripts.str("build")
	segments, _ := buildSegments(build)
	after := false
	for _, words := range segments {
		if words[0] == tool {
			after = true
		} else if after && !r.leavesCommand(dir, scripts, words, outputs, 0) || words[0] == "tsc" && !r.emitsNoScript(dir, words) {
			return false
		}
	}
	return r.leavesScript(dir, scripts, "postbuild", outputs, 0)
}

// leavesScript is leavesOutputs for one named script; one that is absent
// runs nothing.
func (r *ModuleResolver) leavesScript(dir string, scripts jsonValue, name string, outputs map[string]bool, depth int) bool {
	if _, present := scripts.get(name); !present {
		return true
	}
	script, ok := scripts.str(name)
	if !ok || depth > 3 {
		return false
	}
	if copies, ok := inlineCopies(script); ok {
		for _, c := range copies {
			if !plainRelative(c) || outputs[path.Join(dir, c)] {
				return false
			}
		}
		return true
	}
	segments, ok := buildSegments(script)
	if !ok {
		return false
	}
	for _, words := range segments {
		if !r.leavesCommand(dir, scripts, words, outputs, depth+1) {
			return false
		}
	}
	return true
}

func (r *ModuleResolver) leavesCommand(dir string, scripts jsonValue, words []string, outputs map[string]bool, depth int) bool {
	if words[0] == "tsc" {
		return r.emitsNoScript(dir, words)
	}
	if len(words) != 3 || words[1] != "run" {
		return false
	}
	if _, present := scripts.get(words[2]); !present {
		return false
	}
	for _, name := range []string{"pre" + words[2], words[2], "post" + words[2]} {
		if !r.leavesScript(dir, scripts, name, outputs, depth+1) {
			return false
		}
	}
	return true
}

// emitsNoScript reports a tsc command that writes no JavaScript: a flag, or
// the project file's own compilerOptions, sets noEmit or
// emitDeclarationOnly.
func (r *ModuleResolver) emitsNoScript(dir string, words []string) bool {
	project := "tsconfig.json"
	for i := 1; i < len(words); i++ {
		switch words[i] {
		case "--noEmit", "--emitDeclarationOnly":
			if i+1 < len(words) && words[i+1] == "false" {
				return false
			}
			return true
		case "-p", "--project":
			if i++; i == len(words) || !plainRelative(words[i]) {
				return false
			}
			project = words[i]
		case "--declaration", "--pretty", "--skipLibCheck":
		default:
			return false
		}
	}
	p := path.Join(dir, project)
	if path.Ext(p) != ".json" {
		p = path.Join(p, "tsconfig.json")
	}
	data, err := jsonc(r.sources[p])
	if err != nil {
		return false
	}
	v, err := parseJSONValue(data)
	if err != nil {
		return false
	}
	options, _ := v.get("compilerOptions")
	for _, key := range []string{"noEmit", "emitDeclarationOnly"} {
		if o, ok := options.get(key); ok && o.Bool {
			return true
		}
	}
	return false
}

// WithBuildConfigs gives the resolver the readings of the bundler
// configuration files (BuildConfigFiles, ReadBuildConfig).
func WithBuildConfigs(files map[string]BuildConfigFile) ResolverOption {
	return func(in *resolverInputs) { in.buildConfigs = files }
}

// buildSegments splits a script into its `&&` commands when it holds no
// other shell syntax.
func buildSegments(script string) ([][]string, bool) {
	if strings.ContainsAny(script, "|;<>`$()\n\"'\\") || strings.Contains(strings.ReplaceAll(script, "&&", ""), "&") {
		return nil, false
	}
	var out [][]string
	for _, s := range strings.Split(script, "&&") {
		words := strings.Fields(s)
		if len(words) == 0 {
			return nil, false
		}
		out = append(out, words)
	}
	return out, true
}

// buildToolRun is the bundler the package's `build` script runs without
// arguments: exactly one `&&` command is `tsdown` or `tsup`; the others are
// a run of another script, a folder removal or tsc. "" otherwise.
func buildToolRun(v jsonValue) string {
	scripts, ok := v.get("scripts")
	if !ok {
		return ""
	}
	script, ok := scripts.str("build")
	if !ok {
		return ""
	}
	segments, ok := buildSegments(script)
	if !ok {
		return ""
	}
	tool := ""
	for _, words := range segments {
		switch {
		case buildTools[words[0]] != nil:
			if len(words) != 1 || tool != "" {
				return ""
			}
			tool = words[0]
		case len(words) == 3 && words[1] == "run" && (words[0] == "npm" || words[0] == "pnpm" || words[0] == "yarn" || words[0] == "bun"):
		case words[0] == "rimraf" || words[0] == "tsc" || words[0] == "rm" && len(words) > 2 && strings.HasPrefix(words[1], "-"):
		default:
			return ""
		}
	}
	return tool
}

// buildOutputs maps the outputs of every linked member's bundler build
// (rows WS-1, WS-2) to the use that names its source.
func (r *ModuleResolver) buildOutputs(configs map[string]BuildConfigFile) map[string]*BuildUse {
	out := map[string]*BuildUse{}
	done := map[string]bool{}
	for _, key := range r.linkKeys {
		dir := r.links[key]
		if done[dir] {
			continue
		}
		done[dir] = true
		pkg, ok := r.packageJSON(path.Join(dir, "package.json"))
		if !ok {
			continue
		}
		tool := buildToolRun(pkg)
		if tool == "" || !declaredRange(pkg, tool, buildTools[tool]) {
			continue
		}
		if _, ok := pkg.get(tool); ok {
			// A configuration in package.json beside the file.
			continue
		}
		file, count := "", 0
		for _, ext := range buildConfigExtensions {
			p := path.Join(dir, tool+".config"+ext)
			if _, unread := r.Unread(p); unread {
				count = 2
			}
			if r.isFile(p) {
				file = p
				count++
			}
		}
		config, read := configs[file]
		if count != 1 || !read || config.Unread != "" {
			workspaceBuildTag("WS-U")
			continue
		}
		name, _ := pkg.str("name")
		moduleType, _ := pkg.str("type")
		stems := entryStems(config.Entries)
		outputs := map[string]*BuildUse{}
		for i, e := range config.Entries {
			source := path.Join(dir, e.Path)
			for _, ext := range outputExtensions(tool, config, moduleType == "module") {
				p := path.Join(dir, config.OutDir, stems[i]+ext)
				if _, twice := outputs[p]; twice || !r.isFile(source) {
					// Two entries write it, or its source is not scanned.
					outputs[p] = nil
					continue
				}
				outputs[p] = &BuildUse{Package: name, Output: p, Source: source, Config: file + ":" + strconv.Itoa(e.Line)}
			}
		}
		names := map[string]bool{}
		for p := range outputs {
			names[p] = true
		}
		if !r.leavesOutputs(dir, pkg, tool, names) {
			workspaceBuildTag("WS-U")
			continue
		}
		for p, use := range outputs {
			for _, c := range config.Copies {
				if c.mayWrite(strings.TrimPrefix(p, dir+"/"), config.OutDir) {
					use = nil
				}
			}
			if use != nil {
				workspaceBuildTag(map[string]string{"tsdown": "WS-1", "tsup": "WS-2"}[tool])
				out[p] = use
			}
		}
	}
	return out
}

func declaredRange(v jsonValue, name string, accepted *regexp.Regexp) bool {
	found := false
	for _, field := range dependencyFields {
		if deps, ok := v.get(field); ok && deps.Kind == "object" {
			if _, present := deps.get(name); present {
				s, _ := deps.str(name)
				if !accepted.MatchString(s) {
					return false
				}
				found = true
			}
		}
	}
	return found
}

// entryStems are the output names without extension: an object entry's
// name, or an array entry's path without its extension relative to the
// lowest common folder of all entries.
func entryStems(entries []BuildEntry) []string {
	common := ""
	for i, e := range entries {
		dir := path.Dir(e.Path)
		if i == 0 {
			common = dir
		}
		for common != "." && common != dir && !strings.HasPrefix(dir, common+"/") {
			common = path.Dir(common)
		}
	}
	out := make([]string, len(entries))
	for i, e := range entries {
		if e.Name != "" {
			out[i] = path.Clean(e.Name)
			continue
		}
		stem := strings.TrimSuffix(e.Path, path.Ext(e.Path))
		if common != "." {
			stem = strings.TrimPrefix(stem, common+"/")
		}
		out[i] = stem
	}
	return out
}

// outputExtensions are the extensions the tool writes per format: tsdown
// (0.22: default format esm; platform node fixes .cjs and .mjs unless
// fixedExtension says otherwise) and tsup (8: default format cjs).
func outputExtensions(tool string, c BuildConfigFile, module bool) []string {
	formats := c.Formats
	if len(formats) == 0 {
		formats = []string{map[string]string{"tsdown": "esm", "tsup": "cjs"}[tool]}
	}
	fixed := false
	if tool == "tsdown" {
		fixed = c.Fixed == "true" || c.Fixed == "" && (c.Platform == "" || c.Platform == "node")
	}
	var out []string
	for _, f := range formats {
		ext := ".js"
		if f == "cjs" && (fixed || module) {
			ext = ".cjs"
		} else if f == "esm" && (fixed || !module) {
			ext = ".mjs"
		}
		out = append(out, ext)
	}
	return out
}

// Built is the resolver that also reads the build outputs of rows WS-1 and
// WS-2 as their sources where this one finds no workspace entry; nil when
// the repository has none. The plain resolver never answers through a
// build output, so a consumer opts in and marks what it claims as
// inferred. Built shares one instance; NewBuilt gives a fresh one, whose
// BuildUses are its caller's own.
//
// Built also reads the outputs of rows WS-5 and WS-6 (source_entries.go);
// NewBuilt, whose callers give the links they make an evidence band of rows
// WS-1 and WS-2, does not.
func (r *ModuleResolver) Built() *ModuleResolver {
	if r == nil {
		return nil
	}
	if r.usesBuilds {
		return r
	}
	builds, sources := r.hasBuilds(), r.hasSourceEntries()
	if !builds && !sources {
		return nil
	}
	if r.built == nil {
		r.built = r.withBuilds()
		r.built.readsSources = true
	}
	return r.built
}

func (r *ModuleResolver) hasBuilds() bool {
	if r == nil || len(r.buildConfigs) == 0 {
		return false
	}
	if r.builds == nil {
		r.builds = r.buildOutputs(r.buildConfigs)
	}
	return len(r.builds) > 0
}

// NewBuilt is Built with memoization and uses of its own.
func (r *ModuleResolver) NewBuilt() *ModuleResolver {
	if !r.hasBuilds() {
		return nil
	}
	return r.withBuilds()
}

func (r *ModuleResolver) withBuilds() *ModuleResolver {
	b := *r
	b.usesBuilds, b.readsSources = true, false
	b.modules = map[string]ModuleResolution{}
	b.exports = map[string]ExportBinding{}
	b.require, b.built, b.exportsWritten = nil, nil, nil
	b.buildUses = map[string]*BuildUse{}
	b.buildFiles = map[string]map[string]bool{}
	return &b
}

// BuildUses are the build outputs a Built resolver has read as sources,
// sorted by output.
func (r *ModuleResolver) BuildUses() []BuildUse {
	if r == nil {
		return nil
	}
	var out []BuildUse
	for _, p := range sortedKeys(r.buildUses) {
		out = append(out, *r.buildUses[p])
	}
	return out
}

// entered remembers that use led to b's file.
func (r *ModuleResolver) entered(b ExportBinding, use *BuildUse) ExportBinding {
	if r.buildFiles != nil && use != nil && b.File != "" && !b.External {
		if r.buildFiles[b.File] == nil {
			r.buildFiles[b.File] = map[string]bool{}
		}
		r.buildFiles[b.File][use.Output] = true
	}
	return b
}

// BuildsOf are the build outputs a NewBuilt resolver reached file through,
// sorted by output, one per source.
func (r *ModuleResolver) BuildsOf(file string) []BuildUse {
	var out []BuildUse
	for _, p := range sortedKeys(r.buildFiles[file]) {
		if u := r.builds[p]; u != nil && !slices.ContainsFunc(out, func(o BuildUse) bool { return o.Source == u.Source }) {
			out = append(out, *u)
		}
	}
	return out
}

// builtOutput is the use of a build output the scan does not hold, during
// a lookup of builtLookup.
func (r *ModuleResolver) builtOutput(p string) *BuildUse {
	if !r.lookingUpBuilds || r.isFile(p) {
		return nil
	}
	if use := r.builds[p]; use != nil || !r.readsSources {
		return use
	}
	if use, ok := r.sourceEntries[p]; ok {
		return use
	}
	return r.compiledInPlace(p)
}

// builtLookup runs one lookup with the build outputs in place and returns
// its result with the use it ended at, recorded; nil when it ended at no
// build output.
func (r *ModuleResolver) builtLookup(lookup func() string) *BuildUse {
	if !r.usesBuilds {
		return nil
	}
	r.lookingUpBuilds, r.foundBuild = true, nil
	source := lookup()
	r.lookingUpBuilds = false
	use := r.foundBuild
	if use == nil || use.Source != source {
		return nil
	}
	r.buildUses[use.Output] = use
	return use
}

// WorkspaceBuildRows lists the rows of the table, in document order.
func WorkspaceBuildRows() []string {
	var out []string
	for _, r := range workspaceBuildRows {
		out = append(out, r.ID)
	}
	return out
}

// SetWorkspaceBuildTagHook installs (or, with nil, removes) the hook every
// branch of the rows reports to. Tests only.
func SetWorkspaceBuildTagHook(hook func(row string)) { workspaceBuildTagHook = hook }
