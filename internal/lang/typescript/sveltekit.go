package typescript

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/models/lockfile"
	"github.com/graphvein/graphvein/internal/parse"
)

// This file reads the configuration `svelte-kit sync` generates for a
// SvelteKit 2 package (rows SK-1..SK-6 and SK-U of
// docs/lang/typescript-sveltekit.md). A SvelteKit package's tsconfig.json
// extends `./.svelte-kit/tsconfig.json`, which `svelte-kit sync` (and
// `vite dev`/`vite build` through the kit plugin) writes from
// svelte.config.js and never commits: it holds the `$lib` alias and the
// `kit.alias` entries as `paths`, and the program's `include` and
// `exclude`. When the repository pins a SvelteKit release the audit covers
// and the configuration's relevant keys are literal, Graphvein writes the
// same file in memory, exactly as that release writes it, and TS-C1 reads
// it as the parent configuration. Anything else leaves the configuration
// unread, as before, with a sveltekit_config_unread diagnostic naming the
// reason. Audit with the source lines: the T120 task record (internal).

// svelteKitRow is one row of the SvelteKit generated configuration
// contract.
type svelteKitRow struct {
	ID    string
	Claim string
}

// svelteKitRows is the Go side of the contract table, in document order.
var svelteKitRows = []svelteKitRow{
	{"SK-1", "$lib and $lib/* paths to the default library directory"},
	{"SK-2", "$lib and $lib/* paths to a literal kit.files.lib"},
	{"SK-3", "paths k and k/* for a kit.alias entry k"},
	{"SK-4", "paths k/* only for a kit.alias entry k/*"},
	{"SK-5", "paths k only for an entry with a file ending or a k/* sibling"},
	{"SK-6", "the generated compilerOptions, include and exclude of the locked release"},
	{"SK-U", "nothing: the configuration stays unread, sveltekit_config_unread"},
}

// svelteKitTagHook is the test-only hook every branch of the contract
// reports its row to; nil in production.
var svelteKitTagHook func(row string)

func svelteKitTag(row string) {
	if svelteKitTagHook != nil {
		svelteKitTagHook(row)
	}
}

// The audited SvelteKit releases: every 2.x release from 2.0.0 to 2.70.4
// (the latest 2.x release 14 days before the audit). SvelteKit 3 writes
// its configuration elsewhere (`$app/tsconfig`); 1.x and later 2.x
// releases are not audited.
var (
	svelteKitFirst = kitVersion{2, 0, 0}
	svelteKitLast  = kitVersion{2, 70, 4}
)

// svelteKitPackage is the dependency that makes a directory a SvelteKit
// package.
const svelteKitPackage = "@sveltejs/kit"

// viteConfigNames are the configuration files Vite 5 to 7 load, in its
// order (DEFAULT_CONFIG_FILES).
var viteConfigNames = []string{"vite.config.js", "vite.config.mjs", "vite.config.ts", "vite.config.cjs", "vite.config.mts", "vite.config.cts"}

// kitVersion is an exact SvelteKit release.
type kitVersion struct{ major, minor, patch int }

var kitVersionPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func parseKitVersion(s string) (kitVersion, bool) {
	m := kitVersionPattern.FindStringSubmatch(s)
	if m == nil {
		return kitVersion{}, false
	}
	a, _ := strconv.Atoi(m[1])
	b, _ := strconv.Atoi(m[2])
	c, _ := strconv.Atoi(m[3])
	return kitVersion{a, b, c}, true
}

func (v kitVersion) less(o kitVersion) bool {
	if v.major != o.major {
		return v.major < o.major
	}
	if v.minor != o.minor {
		return v.minor < o.minor
	}
	return v.patch < o.patch
}

// atLeast reports v >= major.minor.patch.
func (v kitVersion) atLeast(major, minor, patch int) bool {
	return !v.less(kitVersion{major, minor, patch})
}

func (v kitVersion) String() string { return fmt.Sprintf("%d.%d.%d", v.major, v.minor, v.patch) }

// SvelteKitFile is the reading of one svelte.config or vite config file
// of a SvelteKit package, made from its parse tree.
type SvelteKitFile struct {
	// Unread names why the file is not read; "" when it is.
	Unread string `json:",omitempty"`
	// Svelte is the svelte.config reading; nil for a vite config.
	Svelte *SvelteConfigReading `json:",omitempty"`
	// PluginOptions marks a vite config that may pass options to the
	// sveltekit() plugin (or that does not import it directly): from
	// 2.62.0 those options replace svelte.config.
	PluginOptions string `json:",omitempty"`
}

