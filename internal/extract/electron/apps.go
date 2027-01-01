package electron

import (
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// apps are the Electron apps of the repository (rows EL-A1 and EL-A2). A
// folder with a manifest is an app only by proof: code that starts Electron,
// or a preload script. The code of another folder belongs to an app when only
// that app's code imports it; what is left belongs to none.
type apps struct {
	folders []string
	// manifests are the folders with a package.json, owner gives the app of
	// one that names Electron, "" for none.
	manifests []string
	owner     map[string]string
}

// of is the app a file belongs to.
func (a apps) of(file string) (string, bool) {
	home := nearest(file, a.manifests)
	if app, ok := a.owner[home]; ok {
		return app, app != noApp
	}
	if len(a.folders) == 1 {
		return a.folders[0], true
	}
	f := nearest(file, a.folders)
	return f, f != ""
}

// onlyApp gives, for a file of a folder that is proven for no app, the only
// app of the repository and that folder (row EL-A4).
func (a apps) onlyApp(file string) (app, home string, ok bool) {
	home = nearest(file, a.manifests)
	if len(a.folders) != 1 || a.owner[home] != noApp {
		return "", "", false
	}
	return a.folders[0], home, true
}

// noApp marks a folder with Electron code that is proven for no app.
const noApp = "\x00"

var (
	starts  = regexp.MustCompile(`\bapp\s*\.\s*(?:whenReady|on|once|requestSingleInstanceLock)\s*\(|\bnew\s+(?:\w+\s*\.\s*)?(?:BrowserWindow|BaseWindow)\s*\(`)
	renamed = regexp.MustCompile(`\b(?:BrowserWindow|BaseWindow)\s*(?::|\bas\b)\s*([\w$]+)`)
	exposes = regexp.MustCompile(`\bexposeInMainWorld\s*\(`)
	works   = regexp.MustCompile(`\bipc(?:Main|Renderer)\b|\bexposeInMainWorld\b|\bwebContents\b|\bBrowserWindow\b`)
)

// startsApp reports a script that starts an Electron app.
func startsApp(source []byte) bool {
	if starts.Match(source) {
		return true
	}
	for _, m := range renamed.FindAllSubmatch(source, -1) {
		if regexp.MustCompile(`\bnew\s+` + regexp.QuoteMeta(string(m[1])) + `\s*\(`).Match(source) {
			return true
		}
	}
	return false
}

func (l *linker) findApps() apps {
	a := apps{owner: map[string]string{}}
	for file := range l.in.Sources {
		if path.Base(file) == "package.json" && !l.test(file) && !strings.Contains(file, "node_modules/") {
			a.manifests = append(a.manifests, path.Dir(file))
		}
	}
	sort.Strings(a.manifests)
	type folder struct {
		starts, exposes, works bool
		starters               []string
	}
	found := map[string]*folder{}
	for file, source := range l.in.Sources {
		if !scriptFile(file) && !componentFile(file) || l.test(file) || !namesElectron(source) {
			continue
		}
		home := nearest(file, a.manifests)
		f := found[home]
		if f == nil {
			f = &folder{}
			found[home] = f
		}
		if startsApp(source) {
			f.starts = true
			f.starters = append(f.starters, file)
		}
		f.exposes = f.exposes || exposes.Match(source)
		f.works = f.works || works.Match(source)
	}
	var homes []string
	for home, f := range found {
		if f.works || f.starts {
			homes = append(homes, home)
		}
	}
	sort.Strings(homes)
	if len(homes) < 2 {
		// All of it stands in one folder.
		a.folders = homes
		return a
	}
	users := l.foldersUsed(homes, a.manifests)
	// One that code of another folder imports is a part of an app, no app,
	// unless its manifest names the file that starts it, and no other folder
	// loads that file: others may still use some of an app's code.
	library := func(home string) bool {
		if len(users[home]) == 0 {
			return false
		}
		main := l.startOf(home, found[home].starters)
		return main == "" || l.loadedOutside(main, home)
	}
	alone := false
	for _, home := range homes {
		if f := found[home]; !library(home) && f.starts {
			a.folders = append(a.folders, home)
			alone = alone || !f.exposes
		}
	}
	for _, home := range homes {
		// A preload script proves an app, but not beside an app that has none:
		// it may be that one's.
		if f := found[home]; !library(home) && !f.starts && f.exposes && !alone {
			a.folders = append(a.folders, home)
		}
	}
	sort.Strings(a.folders)
	isApp := setOf(a.folders...)
	var owners func(home string, seen map[string]bool) []string
	owners = func(home string, seen map[string]bool) []string {
		if isApp[home] {
			return []string{home}
		}
		if seen[home] {
			return nil
		}
		seen[home] = true
		var out []string
		for _, user := range users[home] {
			for _, app := range owners(user, seen) {
				if !slices.Contains(out, app) {
					out = append(out, app)
				}
			}
		}
		return out
	}
	for _, home := range homes {
		if isApp[home] {
			a.owner[home] = home
			continue
		}
		a.owner[home] = noApp
		if list := owners(home, map[string]bool{}); len(list) == 1 {
			tag("EL-A3")
			a.owner[home] = list[0]
		}
	}
	return a
}

// loads are the modules that a script loads when it runs: imports that are
// not only types, exports of other modules, require and import().
func (l *linker) loads(file string) []string {
	if out, ok := l.loadsOf[file]; ok {
		return out
	}
	x := l.in.TypeScript[file]
	var out []string
	for _, i := range x.Imports {
		if !i.TypeOnly {
			out = append(out, i.Module)
		}
	}
	for _, c := range x.ExportClauses {
		if c.Module != "" && !c.TypeOnly {
			out = append(out, c.Module)
		}
	}
	out = append(out, dynamicLoads(l.in.Sources[file])...)
	slices.Sort(out)
	out = slices.Compact(out)
	l.loadsOf[file] = out
	return out
}

// foldersUsed gives, for each folder with Electron code, the other folders
// whose code loads that code.
func (l *linker) foldersUsed(homes, manifests []string) map[string][]string {
	l.crossing, l.manifests = true, manifests
	wanted := setOf(homes...)
	out := map[string][]string{}
	reaches := map[string]bool{}
	for file := range l.in.TypeScript {
		if !scriptFile(file) || l.test(file) {
			continue
		}
		for _, module := range l.loads(file) {
			from, to, target := l.crosses(file, module)
			if to == "" || !wanted[to] {
				continue
			}
			l.rests(file)
			if slices.Contains(out[to], from) {
				continue
			}
			yes, ok := reaches[target]
			if !ok {
				yes = l.loadsElectron(target, to)
				reaches[target] = yes
			}
			if yes {
				out[to] = append(out[to], from)
			}
		}
	}
	for _, users := range out {
		sort.Strings(users)
	}
	return out
}

// loadsElectron reports a file that names Electron, or loads one of its
// folder that does.
func (l *linker) loadsElectron(file, home string) bool {
	seen := map[string]bool{file: true}
	for queue := []string{file}; len(queue) > 0 && len(seen) < 2000; queue = queue[1:] {
		l.rests(queue[0])
		if namesElectron(l.in.Sources[queue[0]]) {
			return true
		}
		for _, module := range l.loads(queue[0]) {
			if to, _ := l.module(queue[0], module); to != "" && !seen[to] && nearest(to, l.manifests) == home {
				seen[to] = true
				queue = append(queue, to)
			}
		}
	}
	return false
}

// startOf is the script that `main` of a folder's manifest names, or that it
// is built from, when that script starts Electron; "" for none.
func (l *linker) startOf(home string, starters []string) string {
	main := l.mainOf(home)
	if main == "" {
		return ""
	}
	sort.Strings(starters)
	if hits := builtFrom(path.Clean(main), home, starters); len(hits) == 1 {
		return hits[0]
	}
	return ""
}

// builtFrom are the scripts with the longest end of a path in common:
// dist/main/index.js is built from src/main/index.ts.
func builtFrom(main, home string, scripts []string) []string {
	stem := func(file string) string { return strings.TrimSuffix(file, path.Ext(file)) }
	want := strings.Split(stem(main), "/")
	for from := range want {
		end := strings.Join(want[from:], "/")
		var hits []string
		for _, file := range scripts {
			if stem(file) == path.Join(home, end) || strings.HasSuffix(stem(file), "/"+end) {
				hits = append(hits, file)
			}
		}
		if len(hits) > 0 {
			return hits
		}
	}
	return nil
}

// loadedOutside reports a script that the code of another folder loads, itself
// or through others of its folder.
func (l *linker) loadedOutside(script, home string) bool {
	seen := map[string]bool{}
	var queue []string
	for file := range l.in.TypeScript {
		if !scriptFile(file) || l.test(file) || nearest(file, l.manifests) == home {
			continue
		}
		for _, module := range l.loads(file) {
			if _, to, target := l.crosses(file, module); to == home && !seen[target] {
				l.rests(file)
				seen[target] = true
				queue = append(queue, target)
			}
		}
	}
	for ; len(queue) > 0; queue = queue[1:] {
		if queue[0] == script {
			return true
		}
		l.rests(queue[0])
		for _, module := range l.loads(queue[0]) {
			if to, _ := l.module(queue[0], module); to != "" && !seen[to] && nearest(to, l.manifests) == home {
				seen[to] = true
				queue = append(queue, to)
			}
		}
	}
	return false
}

// crosses gives the folders of a file and of what it imports, when they
// differ, and the imported file.
func (l *linker) crosses(file, module string) (from, to, target string) {
	target, _ = l.module(file, module)
	if target == "" {
		return "", "", ""
	}
	from, to = nearest(file, l.manifests), nearest(target, l.manifests)
	if from == to {
		return "", "", ""
	}
	return from, to, target
}

// nearest is the longest of folders that holds the file, "" for none.
func nearest(file string, folders []string) string {
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		if _, ok := slices.BinarySearch(folders, dir); ok {
			return dir
		}
		if dir == "." || dir == "/" {
			return ""
		}
	}
}
