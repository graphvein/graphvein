package clients

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Which modules run together (rows IW-1 to IW-U of docs/extract/clients.md):
// an interceptor registered at the top level of a module is there only when
// the module is loaded.

// importGraph are the static imports of the production modules, reversed.
func (r *resolver) importGraph() map[string][]string {
	if r.importedBy != nil {
		return r.importedBy
	}
	r.importedBy = map[string][]string{}
	add := func(file, spec string) {
		to := r.modules.Resolve(r.resolveAs(file, spec), spec).File
		if to != "" && to != file && !slices.Contains(r.importedBy[to], file) {
			r.importedBy[to] = append(r.importedBy[to], file)
		}
	}
	for _, file := range facts.Paths(r.files) {
		if testscope.Classify(file, r.woRules) == testscope.Test || r.unparsed[file] {
			continue
		}
		switch {
		case auditedJS(file):
			f := r.files[file]
			for _, i := range f.Imports {
				if !i.TypeOnly {
					add(file, i.Module)
				}
			}
			for _, c := range f.ExportClauses {
				if c.Module != "" && !c.TypeOnly {
					add(file, c.Module)
				}
			}
			if strings.Contains(r.source(file).src, "require") {
				for _, st := range r.source(file).imports() {
					if st.require >= 0 {
						add(file, st.spec)
					}
				}
			}
		case scriptExtensions[path.Ext(file)]:
			src := r.source(file).src
			blocks, _ := scriptBlocks(src, path.Ext(file) == ".astro")
			for _, b := range blocks {
				text := src[b[0]:b[1]]
				for _, st := range r.texts.importsOf(r.texts.text(text).code, text) {
					if !st.typeOnly {
						add(file, st.spec)
					}
				}
			}
		}
	}
	return r.importedBy
}

// importersOf are the modules whose static imports reach a file.
func (r *resolver) importersOf(file string) map[string]bool {
	if out, ok := r.importers[file]; ok {
		return out
	}
	graph := r.importGraph()
	out := map[string]bool{}
	pending := []string{file}
	for len(pending) > 0 {
		f := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		for _, by := range graph[f] {
			if !out[by] {
				out[by] = true
				pending = append(pending, by)
			}
		}
	}
	if r.importers == nil {
		r.importers = map[string]map[string]bool{}
	}
	r.importers[file] = out
	return out
}

var (
	entryOption = regexp.MustCompile(`\b(?:entry|input|main|browser|entryPoints)\b["']?\s*:\s*`)
	entryName   = regexp.MustCompile(`["'` + "`" + `]([^"'` + "`" + `\n]+)["'` + "`" + `]`)
	entryConfig = regexp.MustCompile(`^(?:vite|webpack|rspack|rollup|rolldown|vue|esbuild|tsup|tsdown|rsbuild|farm)[\w.-]*\.[cm]?[jt]s$|^(?:angular|workspace|project|\.angular-cli)\.json$`)
)

// entries are the modules that a page loads or a bundler configuration
// names as its entry, and the entry the command lines of Create React App and
// Vue build without naming it.
func (r *resolver) entries() []string {
	if r.entryFiles != nil {
		return r.entryFiles
	}
	seen := map[string]bool{}
	add := func(p string) {
		if _, ok := r.files[p]; ok {
			seen[p] = true
		}
	}
	for _, p := range r.pageBases().pages {
		for _, s := range p.scripts {
			add(s)
		}
	}
	for file := range r.parsedSources() {
		dir := path.Dir(file)
		if path.Base(file) == "package.json" {
			if src := r.source(file).src; strings.Contains(src, `"react-scripts"`) || strings.Contains(src, `"@vue/cli-service"`) {
				for _, name := range []string{"src/index", "src/main"} {
					for _, ext := range []string{".js", ".jsx", ".ts", ".tsx"} {
						add(path.Join(dir, name+ext))
					}
				}
			}
			continue
		}
		if !entryConfig.MatchString(path.Base(file)) {
			continue
		}
		src := r.source(file).src
		for _, m := range entryOption.FindAllStringIndex(src, -1) {
			// The value ends with its line, or with the bracket it opens.
			rest := src[m[1]:min(len(src), m[1]+4000)]
			end := strings.IndexByte(rest, '\n')
			if rest != "" && (rest[0] == '{' || rest[0] == '[') {
				end = strings.IndexByte(rest, map[byte]byte{'{': '}', '[': ']'}[rest[0]])
			}
			if end >= 0 {
				rest = rest[:end]
			}
			for _, name := range entryName.FindAllStringSubmatch(rest, -1) {
				for _, ext := range []string{"", ".js", ".jsx", ".ts", ".tsx"} {
					add(path.Join(dir, name[1]+ext))
				}
			}
		}
	}
	r.entryFiles = make([]string, 0, len(seen))
	for f := range seen {
		r.entryFiles = append(r.entryFiles, f)
	}
	slices.Sort(r.entryFiles)
	return r.entryFiles
}

var requestManager = regexp.MustCompile(`^interceptors\s*(?:\?\.|\.)\s*request\b`)
var requestUse = regexp.MustCompile(`^interceptors\s*(?:\?\.|\.)\s*request\s*(?:\?\.|\.)\s*use\s*(?:\?\.)?\(`)

// removesInterceptors reports a production use of `interceptors.request`
// other than `.use(…)`: `eject(…)`, `clear()`, or the manager handed on.
func (r *resolver) removesInterceptors() bool {
	if r.removes != nil {
		return *r.removes
	}
	removes := false
	for file := range r.parsedSources() {
		if removes || !auditedJS(file) && !scriptExtensions[path.Ext(file)] || testscope.Classify(file, r.woRules) == testscope.Test || !strings.Contains(r.source(file).src, "interceptors") {
			continue
		}
		code := r.source(file).text().code
		for _, at := range auditName.in(r.texts, code) {
			rest := code[at[0]:min(len(code), at[0]+200)]
			if requestManager.MatchString(rest) && !requestUse.MatchString(rest) {
				removes = true
				break
			}
		}
	}
	r.removes = &removes
	return removes
}
