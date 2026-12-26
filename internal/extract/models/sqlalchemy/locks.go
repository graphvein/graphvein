package sqlalchemy

import (
	"path"
	"regexp"
	"strings"
)

// This file answers, from the lock file a repository commits, whether a
// library can hold a mapped_column at all: only one that depends on
// SQLAlchemy or SQLModel, directly or through its dependencies, can
// (row SA-M10).

var (
	uvPackage     = regexp.MustCompile(`(?m)^\[\[package\]\]\s*$`)
	uvName        = regexp.MustCompile(`(?m)^name = "([^"]+)"`)
	uvDependency  = regexp.MustCompile(`\{ name = "([^"]+)"`)
	poetryParts   = regexp.MustCompile(`(?m)^\[package\.(dependencies|extras)\]\s*$`)
	poetryRequire = regexp.MustCompile(`(?m)^"?([A-Za-z0-9][A-Za-z0-9._-]*)"? = `)
)

// lockedDependencies reads the packages of a uv.lock or poetry.lock with
// the packages each may install, extras included; nil for another file.
func lockedDependencies(name, data string) map[string][]string {
	if name != "uv.lock" && name != "poetry.lock" {
		return nil
	}
	out := map[string][]string{}
	for _, block := range uvPackage.Split(data, -1)[1:] {
		m := uvName.FindStringSubmatch(block)
		if m == nil {
			return nil
		}
		pkg := normalPackage(m[1])
		deps := out[pkg]
		if deps == nil {
			deps = []string{}
		}
		if name == "uv.lock" {
			for _, d := range uvDependency.FindAllStringSubmatch(block, -1) {
				deps = append(deps, normalPackage(d[1]))
			}
		} else {
			for _, at := range poetryParts.FindAllStringSubmatchIndex(block, -1) {
				part := block[at[1]:]
				if end := strings.Index(part, "\n["); end >= 0 {
					part = part[:end]
				}
				if block[at[2]:at[3]] == "extras" {
					// An extra lists requirements in strings.
					for _, r := range regexp.MustCompile(`"([A-Za-z0-9][A-Za-z0-9._-]*)`).FindAllStringSubmatch(part, -1) {
						deps = append(deps, normalPackage(r[1]))
					}
					continue
				}
				for _, r := range poetryRequire.FindAllStringSubmatch(part, -1) {
					deps = append(deps, normalPackage(r[1]))
				}
			}
		}
		out[pkg] = deps
	}
	return out
}

func normalPackage(name string) string {
	return strings.ToLower(strings.NewReplacer("_", "-", ".", "-").Replace(name))
}

// libraryWithoutColumns reports that the library a canonical name comes
// from is locked and that nothing it installs is SQLAlchemy or SQLModel, by
// the nearest lock file of file. The library is the package named like the
// import's first segment; a dependency missing from the lock file leaves
// the answer open.
func (l *linker) libraryWithoutColumns(file, canonical string) bool {
	pkg := normalPackage(strings.SplitN(canonical, ".", 2)[0])
	key := path.Dir(file) + "#" + pkg
	if v, ok := l.noColumnLibs[key]; ok {
		return v
	}
	if l.noColumnLibs == nil {
		l.noColumnLibs = map[string]bool{}
	}
	answer := false
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		found := false
		for _, name := range l.files(dir) {
			locked := lockedDependencies(name, string(l.in.Sources[path.Join(dir, name)]))
			if locked == nil {
				continue
			}
			found = true
			answer = withoutColumns(locked, pkg)
		}
		if found || dir == "." || dir == "/" || dir == "" {
			break
		}
	}
	l.noColumnLibs[key] = answer
	return answer
}

func withoutColumns(locked map[string][]string, pkg string) bool {
	seen := map[string]bool{}
	list := []string{pkg}
	for len(list) > 0 {
		p := list[0]
		list = list[1:]
		if seen[p] {
			continue
		}
		seen[p] = true
		deps, ok := locked[p]
		if !ok || p == "sqlalchemy" || p == "sqlmodel" {
			return false
		}
		list = append(list, deps...)
	}
	return true
}
