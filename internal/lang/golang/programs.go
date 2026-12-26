package golang

import (
	"path"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Programs maps every non-test Go file to the main packages (by
// directory, sorted) whose import closure holds the file's package,
// through every module of the scanned inventory, by the paths modules state
// and the ones a replace leads to them (ModuleReplaces). Build constraints are not
// read. A file no main package reaches has no entry.
func Programs(files map[string]facts.Facts, modules map[string]string, replaced map[string][]string) map[string][]string {
	imports := map[string]map[string]bool{}
	byDir := map[string][]string{}
	var mains []string
	for file, f := range files {
		if f.Go == nil || strings.HasSuffix(file, "_test.go") {
			continue
		}
		dir := path.Dir(file)
		byDir[dir] = append(byDir[dir], file)
		if imports[dir] == nil {
			imports[dir] = map[string]bool{}
		}
		if f.Package == "main" && !slices.Contains(mains, dir) {
			mains = append(mains, dir)
		}
		for _, imp := range f.Imports {
			for base, module := range modules {
				if to, ok := ModuleImportDir(base, module, imp.Module); ok {
					imports[dir][to] = true
				}
			}
			for _, to := range ReplacedImportDirs(replaced, imp.Module) {
				imports[dir][to] = true
			}
		}
	}
	slices.Sort(mains)
	out := map[string][]string{}
	for _, main := range mains {
		seen := map[string]bool{main: true}
		for queue := []string{main}; len(queue) > 0; queue = queue[1:] {
			for _, file := range byDir[queue[0]] {
				out[file] = append(out[file], main)
			}
			for to := range imports[queue[0]] {
				if !seen[to] {
					seen[to] = true
					queue = append(queue, to)
				}
			}
		}
	}
	return out
}
