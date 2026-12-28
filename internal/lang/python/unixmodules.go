package python

import (
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file holds row PS-I8 of docs/lang/python-structure.md: the built-in
// modules CPython has on Linux and macOS but not on Windows.

// unixModuleNames are the meta-path names (metapath.go) that CPython
// 3.14.10 does not build in on Windows: its table of built-in modules,
// PC/config.c, lacks them, and neither is frozen or loaded at start-up.
// There an import of one searches sys.path like any other name.
// TestPythonMetaPathNames checks the list on Windows.
const unixModuleNames = `
posix
pwd
`

var unixSet = nameSet(unixModuleNames)

// unixConfidence is the confidence of row PS-I8's edges: the lowest band,
// as none is adjudicated yet.
const unixConfidence = 0.3

// UnixAssumption is row PS-I8's assumption text.
const UnixAssumption = "the program runs on Linux or macOS, where Python loads its built-in module <name> instead of <file>"

// unixUnnamed stands for <file> when no single repository file is known.
const unixUnnamed = "the module of that name in this repository"

func unixText(name, own string) string {
	return strings.NewReplacer("<name>", name, "<file>", own).Replace(UnixAssumption)
}

// unixShadow returns what an absolute import of top in file would load from
// the repository on a system without the built-in module (row PS-I8): the
// file, or unixUnnamed when no single file is known. It is empty when top is
// built in on every system or the repository holds no such module where
// Python would look for it; the import is then a fact (row PS-I5).
func (r *ModuleResolver) unixShadow(file, top string) string {
	if !unixSet[top] {
		return ""
	}
	parts := []string{top}
	if dir := path.Dir(file); r.scriptDirectory(dir) {
		if own := r.supplied(r.find([]string{dir}, parts)); own != "" {
			return own
		}
	}
	res, f := r.policy(file, parts)
	if res.hides || slices.ContainsFunc(res.ambiguous, r.holdsPython) {
		return unixUnnamed
	}
	return r.supplied(f)
}

// supplied names the module a search found: its file, unixUnnamed for an
// unread candidate, several candidates or a namespace directory holding
// Python files, or nothing.
func (r *ModuleResolver) supplied(f found) string {
	if f.shadow || len(f.ambiguous) > 0 {
		return unixUnnamed
	}
	if f.target.file != "" {
		return f.target.file
	}
	if slices.ContainsFunc(f.target.dirs, r.holdsPython) {
		return unixUnnamed
	}
	return ""
}

// holdsPython reports that p is a scanned Python file or a directory with
// one below it.
func (r *ModuleResolver) holdsPython(p string) bool {
	if _, ok := r.files[p]; ok {
		return true
	}
	for file := range r.files {
		if strings.HasPrefix(file, p+"/") {
			return true
		}
	}
	return false
}

// edgeAssumptions lists a file's assumptions in id and text order, each
// with the sorted lines of its sites.
func edgeAssumptions(assumed map[[2]string][]int) []facts.EdgeAssumption {
	var out []facts.EdgeAssumption
	for key, lines := range assumed {
		sort.Ints(lines)
		out = append(out, facts.EdgeAssumption{ID: key[0], Text: key[1], Lines: lines})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID+"\x00"+out[i].Text < out[j].ID+"\x00"+out[j].Text
	})
	return out
}
