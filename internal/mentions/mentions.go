// Package mentions finds what a document names: files, routes, services,
// tables and functions of the repository, without a model. The reader for
// decision records (internal/decision, rows DR-N1 to DR-N7 of
// docs/contract/claims/decision-records.md) and the overview page
// (internal/pages, with the rows MN-1 and MN-2 of
// docs/contract/claims/mentions.md) use the same code.
package mentions

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// Mention is something of the repository that a document names.
type Mention struct {
	// Kind is file, record, route, service, table or symbol.
	Kind string `json:"kind"`
	// Written is the name as the text writes it.
	Written string `json:"written"`
	// Targets are the paths or identities it leads to: one, or for a route
	// path without a method every route with that path. Empty with a Reason.
	Targets []string `json:"targets,omitempty"`
	Line    int      `json:"line"`
	Row     string   `json:"row"`
	// Provenance is fact where the text gives the place itself, inferred
	// where only the name agrees; Assumption then says what it rests on.
	Provenance string  `json:"provenance,omitempty"`
	Confidence float64 `json:"confidence,omitempty"`
	Assumption string  `json:"assumption,omitempty"`
	Reason     Reason  `json:"reason,omitempty"`
}

// The assumptions of mentions found by a name alone.
const (
	AssumptionFile    = "DR-V1"
	AssumptionRoute   = "DR-V2"
	AssumptionService = "DR-V3"
	AssumptionTable   = "MN-V1"
	AssumptionSymbol  = "MN-V2"
)

// AssumptionTexts are the sentences the assumptions are shown with.
var AssumptionTexts = map[string]string{
	AssumptionFile:    "The record means the only file of this repository with that name.",
	AssumptionRoute:   "The record means this repository's route with that address, not another system's.",
	AssumptionService: "The record means the service with that name.",
	AssumptionTable:   "The document means the table with that name.",
	AssumptionSymbol:  "The document means the function, class or command with that name.",
}

// inferred is the confidence of an assumption nobody has checked yet.
const inferred = 0.3

var (
	// CodeSpan is a name in code marks.
	CodeSpan   = regexp.MustCompile("(`+)([^`]+)(`+)")
	pathName   = regexp.MustCompile(`^(?:\.{0,2}/)?[\p{L}\p{M}\p{N}_@+~$()\[\]\-.]+(?:/[\p{L}\p{M}\p{N}_@+~$()\[\]\-.]+)*$`)
	place      = regexp.MustCompile(`(?::\d+(?:[-:]\d+)*|#L\d+(?:-L?\d+)?)$`)
	extension  = regexp.MustCompile(`^\.[A-Za-z][A-Za-z0-9]{0,9}$`)
	routeForm  = regexp.MustCompile(`\b(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)\s+(/[^\s` + "`" + `"'|,;]*)`)
	routeOnly  = regexp.MustCompile(`^/[^\s/]+/[^\s]+$`)
	routeParam = regexp.MustCompile(`^(?::[\w]+[?]?|\{[^{}]*\}|<[^<>]*>|\[[^\[\]]*\]|\$\{[^{}]*\})$`)
)

// known are extensions of source, configuration and documents. Only a path
// with one of them is reported as missing: "origin/main" and "and/or" name no
// file.
var known = map[string]bool{
	".go": true, ".ts": true, ".tsx": true, ".js": true, ".jsx": true, ".mjs": true, ".cjs": true, ".vue": true, ".svelte": true,
	".py": true, ".rs": true, ".java": true, ".kt": true, ".kts": true, ".scala": true, ".rb": true, ".php": true, ".cs": true,
	".dart": true, ".swift": true, ".c": true, ".h": true, ".cc": true, ".cpp": true, ".hpp": true, ".m": true, ".ex": true, ".exs": true,
	".clj": true, ".sql": true, ".prisma": true, ".proto": true, ".graphql": true, ".sh": true, ".ps1": true,
	".json": true, ".yaml": true, ".yml": true, ".toml": true, ".xml": true, ".gradle": true, ".tf": true, ".properties": true,
	".md": true, ".mdx": true, ".adoc": true, ".rst": true, ".html": true, ".css": true, ".scss": true,
}

// withoutExtension are build files that are known by their name alone.
var withoutExtension = map[string]bool{"Dockerfile": true, "Makefile": true, "Justfile": true, "Procfile": true, "Jenkinsfile": true}

// data are the extensions of configuration and data. A bare name such as
// index.json often is a file of an installation or a tool's output, so the
// only file of that name says nothing. With a folder it counts.
var data = map[string]bool{".json": true, ".yaml": true, ".yml": true, ".toml": true, ".xml": true, ".properties": true}

// methodNext is another method after a path: "GET / POST /orders" names one
// address.
var methodNext = regexp.MustCompile(`^\s*(?:GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)\s`)

