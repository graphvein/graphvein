package server

import (
	"context"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/store"
)

// This file opens a repository of one component into its folders (ADR 0156,
// row CL-F): one card would say nothing, the calls between its folders say
// how it is built. The folders are components of a second model over the same
// facts, so their links, counts and unresolved calls follow the same rows.

const (
	componentFolder = "folder"
	kindFolder      = "folder"
	roleFolder      = "folder"
	layerFolders    = "folders"
	layerOther      = "other_folders"
)

func init() {
	roleLabels[roleFolder] = "Folder"
	roleLayers[roleFolder] = layerFolders
}

// archFolders is the inside of the repository's one component.
type archFolders struct {
	// Component is the component that is opened.
	Component string `json:"component"`
	// Components are its folders, with the fields every component has.
	Components []*archComponent `json:"components"`
	Links      []*archLink      `json:"links"`
	Databases  []*archDatabase  `json:"databases"`
	Externals  []*archExternal  `json:"external_systems,omitempty"`
	Ghosts     []archGhost      `json:"ghosts"`
}

// archSubfolder is a folder inside a folder card.
type archSubfolder struct {
	Name      string `json:"name"`
	Files     int    `json:"files"`
	Functions int    `json:"functions"`
	// CallsIn and CallsOut are the calls and imports that cross the border of
	// the card and end or start in this folder.
	CallsIn  int `json:"calls_in"`
	CallsOut int `json:"calls_out"`
}

// archBetween are the calls and imports between two folders of one card.
type archBetween struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Count  int    `json:"count"`
}

// onlyComponent is the one component that is more than tools and tests, ""
// when the repository has several or none.
func (m *archModel) onlyComponent() string {
	only, n := "", 0
	for _, dir := range m.order {
		c := m.components[dir]
		if c.Counts.Files == 0 || c.Role == nil || c.Layer == layerTooling || c.Visibility == visibleHidden {
			continue
		}
		only = dir
		n++
	}
	if n != 1 {
		return ""
	}
	return only
}

// foldersOf splits the files of component dir into folders: the first level,
// and the level below for a folder that holds most of the calls. A folder
// that only holds one folder is passed through (src/main/java/org/app).
type folderSplit struct {
	root   string
	prefix string
	// split are the folders that are opened into the folders inside them.
	split map[string]bool
	files map[string]string // file -> folder
	// callsOnly leaves imports out of the links: the calls say enough.
	callsOnly bool
}

// enoughCalls reports that the stored calls between folders carry the picture.
// An import says less than a call, and in Go one import names every file of a
// package; imports count only where few calls are stored (Java, a small
// repository).
const enoughFolderCalls = 100

func (m *archModel) enoughCalls(calls []contract.Edge) bool {
	n := 0
	for _, e := range calls {
		a, okA := identityFile(e.Source)
		b, okB := identityFile(e.Target)
		if okA && okB && !m.testFile[a] && path.Dir(a) != path.Dir(b) {
			if n++; n >= enoughFolderCalls {
				return true
			}
		}
	}
	return false
}

var codeExtension = regexp.MustCompile(`\.(ts|tsx|js|jsx|mjs|cjs|mts|cts|py|go|rs|java|kt|php|rb|cs|vue|svelte)$`)

