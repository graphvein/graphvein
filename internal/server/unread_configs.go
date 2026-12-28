package server

import (
	"maps"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/typescript"
)

// unreadConfigForm is the form of a ts_structure_unread record that counts the
// imports left without a target because the settings of their file are not
// read (row TS-C1).
const unreadConfigForm = "config_unread"

// causeConfigs is the cause of TypeScript configurations that are not read.
const causeConfigs = "typescript_configs"

// configImports counts those imports in a stored message, and rest what else
// it counts.
func configImports(message string) (imports, rest int) {
	m := structureForms.FindStringSubmatch(message)
	if m == nil {
		return 0, 1
	}
	for _, part := range strings.Split(m[1], ", ") {
		name, count, _ := strings.Cut(part, "=")
		n, _ := strconv.Atoi(count)
		if name == unreadConfigForm {
			imports += n
		} else {
			rest += n
		}
	}
	return imports, rest
}

// lockfiles state the release of a published configuration (row TS-C4).
var lockfiles = map[string]bool{"pnpm-lock.yaml": true, "package-lock.json": true, "yarn.lock": true, "bun.lock": true}

// unreadConfig is one configuration that is not read, with the imports left
// without a target because of it.
type unreadConfig struct {
	typescript.UnreadConfig
	imports int
}

// readUnreadConfigs names the configurations behind the imports of files. The
// index stores the number of imports and not the configuration, so the stored
// configuration files are read again, with the resolver that read them, while
// they are as they were indexed. A file whose configuration has changed is
// left out.
func readUnreadConfigs(root string, hashes map[string]string, files []unreadFile, noted *filesRead) []unreadConfig {
	imports := map[string]int{}
	for _, f := range files {
		if n, _ := configImports(f.Message); n > 0 {
			imports[f.File] += n
		}
	}
	if len(imports) == 0 {
		return nil
	}
	read := &confinedReader{root: root, hashes: hashes, reads: map[string]fileRead{}, noted: noted}
	inventory, sources := map[string]typescript.Facts{}, map[string][]byte{}
	load := func(file string) bool {
		if _, known := sources[file]; known {
			return false
		}
		r := read.read(file)
		if r.state != "" || contract.ContentHash(r.data) != hashes[file] {
			return false
		}
		sources[file] = r.data
		return true
	}
	changed := map[string]bool{}
	for file := range hashes {
		inventory[file] = typescript.Facts{}
		base := path.Base(file)
		if base == "package.json" || base == "pnpm-workspace.yaml" || lockfiles[base] || path.Ext(base) == ".json" && (strings.HasPrefix(base, "tsconfig") || strings.HasPrefix(base, "jsconfig")) {
			if !load(file) {
				changed[file] = true
			}
		}
	}
	for {
		resolver := typescript.NewModuleResolver(inventory, sources)
		at := map[string]*unreadConfig{}
		more := false
		for _, file := range slices.Sorted(maps.Keys(imports)) {
			c, ok := resolver.UnreadConfigOf(file)
			if !ok || changed[c.File] {
				continue
			}
			if _, have := sources[c.File]; !have {
				// A configuration of another name that one of these extends.
				if load(c.File) {
					more = true
				} else {
					changed[c.File] = true
				}
				continue
			}
			if at[c.File] == nil {
				at[c.File] = &unreadConfig{UnreadConfig: c}
			}
			at[c.File].imports += imports[file]
		}
		if more {
			continue
		}
		out := make([]unreadConfig, 0, len(at))
		for _, file := range slices.Sorted(maps.Keys(at)) {
			out = append(out, *at[file])
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].imports > out[j].imports })
		return out
	}
}

// configFiles are the files with imports left without a target because their
// settings are not read.
func (a *unreadAll) configFiles() []unreadFile {
	var out []unreadFile
	for _, f := range a.structure {
		if n, _ := configImports(f.Message); n > 0 {
			out = append(out, f)
		}
	}
	return out
}

// configs is the cause of the TypeScript configurations that are not read.
func (b *causeBuilder) configs() {
	var files []causeItem
	var counts []int
	total := 0
	for _, f := range b.all.configFiles() {
		n, _ := configImports(f.Message)
		total += n
		files = append(files, causeItem{Code: f.File, File: f.File, Test: isTest(f.Test), Right: amount(n, "import", "imports")})
		counts = append(counts, n)
	}
	if total == 0 {
		return
	}
	order := make([]int, len(files))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return counts[order[i]] > counts[order[j]] })
	sorted := make([]causeItem, len(files))
	for i, at := range order {
		sorted[i] = files[at]
	}
	list := b.all.configs
	n := len(list)
	title := "The TypeScript configuration of " + amount(len(files), "file", "files") + " isn't read"
	first := causeView{firstLabel(len(files), "file", "files"), groupsOf(b.group("", "", "", firstFew(sorted)))}
	var groups []causeGroup
	about := "Graphvein can't read the settings that apply to " + pluralWord(len(files), "this file", "these files") + ", so imports in " + pluralWord(len(files), "it", "them") + " that don't start with ./ or ../ have no target."
	if n > 0 {
		title = amount(n, "TypeScript configuration isn't", "TypeScript configurations aren't") + " read"
		items := make([]causeItem, n)
		packages, elsewhere := 0, 0
		for i, c := range list {
			it := causeItem{Code: c.File, File: c.File, Full: c.Reason, Right: amount(c.imports, "import", "imports")}
			switch {
			case c.Extends == "":
				it.Text, it.Full = "Graphvein can't read it: "+c.Reason, ""
			default:
				it.Text, it.Full = "It builds on "+c.Extends+", which is not in the repository", ""
				elsewhere++
				if !strings.HasPrefix(c.Extends, ".") && !strings.HasPrefix(c.Extends, "/") {
					packages++
				}
			}
			items[i] = it
		}
		its := pluralWord(n, "it applies to", "they apply to")
		tail := "imports that don't start with ./ or ../ have no target in the files " + its + "."
		switch {
		case packages == n:
			about = pluralWord(n, "It builds on a package", "They build on packages") + " outside the repository whose settings Graphvein doesn't know. So " + tail
		case elsewhere == n:
			about = pluralWord(n, "It builds on settings that are", "They build on settings that are") + " not in the repository, and Graphvein reads only what is in the repository. So " + tail
		default:
			about = "Each row says why. Because of that, " + tail
		}
		first = causeView{firstLabel(n, "configuration", "configurations"), groupsOf(b.group("", "", "", firstFew(items)))}
		groups = append(groups, b.group("", "", "", items))
	}
	groups = append(groups, b.group(amount(len(files), "file", "files")+" with imports that have no target", "", codeTSStructure, sorted))
	c := pageCause{ID: causeConfigs, Count: max(n, 1), Title: title,
		Meaning: amount(total, "import has", "imports have") + " no target. Links may be missing.",
		About:   about, First: first, All: &causeView{allLabel(len(files), "file", "files"), groupsOf(groups...)}}
	b.out = append(b.out, c)
}
