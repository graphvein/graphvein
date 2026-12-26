package golang

import (
	"path"
	"slices"
	"strings"
)

// ModFile is what the link passes read of a go.mod or go.work: the use
// directories, the required versions and the replaced paths.
type ModFile struct {
	Use      []string
	Require  map[string]string
	Replaced map[string][]ModReplace
}

// ModReplace is one replace directive of a path: the version it is limited
// to (empty: every version) and its target.
type ModReplace struct {
	Version, Target string
}

// ParseModFile reads the use, require and replace directives of a go.mod or
// go.work, single or in blocks. Any other line is skipped.
func ParseModFile(source string) ModFile {
	out := ModFile{Require: map[string]string{}, Replaced: map[string][]ModReplace{}}
	block := ""
	for _, line := range strings.Split(source, "\n") {
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		words := strings.Fields(line)
		if len(words) == 0 {
			continue
		}
		for i := range words {
			words[i] = strings.Trim(words[i], "\"`")
		}
		verb := block
		switch {
		case block != "" && words[0] == ")":
			block = ""
			continue
		case block == "" && len(words) >= 2 && words[1] == "(":
			block = words[0]
			continue
		case block == "":
			verb, words = words[0], words[1:]
		}
		switch verb {
		case "use":
			if len(words) == 1 {
				out.Use = append(out.Use, words[0])
			}
		case "require":
			if len(words) >= 2 {
				out.Require[words[0]] = words[1]
			}
		case "replace":
			arrow := slices.Index(words, "=>")
			if arrow != 1 && arrow != 2 || len(words) <= arrow+1 {
				continue
			}
			r := ModReplace{Target: words[arrow+1]}
			if arrow == 2 {
				r.Version = words[1]
			}
			out.Replaced[words[0]] = append(out.Replaced[words[0]], r)
		}
	}
	return out
}

// ModuleReplaces maps each module path a go.mod or go.work of the
// repository replaces by one of its own module directories to those
// directories, sorted, a directory whose go.mod states the same path left
// out: ModulePaths maps that one.
func ModuleReplaces(sources map[string][]byte, modules map[string]string) map[string][]string {
	out := map[string][]string{}
	for file, source := range sources {
		if name := path.Base(file); name != "go.mod" && name != "go.work" {
			continue
		}
		for module, list := range ParseModFile(string(source)).Replaced {
			for _, r := range list {
				if !r.local() {
					continue
				}
				dir := path.Join(path.Dir(file), r.Target)
				if at, held := modules[dir]; held && at != module && !slices.Contains(out[module], dir) {
					out[module] = append(out[module], dir)
				}
			}
		}
	}
	for _, dirs := range out {
		slices.Sort(dirs)
	}
	return out
}

// local reports a replace by a directory.
func (r ModReplace) local() bool {
	return strings.HasPrefix(r.Target, "./") || strings.HasPrefix(r.Target, "../")
}

// ReplacedImportDirs are the package directories an import path has through
// ModuleReplaces.
func ReplacedImportDirs(replaced map[string][]string, importPath string) []string {
	var out []string
	for module, dirs := range replaced {
		for _, base := range dirs {
			if dir, ok := ModuleImportDir(base, module, importPath); ok {
				out = append(out, dir)
			}
		}
	}
	slices.Sort(out)
	return out
}