func (m *archModel) splitFolders(dir string, uses []contract.Edge) *folderSplit {
	s := &folderSplit{root: dir, split: map[string]bool{}, files: map[string]string{}}
	if dir != "." {
		s.prefix = dir + "/"
	}
	children := map[string]map[string]bool{}
	for _, f := range m.files {
		if m.fileOf[f] != dir || m.testFile[f] || !codeExtension.MatchString(f) || s.aside(f) {
			continue
		}
		rel := strings.TrimPrefix(f, s.prefix)
		at := ""
		for _, seg := range strings.Split(path.Dir(rel), "/") {
			if seg == "." {
				break
			}
			if children[at] == nil {
				children[at] = map[string]bool{}
			}
			next := deeper(at, seg)
			children[at][next] = true
			at = next
		}
		if children[at] == nil {
			children[at] = map[string]bool{}
		}
		children[at]["#"] = true // files of its own
	}
	// A folder with one folder and no file of its own stands for that folder.
	open := func(folder string) bool {
		s.split[folder] = true
		for len(children[folder]) == 1 {
			for only := range children[folder] {
				folder = only
			}
			if folder == "#" {
				return false
			}
			s.split[folder] = true
		}
		return len(children[folder]) > 1
	}
	if !open("") {
		return nil
	}
	for round := 0; round < 3; round++ {
		inside, crossing, total, between := map[string]int{}, map[string]int{}, 0, 0
		s.assign(m)
		for _, e := range uses {
			a, okA := identityFile(e.Source)
			b, okB := identityFile(e.Target)
			if !okA || !okB || m.testFile[a] || m.testFile[b] || s.aside(a) || s.aside(b) {
				continue
			}
			fa, fb := s.files[a], s.files[b]
			switch {
			case fa == "" || fb == "" || path.Dir(a) == path.Dir(b):
			case fa == fb:
				inside[fa]++
				total++
			default:
				crossing[fa]++
				crossing[fb]++
				total++
				between++
			}
		}
		best := ""
		for _, f := range keysOf(children) {
			if f == "" || s.split[f] || f == "#" {
				continue
			}
			// The folder that branches: src/main/java/org/app has one way down.
			at := f
			for len(children[at]) == 1 {
				for only := range children[at] {
					at = only
				}
			}
			folders := len(children[at])
			most := inside[f]*2 > total
			few := round == 0 && folders <= 8 && crossing[f]*2 > between
			if folders > 1 && total > 0 && (most || few) && (best == "" || inside[f]+crossing[f] > inside[best]+crossing[best]) {
				best = f
			}
		}
		if best == "" || !open(best) {
			break
		}
	}
	s.assign(m)
	return s
}

// aside reports a file of tests or tools: its calls say nothing about how
// the program is built.
func (s *folderSplit) aside(file string) bool {
	rel := path.Dir(strings.TrimPrefix(file, s.prefix))
	return testsFolder.MatchString(rel) || toolingFolder.MatchString(rel)
}

// assign gives every file its folder: the deepest one that is not split, and
// the split folder itself for the files that stand in it.
func (s *folderSplit) assign(m *archModel) {
	for _, f := range m.files {
		if m.fileOf[f] != s.root {
			continue
		}
		at := ""
		for _, seg := range strings.Split(path.Dir(strings.TrimPrefix(f, s.prefix)), "/") {
			if seg == "." || !s.split[at] {
				break
			}
			at = deeper(at, seg)
		}
		if at == "" {
			at = "."
		}
		s.files[f] = at
	}
}

func deeper(at, seg string) string {
	if at == "" {
		return seg
	}
	return at + "/" + seg
}

// folderModel is the model of a component's folders, nil when it has no two
// folders with code.
func folderModel(rd *reader, m *archModel, cfg config.Config) (*archModel, *folderSplit, error) {
	only := m.onlyComponent()
	if only == "" {
		return nil, nil, nil
	}
	uses, err := rd.s.EdgesOfKind(rd.ctx, rd.repo, "calls")
	if err != nil {
		return nil, nil, err
	}
	callsOnly := m.enoughCalls(uses)
	if !callsOnly {
		imports, err := rd.s.EdgesOfKind(rd.ctx, rd.repo, "imports")
		if err != nil {
			return nil, nil, err
		}
		uses = slices.Clone(uses)
		for _, e := range importsOnce(imports) {
			if !strings.HasPrefix(e.Target, "external:") {
				uses = append(uses, e)
			}
		}
	}
	s := m.splitFolders(only, uses)
	if s == nil {
		return nil, nil, nil
	}
	s.callsOnly = callsOnly
	fm := &archModel{tests: m.tests, docs: m.docs, components: map[string]*archComponent{}, fileOf: map[string]string{}, testFile: m.testFile, files: m.files, manifests: m.manifests, nodesByKind: m.nodesByKind, services: map[string]serviceMap{}}
	code := 0
	for _, f := range m.files {
		folder, ok := s.files[f]
		if !ok {
			continue
		}
		id := folder
		if folder == "." {
			id = strings.TrimSuffix(s.prefix, "/")
			if id == "" {
				id = "."
			}
		} else {
			id = s.prefix + folder
		}
		c := fm.components[id]
		if c == nil {
			c = &archComponent{ID: id, Directory: id, State: componentFolder, Manifests: []archManifest{}, Kinds: []string{}, Frameworks: []string{}, Rows: []string{"CL-F"}, Markers: []archMarker{}, Visibility: visibleShown, dependencies: map[string][]string{}}
			fm.components[id] = c
			fm.order = append(fm.order, id)
		}
		fm.fileOf[f] = id
		c.Counts.Files++
		if m.testFile[f] {
			c.Counts.TestFiles++
		} else if codeExtension.MatchString(f) {
			if !c.code {
				code++
			}
			c.code = true
		}
	}
	if code < 2 {
		return nil, nil, nil
	}
	sort.Slice(fm.order, func(i, j int) bool { return lessRoot(fm.order[i], fm.order[j]) })
	fm.nameFolders(s.prefix)
	for _, id := range fm.order {
		c := fm.components[id]
		fm.kinds(c, nil)
		c.Kinds, c.Rows, c.InferredKinds = []string{kindFolder}, []string{"CL-F"}, nil
		c.Role = newRole(roleFolder, "CL-F")
		c.Role.Evidence = []string{}
		c.Layer = layerFolders
		switch {
		case c.Counts.TestFiles == c.Counts.Files, toolingFolder.MatchString(id), testsFolder.MatchString(id):
			c.Layer = layerTooling
		case !c.code:
			c.Layer = layerOther
		}
	}
	return fm, s, nil
}

