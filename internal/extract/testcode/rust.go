package testcode

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// cfgModule matches a module in a file of its own that is built for tests only.
// `any(test, ...)` and `not(test)` are none.
var cfgModule = regexp.MustCompile(`(?m)^[ \t]*#\[cfg\(\s*(?:test|all\(\s*test\s*,[^()]*\))\s*\)\]\s*((?:#\[[^\]]*\]\s*)*)(?:pub(?:\([^)]*\))?\s+)?mod\s+(\w+)\s*;`)

var (
	rustModule = regexp.MustCompile(`(?m)^[ \t]*((?:#\[[^\]]*\]\s*)*)(?:pub(?:\([^)]*\))?\s+)?mod\s+(\w+)\s*;`)
	rustPath   = regexp.MustCompile(`#\[path\s*=\s*"([^"]+)"\]`)
)

// rust adds the modules under #[cfg(test)] and the modules they declare.
func (f *finder) rust() {
	var add func(file, from string, line int)
	program, seen := map[string]bool{}, map[string]bool{}
	// declarers are the files that declare a module without the attribute.
	declarers := map[string][]string{}
	child := func(file, attributes, name string) string {
		dir := path.Dir(file)
		if m := rustPath.FindStringSubmatch(attributes); m != nil {
			return path.Join(dir, m[1])
		}
		switch base := path.Base(file); base {
		case "mod.rs", "lib.rs", "main.rs":
		default:
			dir = path.Join(dir, strings.TrimSuffix(base, ".rs"))
		}
		for _, p := range []string{path.Join(dir, name+".rs"), path.Join(dir, name, "mod.rs")} {
			if _, ok := f.in.Sources[p]; ok {
				return p
			}
		}
		return ""
	}
	add = func(file, from string, line int) {
		if _, ok := f.in.Sources[file]; !ok || !f.open(file) {
			return
		}
		if program[file] || seen[file] {
			return
		}
		seen[file] = true
		// The compiler leaves such a module out of the program, whatever it does,
		// when the program's own files lead to the declaration and no other file
		// declares the module.
		left := program[from] && !slices.ContainsFunc(declarers[file], func(d string) bool { return !seen[d] })
		if left || !f.works(file) {
			f.found[file] = File{Path: file, Cause: ByCfg, From: from, Line: line}
		}
		for _, m := range rustModule.FindAllSubmatch(f.in.Sources[file], -1) {
			add(child(file, string(m[1]), string(m[2])), from, line)
		}
	}
	// A module that code outside the tests declares too is a part of the program:
	// `mod api;` in main.rs beside `#[cfg(test)] mod api;` in lib.rs.
	var declare func(file string)
	declare = func(file string) {
		if program[file] || f.test(file) {
			return
		}
		program[file] = true
		source := f.in.Sources[file]
		only := map[int]bool{}
		for _, m := range cfgModule.FindAllSubmatchIndex(source, -1) {
			only[m[4]] = true
		}
		for _, m := range rustModule.FindAllSubmatchIndex(source, -1) {
			if !only[m[4]] {
				if c := child(file, string(source[m[2]:m[3]]), string(source[m[4]:m[5]])); c != "" {
					declare(c)
				}
			}
		}
	}
	for _, file := range f.files {
		if !strings.HasSuffix(file, ".rs") {
			continue
		}
		source := f.in.Sources[file]
		only := map[int]bool{}
		for _, m := range cfgModule.FindAllSubmatchIndex(source, -1) {
			only[m[4]] = true
		}
		for _, m := range rustModule.FindAllSubmatchIndex(source, -1) {
			if !only[m[4]] {
				if c := child(file, string(source[m[2]:m[3]]), string(source[m[4]:m[5]])); c != "" {
					declarers[c] = append(declarers[c], file)
				}
			}
		}
	}
	for _, file := range f.files {
		if base := path.Base(file); base == "main.rs" || base == "lib.rs" || path.Base(path.Dir(file)) == "bin" && strings.HasSuffix(base, ".rs") {
			declare(file)
		}
	}
	for _, file := range f.files {
		if !strings.HasSuffix(file, ".rs") {
			continue
		}
		source := f.in.Sources[file]
		for _, m := range cfgModule.FindAllSubmatchIndex(source, -1) {
			attributes := string(source[m[2]:m[3]])
			add(child(file, attributes, string(source[m[4]:m[5]])), file, 1+strings.Count(string(source[:m[4]]), "\n"))
		}
	}
}