// SvelteConfigReading is what a literal svelte.config default export
// sets for the keys the generated configuration depends on. A nil
// pointer means the key is absent (SvelteKit's default). It is kept in
// the shared re-index cache, so it holds plain values only.
type SvelteConfigReading struct {
	OutDir        *string      `json:",omitempty"`
	Src           *string      `json:",omitempty"`
	Lib           *string      `json:",omitempty"`
	Routes        *string      `json:",omitempty"`
	ServiceWorker *string      `json:",omitempty"`
	Alias         []AliasEntry `json:",omitempty"`
}

// AliasEntry is one kit.alias property, kept in source order.
type AliasEntry struct{ Key, Value string }

// SvelteKitConfigFiles lists the files the SvelteKit rows parse: the
// svelte.config.js and svelte.config.ts and the Vite config files beside
// each package.json that depends on @sveltejs/kit. The parse trees go to
// ReadSvelteKitFile.
func SvelteKitConfigFiles(sources map[string][]byte) []string {
	var out []string
	for _, dir := range svelteKitDirs(sources) {
		for _, name := range append([]string{"svelte.config.js", "svelte.config.ts"}, viteConfigNames...) {
			p := path.Join(dir, name)
			if _, ok := sources[p]; ok {
				out = append(out, p)
			}
		}
	}
	sort.Strings(out)
	return out
}

// SvelteKitLanguage is the grammar of a configuration file name.
func SvelteKitLanguage(file string) string {
	switch path.Ext(file) {
	case ".ts", ".mts", ".cts":
		return "typescript"
	}
	return "javascript"
}

// svelteKitDirs are the directories with a package.json that declares
// @sveltejs/kit in dependencies or devDependencies.
func svelteKitDirs(sources map[string][]byte) []string {
	var dirs []string
	for p, source := range sources {
		if path.Base(p) != "package.json" || strings.Contains("/"+p, "/node_modules/") {
			continue
		}
		if kitSpec(source) != "" {
			dirs = append(dirs, path.Dir(p))
		}
	}
	sort.Strings(dirs)
	return dirs
}

// kitSpec is the declared @sveltejs/kit range of a package.json, "" when
// it declares none.
func kitSpec(source []byte) string {
	data, err := jsonc(source)
	if err != nil {
		return ""
	}
	v, err := parseJSONValue(data)
	if err != nil {
		return ""
	}
	for _, field := range []string{"dependencies", "devDependencies"} {
		deps, ok := v.get(field)
		if !ok {
			continue
		}
		if spec, ok := deps.str(svelteKitPackage); ok {
			if spec == "" {
				spec = "*"
			}
			return spec
		}
	}
	return ""
}

// ReadSvelteKitFile reads one file SvelteKitConfigFiles listed. A file
// that did not parse, or that tree-sitter reports an error in, is unread.
func ReadSvelteKitFile(file string, root *parse.Node, syntaxError bool, err error) SvelteKitFile {
	switch {
	case err != nil:
		return SvelteKitFile{Unread: fmt.Sprintf("%s was not parsed: %v", file, err)}
	case syntaxError || root == nil:
		return SvelteKitFile{Unread: file + " has a syntax error"}
	}
	if strings.HasPrefix(path.Base(file), "vite.config.") {
		return SvelteKitFile{PluginOptions: vitePluginOptions(root)}
	}
	reading, why := readSvelteConfig(root)
	if why != "" {
		return SvelteKitFile{Unread: file + ": " + why}
	}
	return SvelteKitFile{Svelte: reading}
}