// nameFolders names every folder by its last part. A folder inside a split
// folder keeps that one in front ("routers/web") where most folders stand
// elsewhere, and so does one whose last part another folder has too. The files
// at the top stand under their one program file, or as the top level.
func (m *archModel) nameFolders(prefix string) {
	last, inside := map[string]int{}, map[string]int{}
	for _, id := range m.order {
		last[path.Base(id)]++
		inside[path.Dir(id)]++
	}
	for _, id := range m.order {
		c := m.components[id]
		rel := strings.TrimPrefix(id, prefix)
		parts := strings.Split(rel, "/")
		c.Name = path.Base(id)
		parent := path.Dir(id)
		few := len(parts) == 2 && parts[0] != "src" && inside[parent]*2 <= len(m.order)
		if len(parts) > 1 && (few || last[c.Name] > 1) {
			c.Name = strings.Join(parts[len(parts)-2:], "/")
		}
		if id != "." && rel != strings.TrimSuffix(prefix, "/") {
			continue
		}
		c.Name = "(top level)"
		var code []string
		for f, of := range m.fileOf {
			if of == id && !m.testFile[f] && codeExtension.MatchString(f) {
				code = append(code, path.Base(f))
			}
		}
		if len(code) == 1 {
			c.Name = code[0]
		}
	}
}

// buildFolders is the answer's part for row CL-F, nil when the repository
// has more than one component.
func buildFolders(rd *reader, m *archModel, cfg config.Config, scope string, project func() (*archProjectIn, error)) (*archFolders, error) {
	fm, split, err := folderModel(rd, m, cfg)
	if err != nil || fm == nil {
		return nil, err
	}
	if split.callsOnly {
		rd = &reader{ctx: rd.ctx, s: callsStore{rd.s}, repo: rd.repo}
	}
	px, err := project()
	if err != nil {
		return nil, err
	}
	g, err := buildLinks(rd, fm, scope, px)
	if err != nil {
		return nil, err
	}
	if err := fm.subfolders(rd, scope); err != nil {
		return nil, err
	}
	linked, pairs := map[string]bool{}, 0
	for _, l := range g.links {
		linked[l.Source], linked[l.Target] = true, true
		if fm.components[l.Source] != nil && fm.components[l.Target] != nil {
			pairs++
		}
	}
	if pairs == 0 {
		// Folders without a link between them say less than the one card.
		return nil, nil
	}
	out := &archFolders{Component: m.onlyComponent(), Components: []*archComponent{}, Links: g.links, Databases: g.databases, Externals: g.externals, Ghosts: g.ghosts}
	for _, id := range fm.order {
		c := fm.components[id]
		if c.Layer == layerFolders && !linked[id] {
			c.Layer = layerOther
		}
		out.Components = append(out.Components, c)
	}
	return out, nil
}

