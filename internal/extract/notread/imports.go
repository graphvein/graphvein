package notread

import (
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/javabuild"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// This file finds the files that import a library of the framework table (rows
// FN-I1 to FN-I5 of docs/extract/frameworks-not-read.md): a declaration says
// that a library may be used, an import where. A package with many parts, such
// as effect or electron, is named only by the parts that are imported.

// EvidenceImport marks an entry of a file that imports the package.
const EvidenceImport = "import"

// ImportRows are the rows of the table "Found by an import", in table order.
var ImportRows = []string{"FN-I1", "FN-I2", "FN-I3", "FN-I4", "FN-I5", "FN-I6", "FN-I7"}

// ImportInput is what the import pass reads: the retained sources, the Python
// facts for the module behind a package, and the `imports` edges the language
// linkers made, which name packages outside the repository.
type ImportInput struct {
	Sources map[string][]byte
	Python  map[string]facts.Facts
	Edges   [][]contract.Edge
	// MessagesRead are the files of whose Electron messages every channel was
	// read (row FN-I7).
	MessagesRead map[string]bool
}

// imported is one import: a module, and for npm the text that may name its
// exports.
type imported struct{ ecosystem, module string }

// LinkImports returns the entries of the files that import a library of the
// table, and one info diagnostic per file.
func LinkImports(in ImportInput) ([]contract.Diagnostic, map[string][]Entry) {
	declaredBy, own := declarations(in.Sources)
	external := externalImports(in.Edges)
	entries := map[string][]Entry{}
	files := make([]string, 0, len(in.Sources))
	for f := range in.Sources {
		files = append(files, f)
	}
	sort.Strings(files)
	declaredOnly := map[string][]Entry{}
	var diags []contract.Diagnostic
	for _, file := range files {
		var list []imported
		source := ""
		if scriptFile.MatchString(file) {
			source = string(in.Sources[file])
			for _, m := range scriptModules(source) {
				name := npmPackage(m)
				_, builtin := strings.CutPrefix(m, "node:")
				builtin = builtin || strings.HasPrefix(m, "bun:")
				if own[name] || !builtin && !external[file]["npm:"+name] && declaringManifest(declaredBy, ecosystemNPM, name, file) == "" {
					// A path alias, or a package nothing declares.
					tag("FN-I2")
					continue
				}
				list = append(list, imported{ecosystemNPM, m})
			}
		} else {
			for _, i := range in.Python[file].Imports {
				top, _, _ := strings.Cut(i.Module, ".")
				if external[file]["pypi:"+top] || external[file]["python-stdlib:"+top] {
					list = append(list, imported{ecosystemPython, i.Module})
				}
			}
			for name := range external[file] {
				if registry, module, _ := strings.Cut(name, ":"); registry == ecosystemGo || registry == ecosystemCargo || registry == "java" {
					if registry == "java" {
						registry = ecosystemMaven
					}
					list = append(list, imported{registry, module})
				}
			}
		}
		found, modelsOnly := matchImports(list, source, func(ecosystem, table string) string {
			return declaringManifest(declaredBy, ecosystem, table, file)
		})
		if in.MessagesRead[file] {
			found = slices.DeleteFunc(found, func(e Entry) bool {
				if e.Area == AreaMessages {
					tag("FN-I7")
				}
				return e.Area == AreaMessages
			})
		}
		for _, e := range modelsOnly {
			m := declaringManifest(declaredBy, ecosystemNPM, e.Package, file)
			if m != "" && testscope.Classify(file, testscope.Rules{}) != testscope.Test && !slices.Contains(declaredOnly[m], e) {
				declaredOnly[m] = append(declaredOnly[m], e)
			}
		}
		if len(found) == 0 {
			continue
		}
		entries[file] = found
		diags = append(diags, contract.Diagnostic{Type: "diagnostic", File: file, Severity: "info", Code: Code,
			Message: usesMessage(file, "uses", found)})
	}
	for _, m := range slices.Sorted(maps.Keys(declaredOnly)) {
		sortEntries(declaredOnly[m])
		entries[m] = declaredOnly[m]
		diags = append(diags, contract.Diagnostic{Type: "diagnostic", File: m, Severity: "info", Code: Code, Message: usesMessage(m, "declares", declaredOnly[m])})
	}
	return diags, entries
}

func usesMessage(file, verb string, list []Entry) string {
	names := []string{}
	for _, e := range list {
		if n := fmt.Sprintf("%s (%s)", e.Framework, areaWords[e.Area]); !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	return file + " " + verb + " " + strings.Join(names, ", ") + ". Graphvein doesn't read what the code does with it."
}

var scriptFile = regexp.MustCompile(`\.(?:[mc]?[jt]s|[jt]sx|vue|svelte|astro)$`)

// matchImports is the table's entries for a file's imports, one per package
// and area. modelsOnly are the libraries of which the file only defines tables:
// they belong to the manifest that declares them.
func matchImports(list []imported, source string, manifest func(ecosystem, table string) string) (out, modelsOnly []Entry) {
	if len(list) == 0 {
		return nil, nil
	}
	reader := slices.ContainsFunc(list, func(i imported) bool { return readClient(i) })
	seen := map[[2]string]bool{}
	for _, f := range Frameworks {
		key := [2]string{f.Package, f.Area}
		if seen[key] {
			continue
		}
		for _, i := range list {
			if i.ecosystem != f.Ecosystem || !f.importedBy(i.module, source) {
				continue
			}
			if f.Driver && reader {
				tag("FN-I4")
				continue
			}
			if calls := queryCalls[f.Label]; f.Area == AreaQueries && calls != nil && !queriesIn(source, calls) {
				// The file defines tables, which are read.
				tag("FN-I6")
				modelsOnly = append(modelsOnly, Entry{Package: f.Package, Framework: f.Label, Area: f.Area})
				break
			}
			seen[key] = true
			tag(f.ID)
			if f.Modules != "" && strings.Contains(f.Modules, "#") {
				tag("FN-I3")
			} else {
				tag("FN-I1")
			}
			out = append(out, Entry{Package: f.Package, Framework: f.Label, Area: f.Area, Evidence: EvidenceImport, Manifest: manifest(f.Ecosystem, f.Package)})
			break
		}
	}
	sortEntries(out)
	return out, modelsOnly
}

// queryCalls are, for a library whose tables are read, the calls that send a
// query, and the types a query goes through (row FN-I6).
var queryCalls = map[string]*regexp.Regexp{
	"Sequelize": regexp.MustCompile(`\.\s*(?:findAll|findOne|findByPk|findAndCountAll|findOrCreate|findOrBuild|findCreateFind|bulkCreate|upsert|destroy|restore|truncate|increment|decrement|aggregate|query)\s*(?:<[^>()]*>)?\s*\(|\.\s*(?:update|create)\s*\(\s*\{`),
	"TypeORM":   regexp.MustCompile(`\b(?:getRepository|getMongoRepository|getTreeRepository|getCustomRepository|createQueryBuilder|InjectRepository|InjectEntityManager|findOneBy|findOneByOrFail|findOneOrFail|findBy|findAndCount|findAndCountBy)\s*(?:<[^>()]*>)?\s*\(|\.\s*query\s*(?:<[^>()]*>)?\s*\(|\b(?:Tree|Mongo)?Repository\s*<`),
}

var typeormMigration = regexp.MustCompile(`\bMigrationInterface\b`)

func queriesIn(source string, calls *regexp.Regexp) bool {
	if typeormMigration.MatchString(source) {
		return false
	}
	for _, at := range calls.FindAllStringIndex(source, -1) {
		if !commented(source, at[0]) {
			return true
		}
	}
	return false
}

// importedBy reports an import of the row's framework that no reader reads.
func (f Framework) importedBy(module, source string) bool {
	if f.Area == AreaQueries && isRead(f.Ecosystem, f.Package+"#queries") {
		return false
	}
	for _, m := range f.modules() {
		base, exports, some := strings.Cut(m, "#")
		if !below(f.Ecosystem, base, module) {
			continue
		}
		if f.Area != AreaQueries && isRead(f.Ecosystem, module) {
			continue
		}
		if !some {
			if isRead(f.Ecosystem, base) && f.Area != AreaQueries {
				continue
			}
			return true
		}
		for _, name := range strings.Split(exports, ",") {
			if isRead(f.Ecosystem, base+"#"+name) || isRead(f.Ecosystem, base) {
				continue
			}
			if module == base+"/"+name || module == base && namesExport(source, name) {
				return true
			}
		}
	}
	return false
}

// modules are the imports that show the row's framework.
func (f Framework) modules() []string {
	switch f.Modules {
	case "-":
		return nil
	case "":
		switch f.Ecosystem {
		case ecosystemMaven, ecosystemComposer:
			return nil
		case ecosystemPython:
			return []string{strings.ReplaceAll(f.Package, "-", "_")}
		}
		return []string{f.Package}
	}
	return strings.Fields(f.Modules)
}

// below reports whether module is base or lies below it.
func below(ecosystem, base, module string) bool {
	if start, ok := strings.CutSuffix(base, "*"); ok {
		if ecosystem == ecosystemCargo {
			return strings.HasPrefix(strings.ReplaceAll(module, "_", "-"), start)
		}
		return strings.HasPrefix(module, start)
	}
	separator := "/"
	switch ecosystem {
	case ecosystemPython, ecosystemMaven:
		separator = "."
	case ecosystemCargo:
		// Cargo writes a crate's name with "_" in code.
		return strings.ReplaceAll(module, "_", "-") == strings.ReplaceAll(base, "_", "-")
	}
	return module == base || strings.HasPrefix(module, base+separator)
}

// namesExport reports the name of an export in a file that imports its module,
// outside a line comment.
func namesExport(source, name string) bool {
	for from := 0; ; {
		i := strings.Index(source[from:], name)
		if i < 0 {
			return false
		}
		at := from + i
		end := at + len(name)
		if (at == 0 || !wordByte(source[at-1])) && (end == len(source) || !wordByte(source[end])) && !commented(source, at) {
			return true
		}
		from = end
	}
}

func wordByte(c byte) bool {
	return c == '_' || c == '$' || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// commented reports a place behind "//" on its line or on a line of a block
// comment.
func commented(source string, at int) bool {
	// A line longer than this is a bundle's, which has no line comments.
	line := source[max(0, at-1000):at]
	line = line[strings.LastIndexByte(line, '\n')+1:]
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "*") || strings.HasPrefix(trimmed, "/*") {
		return true
	}
	i := strings.Index(line, "//")
	return i == 0 || i > 0 && line[i-1] != ':'
}

// scriptModules are the bare modules a script loads at run time: import and
// export declarations but those of types alone, require(...) and import(...).
func scriptModules(source string) []string {
	var out []string
	for i := 0; i < len(source); i++ {
		quote := source[i]
		if quote != '"' && quote != '\'' {
			continue
		}
		before := strings.TrimRight(source[max(0, i-32):i], " \t\r\n")
		word, call := strings.CutSuffix(before, "(")
		word = strings.TrimRight(word, " \t\r\n")
		at := i - (len(source[max(0, i-32):i]) - len(word))
		keyword := ""
		for _, k := range []string{"from", "import", "require"} {
			if strings.HasSuffix(word, k) && (len(word) == len(k) || !wordByte(word[len(word)-len(k)-1]) && word[len(word)-len(k)-1] != '.') {
				keyword = k
			}
		}
		if keyword == "" || call && keyword == "from" || !call && keyword == "require" {
			continue
		}
		end := strings.IndexAny(source[i+1:min(len(source), i+200)], "\"'\n")
		if end < 0 || source[i+1+end] != quote {
			continue
		}
		module := source[i+1 : i+1+end]
		i += end + 1
		if module == "" || strings.ContainsAny(module[:1], "./#~") || strings.ContainsAny(module, " ${}") || commented(source, at) || keyword == "from" && typesOnly(source[:at-len("from")]) {
			continue
		}
		if !slices.Contains(out, module) {
			out = append(out, module)
		}
	}
	return out
}

var declarationStart = regexp.MustCompile(`(?:^|[\n;}])\s*(?:import|export)\b\s*([^;]*)$`)

// typesOnly reports a declaration that loads nothing at run time: `import type
// ...`, or a list in which every name is a type. before ends at "from".
func typesOnly(before string) bool {
	before = before[max(0, len(before)-4096):]
	if i := strings.LastIndex(before, "import"); i >= 0 {
		if j := strings.LastIndex(before, "export"); j > i {
			i = j
		}
		before = before[max(0, i-1):]
	}
	m := declarationStart.FindStringSubmatch(before)
	if m == nil {
		return false
	}
	clause := strings.TrimSpace(m[1])
	if rest, ok := strings.CutPrefix(clause, "type"); ok && rest != "" && !wordByte(rest[0]) && !strings.HasPrefix(strings.TrimSpace(rest), ",") {
		return true
	}
	if !strings.HasPrefix(clause, "{") || !strings.HasSuffix(clause, "}") {
		return false
	}
	names := 0
	for _, name := range strings.Split(clause[1:len(clause)-1], ",") {
		if name = strings.TrimSpace(name); name == "" {
			continue
		}
		if names++; !strings.HasPrefix(name, "type ") {
			return false
		}
	}
	return names > 0
}

func npmPackage(module string) string {
	parts := strings.SplitN(module, "/", 3)
	if strings.HasPrefix(module, "@") && len(parts) > 1 {
		return parts[0] + "/" + parts[1]
	}
	return parts[0]
}

// externalImports are, per file, the packages outside the repository its
// `imports` edges name.
func externalImports(lists [][]contract.Edge) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	add := func(e *contract.Edge) {
		if e.Kind != "imports" || !strings.HasPrefix(e.Target, "external:") {
			return
		}
		_, file, _, err := contract.ParseIdentity(e.Source)
		if err != nil {
			return
		}
		_, _, name, err := contract.ParseIdentity(e.Target)
		if err != nil {
			return
		}
		if out[file] == nil {
			out[file] = map[string]bool{}
		}
		out[file][name] = true
	}
	for _, edges := range lists {
		for i := range edges {
			add(&edges[i])
		}
	}
	return out
}

// declarations are, per ecosystem and package of the table, the manifests that
// declare it, and the names of the repository's own npm packages.
func declarations(sources map[string][]byte) (declaredBy map[string]map[string][]string, own map[string]bool) {
	declaredBy, own = map[string]map[string][]string{}, ownPackages(sources)
	files := make([]string, 0, 16)
	for f := range sources {
		switch base := path.Base(f); {
		case base == "package.json", base == "pyproject.toml", base == "go.mod", base == "Cargo.toml", strings.HasPrefix(base, "requirements") && strings.HasSuffix(base, ".txt"):
			files = append(files, f)
		}
	}
	sort.Strings(files)
	for _, f := range files {
		source := string(sources[f])
		ecosystem, names, _, ok := declared(f, source, &javabuild.Model{})
		if !ok {
			continue
		}
		if declaredBy[ecosystem] == nil {
			declaredBy[ecosystem] = map[string][]string{}
		}
		for _, n := range names {
			if ecosystem == ecosystemPython {
				n = normalizePython(n)
			}
			declaredBy[ecosystem][n] = append(declaredBy[ecosystem][n], f)
		}
	}
	return declaredBy, own
}

// declaringManifest is the nearest manifest at or above a file that declares a
// package of the table.
func declaringManifest(declaredBy map[string]map[string][]string, ecosystem, table, file string) string {
	best := ""
	consider := func(manifests []string) {
		for _, m := range manifests {
			dir := path.Dir(m)
			if (dir == "." || strings.HasPrefix(file, dir+"/")) && (best == "" || len(dir) > len(path.Dir(best))) {
				best = m
			}
		}
	}
	if ecosystem == ecosystemNPM && !strings.HasSuffix(table, "*") {
		consider(declaredBy[ecosystem][table])
		return best
	}
	for name, manifests := range declaredBy[ecosystem] {
		if matches(ecosystem, table, name) {
			consider(manifests)
		}
	}
	return best
}

// readClient reports an import of a library whose use of tables is read and
// that takes a driver of the table.
func readClient(i imported) bool {
	switch i.ecosystem {
	case ecosystemNPM:
		return ReadClient("npm:" + npmPackage(i.module))
	case ecosystemPython:
		top, _, _ := strings.Cut(i.module, ".")
		return ReadClient("pypi:" + top)
	}
	return false
}

// ownPackages are the names of the npm packages the repository holds: a
// dependency on one of them is the project's own code (row FN-I2).
func ownPackages(sources map[string][]byte) map[string]bool {
	out := map[string]bool{}
	for f, source := range sources {
		if path.Base(f) == "package.json" {
			if name := packageName(string(source)); name != "" {
				out[name] = true
			}
		}
	}
	return out
}

// packageName is the name a package.json gives its own package.
func packageName(source string) string {
	var doc struct {
		Name string `json:"name"`
	}
	if json.Unmarshal([]byte(source), &doc) != nil {
		return ""
	}
	return doc.Name
}