// vitePluginOptions returns why a Vite config may give the sveltekit()
// plugin options of its own ("" when every use of the plugin is a call
// without arguments of a binding imported from @sveltejs/kit/vite).
func vitePluginOptions(root *parse.Node) string {
	var local []string
	for _, statement := range root.Children {
		if statement.Kind != "import_statement" {
			continue
		}
		source := statement.Fields["source"]
		if s, ok := stringLiteral(source); !ok || s != "@sveltejs/kit/vite" {
			continue
		}
		walk(statement, func(n *parse.Node) bool {
			if n.Kind == "import_specifier" {
				name, alias := n.Fields["name"], n.Fields["alias"]
				if name != nil && name.Text == "sveltekit" {
					if alias != nil {
						local = append(local, alias.Text)
					} else {
						local = append(local, name.Text)
					}
				}
			}
			if n.Kind == "namespace_import" {
				local = append(local, "\x00namespace")
			}
			return true
		})
	}
	if len(local) == 0 {
		return "the vite config does not import sveltekit from @sveltejs/kit/vite"
	}
	for _, l := range local {
		if l == "\x00namespace" {
			return "the vite config imports @sveltejs/kit/vite as a namespace"
		}
	}
	why := ""
	walk(root, func(n *parse.Node) bool {
		if why != "" {
			return false
		}
		if n.Kind == "import_statement" {
			return false
		}
		if n.Kind == "call_expression" {
			f := n.Fields["function"]
			if f != nil && f.Kind == "identifier" && contains(local, f.Text) {
				if args := n.Fields["arguments"]; args != nil && len(nonCommentChildren(args)) > 0 {
					why = "the vite config passes options to sveltekit()"
					return false
				}
				// The callee is the one allowed use.
				return false
			}
		}
		if (n.Kind == "identifier" || n.Kind == "shorthand_property_identifier") && contains(local, n.Text) {
			why = "the vite config uses sveltekit other than as sveltekit()"
			return false
		}
		return true
	})
	return why
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// walk visits n and its children depth first while visit returns true.
func walk(n *parse.Node, visit func(*parse.Node) bool) {
	if n == nil || !visit(n) {
		return
	}
	for _, c := range n.Children {
		walk(c, visit)
	}
}

func nonCommentChildren(n *parse.Node) []*parse.Node {
	var out []*parse.Node
	for _, c := range n.Children {
		if c.Kind != "comment" {
			out = append(out, c)
		}
	}
	return out
}

// readSvelteConfig reads the default export of a svelte.config file: an
// object literal, or a top-level const bound to one that the file names
// nowhere else. On the path to the keys the generated configuration reads
// (the root object, `kit`, `kit.files`, `kit.alias`, `kit.typescript`)
// every object must be a literal without spreads, computed keys,
// accessors or repeated keys, and every read value a string literal; the
// values of other keys are not read: an expression evaluated while the
// object literal is built holds no reference to it.
func readSvelteConfig(root *parse.Node) (*SvelteConfigReading, string) {
	var exported []*parse.Node
	consts := map[string]*parse.Node{}
	for _, statement := range root.Children {
		switch statement.Kind {
		case "export_statement":
			if v := statement.Fields["value"]; v != nil {
				exported = append(exported, v)
				continue
			}
			for _, t := range statement.Tokens {
				if t == "default" {
					return nil, "the default export is not an expression"
				}
			}
			walk(statement, func(n *parse.Node) bool {
				if n.Kind == "export_specifier" && strings.Contains(n.Text, "default") {
					exported = append(exported, nil)
				}
				return true
			})
		case "lexical_declaration":
			if !constDeclaration(statement) {
				continue
			}
			for _, d := range statement.Children {
				if d.Kind == "variable_declarator" && d.Fields["name"] != nil && d.Fields["name"].Kind == "identifier" && d.Fields["value"] != nil {
					consts[d.Fields["name"].Text] = d.Fields["value"]
				}
			}
		case "expression_statement":
			if strings.Contains(compact(statement.Text), "module.exports") {
				return nil, "the configuration is exported through module.exports"
			}
		}
	}
	if len(exported) != 1 || exported[0] == nil {
		return nil, "no single `export default` of the configuration"
	}
	value := peelExpression(exported[0])
	if value.Kind == "identifier" {
		bound, ok := consts[value.Text]
		if !ok {
			return nil, "the default export " + value.Text + " is not a top-level const of the file (an imported or computed configuration)"
		}
		if n := references(root, value.Text); n != 2 {
			return nil, "the configuration object " + value.Text + " is referenced elsewhere in the file"
		}
		value = peelExpression(bound)
	}
	if value.Kind != "object" {
		return nil, "the default export is not an object literal (" + value.Kind + ")"
	}
	members, why := literalMembers(value, map[string]bool{"kit": true})
	if why != "" {
		return nil, why
	}
	out := &SvelteConfigReading{}
	kit, ok := members["kit"]
	if !ok {
		return out, ""
	}
	if kit.Kind != "object" {
		return nil, "kit is not an object literal"
	}
	kitMembers, why := literalMembers(kit, map[string]bool{"alias": true, "files": true, "outDir": true, "typescript": true})
	if why != "" {
		return nil, "kit: " + why
	}
	if v, ok := kitMembers["outDir"]; ok {
		s, literal := stringLiteral(v)
		if !literal {
			return nil, "kit.outDir is not a string literal"
		}
		out.OutDir = &s
	}
	if v, ok := kitMembers["typescript"]; ok {
		if v.Kind != "object" {
			return nil, "kit.typescript is not an object literal"
		}
		tsMembers, why := literalMembers(v, map[string]bool{"config": true})
		if why != "" {
			return nil, "kit.typescript: " + why
		}
		if _, ok := tsMembers["config"]; ok {
			return nil, "kit.typescript.config may rewrite the generated configuration"
		}
	}
	if v, ok := kitMembers["files"]; ok {
		if v.Kind != "object" {
			return nil, "kit.files is not an object literal"
		}
		fileMembers, why := literalMembers(v, map[string]bool{"src": true, "lib": true, "routes": true, "serviceWorker": true})
		if why != "" {
			return nil, "kit.files: " + why
		}
		for key, into := range map[string]**string{"src": &out.Src, "lib": &out.Lib, "routes": &out.Routes, "serviceWorker": &out.ServiceWorker} {
			if fv, ok := fileMembers[key]; ok {
				s, literal := stringLiteral(fv)
				if !literal {
					return nil, "kit.files." + key + " is not a string literal"
				}
				*into = &s
			}
		}
	}
	if v, ok := kitMembers["alias"]; ok {
		if v.Kind != "object" {
			return nil, "kit.alias is not an object literal"
		}
		seen := map[string]bool{}
		for _, member := range v.Children {
			if member.Kind == "comment" {
				continue
			}
			if member.Kind != "pair" {
				return nil, "kit.alias has an entry that is not a literal key and value"
			}
			key, keyOK := pairKey(member)
			if !keyOK {
				return nil, "kit.alias has a computed or non-literal key"
			}
			if seen[key] {
				return nil, "kit.alias repeats the key " + key
			}
			seen[key] = true
			if arrayIndex(key) {
				return nil, "kit.alias key " + key + " is an array index (JavaScript orders it first)"
			}
			s, literal := stringLiteral(member.Fields["value"])
			if !literal {
				return nil, "kit.alias." + key + " is not a string literal"
			}
			out.Alias = append(out.Alias, AliasEntry{key, s})
		}
	}
	return out, ""
}

// literalMembers returns the values of the read keys of an object
// literal, refusing the forms that could set a read key unseen: a spread,
// a computed or non-literal key, an accessor or method or shorthand for a
// read key, or a read key written twice.
func literalMembers(obj *parse.Node, read map[string]bool) (map[string]*parse.Node, string) {
	out := map[string]*parse.Node{}
	for _, member := range obj.Children {
		switch member.Kind {
		case "comment":
			continue
		case "spread_element":
			return nil, "a spread may set any key"
		case "pair":
			key, ok := pairKey(member)
			if !ok {
				return nil, "a computed or non-literal key may be any key"
			}
			if !read[key] {
				continue
			}
			if _, dup := out[key]; dup {
				return nil, "the key " + key + " is written twice"
			}
			out[key] = peelExpression(member.Fields["value"])
		case "shorthand_property_identifier":
			if read[member.Text] {
				return nil, "the key " + member.Text + " is a shorthand of a binding"
			}
		case "method_definition":
			name := member.Fields["name"]
			if name == nil || name.Kind != "property_identifier" && name.Kind != "string" {
				return nil, "a computed or non-literal key may be any key"
			}
			key := name.Text
			if s, ok := stringLiteral(name); ok {
				key = s
			}
			if read[key] {
				return nil, "the key " + key + " is a method or accessor"
			}
		default:
			return nil, "an object member of kind " + member.Kind
		}
	}
	return out, ""
}

// pairKey is a pair's literal key: an identifier name or a string literal
// without escapes.
func pairKey(member *parse.Node) (string, bool) {
	key := member.Fields["key"]
	if key == nil {
		return "", false
	}
	switch key.Kind {
	case "property_identifier":
		return key.Text, true
	case "string":
		return stringLiteral(key)
	}
	return "", false
}

var arrayIndexPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)$`)

func arrayIndex(key string) bool {
	if !arrayIndexPattern.MatchString(key) {
		return false
	}
	n, err := strconv.ParseUint(key, 10, 64)
	return err == nil && n < 1<<32-1
}

// references counts the identifier occurrences of name in the file.
func references(root *parse.Node, name string) int {
	n := 0
	walk(root, func(x *parse.Node) bool {
		if (x.Kind == "identifier" || x.Kind == "shorthand_property_identifier" || x.Kind == "shorthand_property_identifier_pattern") && x.Text == name {
			n++
		}
		return true
	})
	return n
}

// svelteKitOutcome is the generated configuration of one package, or why
// it is not read.
type svelteKitOutcome struct {
	dir       string
	generated string
	source    []byte
	unread    string
	rows      []string
}

// svelteKitConfigs computes, for every SvelteKit package, the file
// `svelte-kit sync` writes, from the parsed configuration files, the
// inventory and the lockfile. It records the generated sources in
// r.generated and a sveltekit_config_unread diagnostic for each package
// whose configuration a scanned tsconfig.json or jsconfig.json extends
// but Graphvein does not read.
func (r *ModuleResolver) svelteKitConfigs(files map[string]SvelteKitFile, unread map[string]bool) {
	var outcomes []svelteKitOutcome
	generators := map[string][]string{}
	for _, dir := range svelteKitDirs(r.sources) {
		outcome := r.svelteKitOutcome(dir, files, unread)
		if outcome.unread == "" {
			generators[outcome.generated] = append(generators[outcome.generated], dir)
		}
		outcomes = append(outcomes, outcome)
	}
	for _, outcome := range outcomes {
		dir := outcome.dir
		missing := r.missingExtends(dir)
		if len(missing) == 0 {
			continue
		}
		if outcome.unread == "" && len(generators[outcome.generated]) > 1 {
			outcome.unread = "packages " + strings.Join(generators[outcome.generated], ", ") + " generate the same " + outcome.generated
		}
		if outcome.unread == "" {
			used := false
			for _, m := range missing {
				if m == outcome.generated {
					used = true
				}
			}
			if !used {
				outcome.unread = "the configuration extends " + strings.Join(missing, ", ") + ", not the generated " + outcome.generated
			}
		}
		if outcome.unread != "" {
			svelteKitTag("SK-U")
			r.diagnostics = append(r.diagnostics, contract.Diagnostic{Type: "diagnostic", File: path.Join(dir, "package.json"), Severity: "info", Code: "sveltekit_config_unread",
				Message: fmt.Sprintf("SvelteKit's generated configuration is not read (%s): imports through $lib and kit.alias stay unresolved", outcome.unread)})
			continue
		}
		for _, row := range outcome.rows {
			svelteKitTag(row)
		}
		if r.generated == nil {
			r.generated = map[string][]byte{}
		}
		r.generated[outcome.generated] = outcome.source
	}
}

// missingExtends lists the relative extends targets of the package's own
// tsconfig.json and jsconfig.json that are not in the inventory.
func (r *ModuleResolver) missingExtends(dir string) []string {
	var out []string
	for _, name := range []string{"tsconfig.json", "jsconfig.json"} {
		file := path.Join(dir, name)
		source, ok := r.sources[file]
		if !ok {
			continue
		}
		raw, err := readConfigRaw(file, source)
		if err != nil {
			continue
		}
		for _, ext := range raw.extends {
			if !strings.HasPrefix(ext, "./") && !strings.HasPrefix(ext, "../") {
				continue
			}
			p := path.Clean(path.Join(dir, ext))
			if r.isFile(p) || r.isFile(p+".json") {
				continue
			}
			if !strings.HasSuffix(p, ".json") {
				p += ".json"
			}
			out = append(out, p)
		}
	}
	return out
}

// svelteKitOutcome applies the version gate and the configuration
// reading of one package.
func (r *ModuleResolver) svelteKitOutcome(dir string, files map[string]SvelteKitFile, unread map[string]bool) svelteKitOutcome {
	out := svelteKitOutcome{dir: dir}
	spec := kitSpec(r.sources[path.Join(dir, "package.json")])
	locked, lf, why := lockfile.Locked(r.sources, dir, svelteKitPackage, spec)
	if locked == "" {
		out.unread = "no locked @sveltejs/kit version: " + why
		return out
	}
	v, ok := parseKitVersion(locked)
	if !ok || v.less(svelteKitFirst) || svelteKitLast.less(v) {
		out.unread = fmt.Sprintf("%s locks @sveltejs/kit %s, outside the audited releases %s to %s", lf, locked, svelteKitFirst, svelteKitLast)
		return out
	}
	present := func(p string) (bool, bool) {
		_, scanned := r.sources[p]
		return scanned, unread[p] || r.unreadDir(p, unread)
	}
	// From 2.62.0 `svelte-kit sync` and the plugin read options passed to
	// sveltekit() in the Vite config before svelte.config.
	if v.atLeast(2, 62, 0) {
		for _, name := range viteConfigNames {
			p := path.Join(dir, name)
			scanned, skipped := present(p)
			if skipped {
				out.unread = p + " is on disk but not read"
				return out
			}
			if !scanned {
				continue
			}
			f := files[p]
			if f.Unread != "" {
				out.unread = f.Unread
				return out
			}
			if f.PluginOptions != "" {
				out.unread = p + ": " + f.PluginOptions
				return out
			}
			break
		}
	}
	names := []string{"svelte.config.js"}
	if v.atLeast(2, 23, 0) {
		names = append(names, "svelte.config.ts")
	}
	reading := &SvelteConfigReading{}
	for _, name := range names {
		p := path.Join(dir, name)
		scanned, skipped := present(p)
		if skipped {
			out.unread = p + " is on disk but not read"
			return out
		}
		if !scanned {
			continue
		}
		f, ok := files[p]
		if !ok {
			out.unread = p + " was not parsed"
			return out
		}
		if f.Unread != "" {
			out.unread = f.Unread
			return out
		}
		reading = f.Svelte
		break
	}
	generated, source, rows, why := r.generateSvelteKitConfig(dir, v, reading, unread)
	if why != "" {
		out.unread = why
		return out
	}
	out.generated, out.source, out.rows = generated, source, rows
	return out
}

// unreadDir reports an unread directory entry holding p.
func (r *ModuleResolver) unreadDir(p string, unread map[string]bool) bool {
	for d := path.Dir(p); d != "." && d != "/"; d = path.Dir(d) {
		if unread[d+"/"] {
			return true
		}
	}
	return false
}

// nodePath is a repository path in Node's terms: the package directory
// joined with value (path.resolve against the package as working
// directory), "" when value is absolute or leaves the repository.
func nodePath(dir, value string) string {
	if strings.HasPrefix(value, "/") || strings.Contains(value, "\\") {
		return ""
	}
	p := path.Clean(path.Join(dir, value))
	if p == ".." || strings.HasPrefix(p, "../") {
		return ""
	}
	return p
}

// nodeRelative is Node's path.relative between two repository paths
// (posix): "" when they are equal.
func nodeRelative(from, to string) string {
	split := func(p string) []string {
		if p == "." {
			return nil
		}
		return strings.Split(p, "/")
	}
	a, b := split(from), split(to)
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	var parts []string
	for range a[i:] {
		parts = append(parts, "..")
	}
	parts = append(parts, b[i:]...)
	return strings.Join(parts, "/")
}

// nodeExtname is Node's path.extname.
func nodeExtname(p string) string {
	base := path.Base(p)
	i := strings.LastIndex(base, ".")
	if i <= 0 {
		return ""
	}
	return base[i:]
}

var (
	aliasKeyPattern   = regexp.MustCompile(`^(.+?)(/\*)?$`)
	aliasValuePattern = regexp.MustCompile(`^(.*?)((/\*)|(\.\w+))?$`)
)

// generateSvelteKitConfig writes the configuration release v writes for
// the package (get_tsconfig and get_tsconfig_paths in
// src/core/sync/write_tsconfig.js, the defaults of src/core/config), as
// JSON.stringify(config, null, '\t') prints it. It returns the generated
// file's path, its text and the rows its parts follow.
func (r *ModuleResolver) generateSvelteKitConfig(dir string, v kitVersion, c *SvelteConfigReading, unread map[string]bool) (string, []byte, []string, string) {
	rows := []string{"SK-6"}
	value := func(p *string, fallback string) string {
		if p != nil {
			return *p
		}
		return fallback
	}
	if c.Src != nil && !v.atLeast(2, 29, 0) {
		return "", nil, nil, "kit.files.src is not an option before 2.29.0"
	}
	src := value(c.Src, "src")
	defaultsBase := "src"
	if v.atLeast(2, 29, 0) {
		defaultsBase = src
	}
	resolve := func(name, raw string) (string, string) {
		p := nodePath(dir, raw)
		if p == "" {
			return "", name + " " + strconv.Quote(raw) + " is absolute or outside the repository"
		}
		return p, ""
	}
	outDir, why := resolve("kit.outDir", value(c.OutDir, ".svelte-kit"))
	if why != "" {
		return "", nil, nil, why
	}
	srcPath, why := resolve("kit.files.src", src)
	if why != "" {
		return "", nil, nil, why
	}
	libPath, why := resolve("kit.files.lib", value(c.Lib, path.Join(defaultsBase, "lib")))
	if why != "" {
		return "", nil, nil, why
	}
	routesPath, why := resolve("kit.files.routes", value(c.Routes, path.Join(defaultsBase, "routes")))
	if why != "" {
		return "", nil, nil, why
	}
	swPath, why := resolve("kit.files.serviceWorker", value(c.ServiceWorker, path.Join(defaultsBase, "service-worker")))
	if why != "" {
		return "", nil, nil, why
	}
	rel := func(p string) string { return nodeRelative(outDir, p) }

	// paths (get_tsconfig_paths): kit.alias, then $lib when the library
	// directory exists (a scanned file or an unread entry below it).
	type entry struct{ key, value string }
	alias := append([]AliasEntry(nil), c.Alias...)
	if r.dirExists(libPath, unread) {
		libValue := nodeRelative(dir, libPath)
		replaced := false
		for i := range alias {
			if alias[i].Key == "$lib" {
				alias[i].Value, replaced = libValue, true
			}
		}
		if !replaced {
			alias = append(alias, AliasEntry{"$lib", libValue})
		}
		if c.Lib != nil {
			rows = append(rows, "SK-2")
		} else {
			rows = append(rows, "SK-1")
		}
	}
	has := map[string]bool{}
	for _, a := range alias {
		has[a.Key] = true
	}
	var paths []entry
	set := func(key, target string) {
		for i := range paths {
			if paths[i].key == key {
				paths[i].value = target
				return
			}
		}
		paths = append(paths, entry{key, target})
	}
	for _, a := range alias {
		keyMatch := aliasKeyPattern.FindStringSubmatch(a.Key)
		if keyMatch == nil {
			return "", nil, nil, "kit.alias has an invalid key " + strconv.Quote(a.Key)
		}
		valueMatch := aliasValuePattern.FindStringSubmatch(a.Value)
		if valueMatch == nil {
			return "", nil, nil, "kit.alias has an invalid value " + strconv.Quote(a.Value)
		}
		trimmed := strings.TrimSuffix(a.Value, "/*")
		target := nodePath(dir, trimmed)
		if target == "" {
			return "", nil, nil, "kit.alias." + a.Key + " is absolute or outside the repository"
		}
		relPath := rel(target)
		if v.atLeast(2, 5, 9) && !strings.HasPrefix(relPath, "..") {
			relPath = "./" + relPath
		}
		userEntry := a.Key != "$lib"
		if keyMatch[2] != "" {
			set(a.Key, relPath+"/*")
			if userEntry {
				rows = append(rows, "SK-4")
			}
			continue
		}
		set(a.Key, relPath)
		if valueMatch[4] == "" && !has[a.Key+"/*"] {
			set(a.Key+"/*", relPath+"/*")
			if userEntry {
				rows = append(rows, "SK-3")
			}
		} else if userEntry {
			rows = append(rows, "SK-5")
		}
	}
	if v.atLeast(2, 26, 0) {
		set("$app/types", "./types/index.d.ts")
	}

	// include
	var include []string
	seen := map[string]bool{}
	add := func(s string) {
		if !seen[s] {
			seen[s] = true
			include = append(include, s)
		}
	}
	add("ambient.d.ts")
	if v.atLeast(2, 63, 0) {
		add("env.d.ts")
	}
	add("non-ambient.d.ts")
	add("./types/**/$types.d.ts")
	if v == (kitVersion{2, 5, 2}) {
		add(rel(path.Join(dir, "svelte.config.js")))
	}
	add(rel(path.Join(dir, "vite.config.js")))
	add(rel(path.Join(dir, "vite.config.ts")))
	srcBase := path.Join(dir, "src")
	if v.atLeast(2, 51, 0) {
		srcBase = srcPath
	}
	for _, d := range []string{routesPath, libPath, srcBase} {
		relative := nodeRelative(srcBase, d)
		if relative != "" && !strings.HasPrefix(relative, "..") {
			continue
		}
		for _, ext := range []string{"js", "ts", "svelte"} {
			add(rel(d + "/**/*." + ext))
		}
	}
	folders := []string{"tests"}
	if v.atLeast(2, 51, 0) {
		folders = []string{"test", "tests"}
	}
	for _, folder := range folders {
		for _, ext := range []string{"js", "ts", "svelte"} {
			add(rel(path.Join(dir, folder) + "/**/*." + ext))
		}
	}

	// exclude
	exclude := []string{rel(path.Join(dir, "node_modules") + "/**")}
	serviceWorker := "basic"
	switch {
	case v.atLeast(2, 5, 26):
		serviceWorker = "globs"
	case v.atLeast(2, 5, 3):
	case v.atLeast(2, 2, 0):
		serviceWorker = "none"
	}
	if serviceWorker != "none" {
		if nodeExtname(swPath) != "" {
			exclude = append(exclude, rel(swPath))
		} else {
			for _, ext := range []string{"js", "ts", "d.ts"} {
				exclude = append(exclude, rel(swPath+"."+ext))
				if serviceWorker == "globs" {
					exclude = append(exclude, rel(swPath+"/**/*."+ext))
				}
			}
		}
	}

	var b bytes.Buffer
	str := func(s string) string {
		var out bytes.Buffer
		e := json.NewEncoder(&out)
		e.SetEscapeHTML(false)
		_ = e.Encode(s)
		return strings.TrimSuffix(out.String(), "\n")
	}
	list := func(indent string, items []string) string {
		var l bytes.Buffer
		l.WriteString("[\n")
		for i, s := range items {
			l.WriteString(indent + "\t" + str(s))
			if i < len(items)-1 {
				l.WriteString(",")
			}
			l.WriteString("\n")
		}
		l.WriteString(indent + "]")
		return l.String()
	}
	b.WriteString("{\n\t\"compilerOptions\": {\n\t\t\"paths\": ")
	if len(paths) == 0 {
		b.WriteString("{}")
	} else {
		b.WriteString("{\n")
		for i, p := range paths {
			b.WriteString("\t\t\t" + str(p.key) + ": " + list("\t\t\t", []string{p.value}))
			if i < len(paths)-1 {
				b.WriteString(",")
			}
			b.WriteString("\n")
		}
		b.WriteString("\t\t}")
	}
	b.WriteString(",\n\t\t\"rootDirs\": " + list("\t\t", []string{rel(dir), "./types"}))
	b.WriteString(",\n\t\t\"verbatimModuleSyntax\": true,\n\t\t\"isolatedModules\": true")
	b.WriteString(",\n\t\t\"lib\": " + list("\t\t", []string{"esnext", "DOM", "DOM.Iterable"}))
	b.WriteString(",\n\t\t\"moduleResolution\": \"bundler\",\n\t\t\"module\": \"esnext\",\n\t\t\"noEmit\": true,\n\t\t\"target\": \"esnext\"")
	if v.atLeast(2, 56, 0) && !v.atLeast(2, 66, 0) {
		b.WriteString(",\n\t\t\"types\": " + list("\t\t", []string{"node"}))
	}
	b.WriteString("\n\t},\n\t\"include\": " + list("\t", include))
	b.WriteString(",\n\t\"exclude\": " + list("\t", exclude))
	b.WriteString("\n}")
	return path.Join(outDir, "tsconfig.json"), b.Bytes(), rows, ""
}

// dirExists reports that the inventory, or the scanner's unread entries,
// hold something below dir (fs.existsSync of the directory on a checkout).
func (r *ModuleResolver) dirExists(dir string, unread map[string]bool) bool {
	if unread[dir+"/"] {
		return true
	}
	prefix := dir + "/"
	if dir == "." {
		prefix = ""
	}
	for _, f := range r.inventory {
		if strings.HasPrefix(f, prefix) {
			return true
		}
	}
	for p := range unread {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}