// subfolders counts the functions of every folder and what each folder
// inside it holds and exchanges.
func (m *archModel) subfolders(rd *reader, scope string) error {
	inner := map[string]map[string]*archSubfolder{}
	sub := func(file string) (string, *archSubfolder) {
		id, ok := m.fileOf[file]
		if !ok {
			return "", nil
		}
		rel := file
		if id != "." {
			rel = strings.TrimPrefix(file, id+"/")
		}
		name, _, nested := strings.Cut(rel, "/")
		if !nested {
			name = "."
		}
		if inner[id] == nil {
			inner[id] = map[string]*archSubfolder{}
		}
		s := inner[id][name]
		if s == nil {
			s = &archSubfolder{Name: name}
			inner[id][name] = s
		}
		return id, s
	}
	counted := func(file string) bool { return scope != scopeProduction || !m.testFile[file] }
	for f := range m.fileOf {
		if counted(f) && codeExtension.MatchString(f) {
			_, s := sub(f)
			s.Files++
		}
	}
	for _, kind := range []string{"function", "method"} {
		nodes, err := rd.nodes(kind)
		if err != nil {
			return err
		}
		for _, n := range nodes {
			if !counted(n.File) {
				continue
			}
			if id, s := sub(n.File); s != nil {
				s.Functions++
				m.components[id].Functions++
			}
		}
	}
	between := map[string]map[[2]string]int{}
	for _, kind := range []string{"calls", "imports"} {
		edges, err := rd.s.EdgesOfKind(rd.ctx, rd.repo, kind)
		if err != nil {
			return err
		}
		if kind == "imports" {
			edges = importsOnce(edges)
		}
		for _, e := range edges {
			fa, okA := identityFile(e.Source)
			fb, okB := identityFile(e.Target)
			if !okA || !okB || !counted(fa) {
				continue
			}
			a, sa := sub(fa)
			b, sb := sub(fb)
			switch {
			case sa == nil || sb == nil || sa == sb:
			case a != b:
				sa.CallsOut++
				sb.CallsIn++
			default:
				if between[a] == nil {
					between[a] = map[[2]string]int{}
				}
				between[a][[2]string{sa.Name, sb.Name}]++
			}
		}
	}
	for id, subs := range inner {
		c := m.components[id]
		for _, s := range subs {
			c.Subfolders = append(c.Subfolders, *s)
		}
		sort.Slice(c.Subfolders, func(i, j int) bool {
			a, b := c.Subfolders[i], c.Subfolders[j]
			if x, y := a.CallsIn+a.CallsOut, b.CallsIn+b.CallsOut; x != y {
				return x > y
			}
			return a.Name < b.Name
		})
		for k, n := range between[id] {
			c.Between = append(c.Between, archBetween{k[0], k[1], n})
		}
		sort.Slice(c.Between, func(i, j int) bool {
			a, b := c.Between[i], c.Between[j]
			if a.Count != b.Count {
				return a.Count > b.Count
			}
			if a.Source != b.Source {
				return a.Source < b.Source
			}
			return a.Target < b.Target
		})
	}
	return nil
}

// keepingEdges is the reader for an answer that reads the edges of a kind
// more than once. No part may change what an edge holds.
func (rd *reader) keepingEdges() *reader {
	return &reader{ctx: rd.ctx, s: &edgesKept{Store: rd.s, kinds: map[string][]contract.Edge{}}, repo: rd.repo}
}

// importsOnce counts an import once per importing file and imported folder in
// Go: there one import names a package, and an edge is stored for each of its
// files.
func importsOnce(edges []contract.Edge) []contract.Edge {
	seen := map[[2]string]bool{}
	out := make([]contract.Edge, 0, len(edges))
	for _, e := range edges {
		if from, ok := identityFile(e.Source); ok && strings.HasSuffix(from, ".go") && !strings.HasPrefix(e.Target, "external:") {
			to, _ := identityFile(e.Target)
			k := [2]string{from, path.Dir(to)}
			if seen[k] {
				continue
			}
			seen[k] = true
		}
		out = append(out, e)
	}
	return out
}

// callsStore leaves the imports inside the repository out.
type callsStore struct{ store.Store }

func (c callsStore) EdgesOfKind(ctx context.Context, repository, kind string) ([]contract.Edge, error) {
	list, err := c.Store.EdgesOfKind(ctx, repository, kind)
	if err != nil || kind != "imports" {
		return list, err
	}
	var out []contract.Edge
	for _, e := range list {
		if strings.HasPrefix(e.Target, "external:") {
			out = append(out, e)
		}
	}
	return out, nil
}

type edgesKept struct {
	store.Store
	mu    sync.Mutex
	kinds map[string][]contract.Edge
}

func (k *edgesKept) EdgesOfKind(ctx context.Context, repository, kind string) ([]contract.Edge, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	key := repository + "\x00" + kind
	if list, ok := k.kinds[key]; ok {
		return list, nil
	}
	list, err := k.Store.EdgesOfKind(ctx, repository, kind)
	if err == nil {
		k.kinds[key] = list
	}
	return list, err
}