// Find reads the rows from the lines of the document at from, as Blank
// leaves them: code blocks hold examples and are not read. It answers false when the time of
// the pass ended before the text; late may be nil.
func (x *Names) Find(from string, lines []string, late func() bool) ([]Mention, bool) {
	seen := map[string]bool{}
	var out []Mention
	add := func(m *Mention, line int) {
		if m == nil {
			return
		}
		key := m.Kind + "\x00" + strings.Join(m.Targets, "\x00")
		if len(m.Targets) == 0 {
			key += "\x00" + m.Written
		}
		if seen[key] {
			return
		}
		seen[key] = true
		m.Line = line
		out = append(out, *m)
	}
	for i, text := range lines {
		if late != nil && late() {
			return out, false
		}
		if strings.TrimSpace(text) == "" {
			continue
		}
		for _, k := range Links(text) {
			add(x.linked(from, k.Target), i+1)
		}
		if strings.Contains(text, " /") {
			for _, m := range routeForm.FindAllStringSubmatchIndex(text, -1) {
				p := text[m[4]:m[5]]
				if p == "/" && methodNext.MatchString(text[m[5]:]) {
					continue
				}
				p = strings.TrimSuffix(strings.TrimRight(escaped.ReplaceAllString(p, "$1"), `.:)\`), "**")
				if !strings.HasSuffix(p, "/*") {
					p = strings.TrimRight(p, ".:)*") // the end of an emphasis
				}
				add(x.route(text[m[2]:m[3]], p), i+1)
			}
		}
		if !strings.Contains(text, "`") {
			continue
		}
		for _, m := range CodeSpan.FindAllStringSubmatch(text, -1) {
			if len(m[1]) == len(m[3]) {
				add(x.named(from, strings.Trim(m[2], " +")), i+1)
			}
		}
	}
	return out, true
}

func fact(kind, written, target, row string) *Mention {
	return &Mention{Kind: kind, Written: written, Targets: []string{target}, Row: row, Provenance: "fact", Confidence: 1}
}

func byName(kind, written, assumption, row string, targets ...string) *Mention {
	return &Mention{Kind: kind, Written: written, Targets: targets, Row: row, Provenance: "inferred", Confidence: inferred, Assumption: assumption}
}

// linked reads a link: another record (DR-N4), a file (DR-N1), or a file that
// is not there (DR-N3).
func (x *Names) linked(from, target string) *Mention {
	if External(target) || strings.HasPrefix(target, "#") || !certain(target) {
		return nil
	}
	if p := x.recordAt(from, target); p != "" {
		if p == from {
			return nil
		}
		return fact("record", target, p, "DR-N4")
	}
	for _, p := range LinkPaths(from, target) {
		if x.files[p] {
			return fact("file", target, p, "DR-N1")
		}
		if known[strings.ToLower(path.Ext(p))] {
			return x.missing(target, p)
		}
	}
	return nil
}

// certain says whether a text can be a whole path of this repository: not one
// with folders left out ("web/.../x.ts"), of a home folder, a variable or an
// installed package.
func certain(p string) bool {
	if strings.HasPrefix(p, "~") || strings.HasPrefix(p, "$") || strings.HasPrefix(p, "@") || strings.Contains(p, "…") {
		return false
	}
	return !slices.ContainsFunc(strings.Split(p, "/"), func(s string) bool {
		return s == "node_modules" || len(s) > 2 && strings.Trim(s, ".") == ""
	})
}

// missing states a file that the repository does not have. A file the scanner
// saw but did not read is there, so it is not stated.
func (x *Names) missing(written string, paths ...string) *Mention {
	for _, p := range paths {
		for q := p; q != "."; q = path.Dir(q) {
			if x.skipped[q] {
				return nil
			}
		}
	}
	return &Mention{Kind: "file", Written: written, Row: "DR-N3", Reason: FileMissing}
}

// named reads a name in code marks: a service, a route path, another record
// or a file. A name that is also a folder at the root, in the record's package
// or beside its folder may mean the folder and not the service.
func (x *Names) named(from, name string) *Mention {
	near := x.near(from)
	if s := x.services[name]; len(s) > 0 && !x.dirs[name] && !x.dirs[path.Join(near, name)] && !x.dirs[path.Join(path.Dir(near), name)] {
		if len(s) > 1 {
			return &Mention{Kind: "service", Written: name, Row: "DR-N7", Reason: ServiceSeveral}
		}
		return byName("service", name, AssumptionService, "DR-N7", s[0].Identity)
	}
	if s := x.folders[strings.Trim(strings.TrimPrefix(name, "./"), "/")]; len(s) == 1 && !strings.HasPrefix(name, "/") && strings.Contains(strings.Trim(name, "/"), "/") {
		return fact("service", name, s[0].Identity, "DR-N7")
	}
	if routeOnly.MatchString(name) {
		if m := x.route("", name); m != nil {
			return m
		}
	}
	if x.records != nil {
		if p := x.records.RecordNamed(name); p != "" && p != from {
			return byName("record", name, AssumptionFile, "DR-N4", p)
		}
	}
	if m := x.file(from, name); m != nil {
		return m
	}
	return x.byItsName(name)
}

// file reads a path in code marks. The path counts from the root, from the
// record's folder or from a folder above it, as in a package that keeps its
// own records.
func (x *Names) file(from, name string) *Mention {
	p := place.ReplaceAllString(name, "")
	base := path.Base(p)
	if !certain(p) {
		return nil
	}
	if !pathName.MatchString(p) || !extension.MatchString(path.Ext(base)) && !withoutExtension[base] && !(strings.Contains(p, "/") && x.files[strings.TrimPrefix(p, "/")]) {
		return nil
	}
	absolute := strings.HasPrefix(p, "/")
	p = strings.TrimPrefix(p, "/")
	var tried, found []string
	folder := false // one of the paths tried has a folder that is there
	for dir := path.Dir(from); ; dir = path.Dir(dir) {
		full := path.Join(dir, p)
		if !strings.HasPrefix(full, "../") && !slices.Contains(tried, full) {
			tried = append(tried, full)
			folder = folder || x.dirs[path.Dir(full)]
			if x.files[full] {
				found = append(found, full)
			}
		}
		if dir == "." || strings.HasPrefix(p, "../") || strings.HasPrefix(p, "./") {
			break
		}
	}
	slashed := strings.Contains(strings.TrimPrefix(p, "./"), "/")
	ext := strings.ToLower(path.Ext(base))
	if absolute {
		// "/config/app.yaml" is as well a place on a machine or an address.
		found = nil
	}
	switch {
	case len(found) == 1 && x.isRecord(found[0]):
		if found[0] == from {
			return nil
		}
		return fact("record", name, found[0], "DR-N4")
	case len(found) == 1 && slashed:
		return fact("file", name, found[0], "DR-N1")
	case len(found) > 1 && slashed:
		return &Mention{Kind: "file", Written: name, Row: "DR-N2", Reason: FileSeveral}
	}
	var ends []string
	clean := strings.TrimPrefix(p, "./")
	for _, f := range x.byBase[base] {
		if (f == clean || strings.HasSuffix(f, "/"+clean)) && !InTestData(f) {
			ends = append(ends, f)
		}
	}
	first, _, _ := strings.Cut(clean, "/")
	switch {
	case len(ends) == 1 && ends[0] == from:
		return nil
	case len(ends) > 0 && data[ext] && (!slashed || absolute):
		return nil
	case len(ends) == 1 && x.isRecord(ends[0]):
		return byName("record", name, AssumptionFile, "DR-N4", ends[0])
	case len(ends) == 1:
		return byName("file", name, AssumptionFile, "DR-N2", ends[0])
	case len(ends) > 1 && slashed:
		return &Mention{Kind: "file", Written: name, Row: "DR-N2", Reason: FileSeveral}
	case slashed && !absolute && !host(p) && known[ext] && (strings.HasPrefix(p, "./") || strings.HasPrefix(p, "../") || folder || x.dirNames[first] && !data[ext]):
		return x.missing(name, tried...)
	}
	return nil
}

// host says whether a path starts with a domain name ("example.org/a.json").
func host(p string) bool {
	first, _, _ := strings.Cut(p, "/")
	return strings.Contains(strings.TrimLeft(first, "."), ".")
}

// route finds the routes with a method and a path (DR-N5) or with a path
// alone (DR-N6). Parameter names do not count. Two routes with the same
// method and path belong to different applications, so neither is taken.
func (x *Names) route(method, p string) *Mention {
	written, row := strings.TrimSpace(method+" "+p), "DR-N5"
	if method == "" {
		row = "DR-N6"
	}
	if i := strings.IndexAny(p, "?#"); i > 0 && !strings.HasSuffix(p, "?") {
		p = p[:i]
	}
	var ids []string
	methods := map[string]bool{}
	for _, r := range x.routes[routePattern(p)] {
		if method != "" && r.Method != method {
			continue
		}
		if methods[r.Method] {
			return &Mention{Kind: "route", Written: written, Row: row, Reason: RouteSeveral}
		}
		methods[r.Method] = true
		ids = append(ids, r.Identity)
	}
	switch {
	case len(ids) > 0:
		slices.Sort(ids)
		return byName("route", written, AssumptionRoute, row, ids...)
	case method != "" && strings.Trim(p, "/.") != "":
		return &Mention{Kind: "route", Written: written, Row: row, Reason: RouteMissing}
	}
	return nil
}

// routePattern is a route path with every parameter written as {}.
func routePattern(p string) string {
	parts := strings.Split(strings.TrimSuffix(p, "/"), "/")
	for i, s := range parts {
		if routeParam.MatchString(s) {
			parts[i] = "{}"
		}
	}
	return strings.Join(parts, "/")
}
