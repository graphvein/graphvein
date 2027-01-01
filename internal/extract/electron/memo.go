package electron

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Cache keeps what one run found for the next one (internal/index's cache of
// link-time passes).
type Cache interface {
	Load(pass, key string) ([]byte, bool)
	Save(pass, key string, data []byte)
	// SaveUnmasked stores what holds no text of a file.
	SaveUnmasked(pass, key string, data []byte)
}

const (
	memoPass = "electron"
	// memoKey changes with what is stored and with what the pass reads.
	memoKey = "electron-memo-4"
)

// memo is the result of a run with what it rests on. A later run takes it as
// it is when nothing it rests on has changed; at any doubt the pass runs
// (ADR 0155, "Runs that change a few files").
type memo struct {
	// World stands for the paths of all files, which of them are tests, and
	// the content of every file that is no script.
	World string
	// Hashes are the first 8 bytes of each script's hash, in the order of the
	// paths, as numbers: a long text could be taken for a password and masked.
	Hashes []uint64
	// Imports stand for what each script loads and under which names: a change
	// that leaves them alone joins a script to no other file.
	Imports []uint64
	// Read are the scripts whose tree or text the result rests on.
	Read []string
	// Patterns are what was looked for in the text of all scripts, Channels
	// the channels looked for in calls of any object.
	Patterns, Channels []string

	// Crossing and Blind say that all imports were looked at, for the folders
	// they join or for those that lead nowhere.
	Crossing, Blind bool
	// Loaded are the scripts that the main files load.
	Loaded    map[string]bool
	Manifests []string

	Nodes       []contract.Node
	Edges       []contract.Edge
	Diagnostics []contract.Diagnostic
	Messages    map[string]bool
}

func (l *linker) scripts() []string {
	if l.sorted != nil {
		return l.sorted
	}
	out := []string{}
	for file := range l.in.Sources {
		if scriptFile(file) || componentFile(file) {
			out = append(out, file)
		}
	}
	sort.Strings(out)
	l.sorted = out
	return out
}

func (l *linker) world() (world string, hashes []uint64, ok bool) {
	h := sha256.New()
	files := make([]string, 0, len(l.in.Sources))
	for file := range l.in.Sources {
		files = append(files, file)
	}
	sort.Strings(files)
	for _, file := range files {
		hash := l.in.Hashes[file]
		if hash == "" {
			return "", nil, false
		}
		_, known := l.in.TypeScript[file]
		if scriptFile(file) || componentFile(file) {
			sum := sha256.Sum256([]byte(hash))
			hashes = append(hashes, binary.BigEndian.Uint64(sum[:8]))
			hash = ""
		}
		fmt.Fprintf(h, "%q %t %t %q\n", file, known, l.test(file), hash)
	}
	return hex.EncodeToString(h.Sum(nil)), hashes, true
}

// again gives the result of the last run when nothing it rests on changed.
func (l *linker) again() (Result, bool) {
	if l.in.Cache == nil {
		return Result{}, false
	}
	data, ok := l.in.Cache.Load(memoPass, memoKey)
	if !ok {
		return Result{}, false
	}
	var m memo
	if json.Unmarshal(data, &m) != nil {
		return Result{}, false
	}
	world, hashes, ok := l.world()
	if !ok || world != m.World || len(hashes) != len(m.Hashes) || len(hashes) != len(m.Imports) {
		return Result{}, false
	}
	changed := map[string]uint64{}
	for i, file := range l.scripts() {
		if hashes[i] != m.Hashes[i] {
			changed[file] = m.Imports[i]
		}
	}
	if len(changed) > 0 && l.matters(&m, changed) {
		return Result{}, false
	}
	// The stored hashes stay: the next run compares with the run that read.
	return Result{Nodes: m.Nodes, Edges: m.Edges, Diagnostics: m.Diagnostics, Read: m.Messages}, true
}

// importsOf stands for the imports, exports and loads of a script.
func (l *linker) importsOf(file string) uint64 {
	h := sha256.New()
	x := l.in.TypeScript[file]
	for _, i := range x.Imports {
		fmt.Fprintf(h, "%q %t", i.Module, i.TypeOnly)
		for _, name := range slices.Sorted(maps.Keys(i.Bindings)) {
			fmt.Fprintf(h, " %q=%q", name, i.Bindings[name])
		}
	}
	for _, c := range x.ExportClauses {
		fmt.Fprintf(h, "\n%q %q %q %t %t %t", c.Module, c.Name, c.Alias, c.Star, c.Namespace, c.TypeOnly)
	}
	source := l.in.Sources[file]
	for _, module := range dynamicLoads(source) {
		fmt.Fprintf(h, "\nload %q", module)
	}
	fmt.Fprintf(h, "\n%d", len(computedLoad.FindAllIndex(source, -1)))
	return binary.BigEndian.Uint64(h.Sum(nil))
}

// matters reports that a changed script may change the result: the result
// rests on it, it now holds a name that was looked for, or its imports changed
// and join it to a file that the result rests on.
func (l *linker) matters(m *memo, changed map[string]uint64) bool {
	read := setOf(m.Read...)
	channels := setOf(m.Channels...)
	var words *regexp.Regexp
	if len(m.Patterns) > 0 {
		var err error
		if words, err = regexp.Compile(strings.Join(m.Patterns, "|")); err != nil {
			return true
		}
	}
	for file, imports := range changed {
		source := l.in.Sources[file]
		if read[file] || strings.Contains(path.Base(file), ".config.") || namesElectron(source) || ipcWord.Match(source) || words != nil && words.Match(source) {
			return true
		}
		for _, c := range looseForm.FindAllSubmatch(source, -1) {
			if channels[string(c[2])+string(c[3])+string(c[4])] {
				return true
			}
		}
		if l.importsOf(file) == imports {
			continue
		}
		if m.Loaded[file] {
			// The app loads it: it may now load another file.
			return true
		}
		reaches := func(module string) bool {
			to, _ := l.module(file, module)
			return to != "" && read[to]
		}
		x := l.in.TypeScript[file]
		if slices.ContainsFunc(x.Imports, func(i facts.Import) bool { return reaches(i.Module) }) ||
			slices.ContainsFunc(x.ExportClauses, func(c facts.ExportClause) bool { return c.Module != "" && reaches(c.Module) }) {
			return true
		}
		for _, module := range l.loads(file) {
			if reaches(module) {
				return true
			}
			if m.Crossing {
				l.manifests = m.Manifests
				if _, to, _ := l.crosses(file, module); to != "" {
					return true
				}
			}
		}
		if m.Blind && l.blindImport(file) != "" {
			return true
		}
	}
	return false
}

// remember stores a result with what it rests on.
func (l *linker) remember(r Result) {
	if l.in.Cache == nil {
		return
	}
	world, hashes, ok := l.world()
	if !ok {
		return
	}
	m := memo{World: world, Hashes: hashes, Nodes: r.Nodes, Edges: r.Edges, Diagnostics: r.Diagnostics, Messages: r.Read, Crossing: l.crossing, Blind: l.blind, Manifests: l.manifests}
	for _, file := range l.scripts() {
		m.Imports = append(m.Imports, l.importsOf(file))
	}
	m.Loaded = map[string]bool{}
	for _, files := range l.loadedBy {
		for file := range files {
			m.Loaded[file] = true
		}
	}
	for file := range l.restsOn {
		if scriptFile(file) || componentFile(file) {
			m.Read = append(m.Read, file)
		}
	}
	for w := range l.words {
		m.Patterns = append(m.Patterns, w)
	}
	channels := map[string]bool{}
	for _, r := range l.records {
		for _, n := range r.names {
			channels[n] = true
		}
	}
	for c := range channels {
		m.Channels = append(m.Channels, c)
	}
	sort.Strings(m.Read)
	sort.Strings(m.Patterns)
	sort.Strings(m.Channels)
	if data, err := json.Marshal(m); err == nil {
		l.in.Cache.Save(memoPass, memoKey, data)
	}
}

// lookFor notes a pattern that is looked for in the text of all scripts; the
// files that match it are noted with rests.
func (l *linker) lookFor(pattern *regexp.Regexp) { l.words["(?:"+pattern.String()+")"] = true }

// rests notes a file whose text says something about the result.
func (l *linker) rests(file string) { l.restsOn[file] = true }
