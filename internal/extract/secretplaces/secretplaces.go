// Package secretplaces records where a repository's files hold a password, a
// token or a private key: rows SO-1 to SO-8, SO-20, SO-21, SO-24 and SO-25 of
// docs/contract/claims/security-overview.md (ADR 0142).
//
// A place is inferred: the name or the format of a text says that it is a
// password (Family). It has a name, a form, a line and nothing else about the
// text: no value, no part, length or hash of one leaves this package,
// also not in an error. A form no row names gives nothing (SO-D).
package secretplaces

import (
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Attribute is the file node attribute that holds a file's places.
const Attribute = "secret_places"

// FailedCode is the diagnostic of a file this pass could not read. The other
// facts of the file stay.
const FailedCode = "secret_places_unread"

// Forms of a place.
const (
	PrivateKey   = "private_key"
	ServiceToken = "service_token"
	Address      = "address"
	FixedValue   = "fixed_value"
)

// Family is a way a place is recognised. Its places share one assumption, which
// Assumes names, and one confidence.
type Family struct {
	Assumes    string
	Confidence float64
	// Right of Judged claims on public repositories were a password, a token
	// or a key.
	Right, Judged int
}

var (
	// ByName are the places a name or a form gives (SO-3 to SO-7, SO-24,
	// SO-25), without the private keys and tokens of the same sample: the
	// lower bound of the 95% Wilson interval, rounded to one decimal.
	ByName = Family{Assumes: "by_name", Confidence: 0.6, Right: 46, Judged: 60}
	// ByFormat are private keys and tokens in the format of one service (SO-1,
	// SO-2), judged in both samples: the band of 5 to 29 claims, at most 0.6.
	ByFormat = Family{Assumes: "by_format", Confidence: 0.6, Right: 10, Judged: 10}
)

// FamilyOf is the family of a place of this form.
func FamilyOf(form string) Family {
	if form == PrivateKey || form == ServiceToken {
		return ByFormat
	}
	return ByName
}

// Row is one row of the contract.
type Row struct{ ID, Form string }

// Contract lists the rows in table order; SO-D is the default.
var Contract = []Row{
	{"SO-1", PrivateKey},
	{"SO-2", ServiceToken},
	{"SO-3", Address},
	{"SO-4", FixedValue},
	{"SO-5", FixedValue},
	{"SO-6", FixedValue},
	{"SO-7", ""},  // a default: a fixed value or an address
	{"SO-8", ""},  // the group of the file
	{"SO-20", ""}, // the name that is shown
	{"SO-21", ""}, // how much of a file was read
	{"SO-24", FixedValue},
	{"SO-25", FixedValue},
	{"SO-D", ""},
}

// claimTag is a test-only hook every branch reports its row to.
var claimTag func(row string)

func tag(row string) {
	if claimTag != nil {
		claimTag(row)
	}
}

// Place is one password, token or key a file holds.
type Place struct {
	Row, Form string
	// Name is what the value is given to, "" when nothing names it.
	Name string
	Line int
	// Service is the service whose tokens have this form (SO-2).
	Service string
	// Setting is the variable whose absence makes the value apply (SO-7).
	Setting string
	// Condition says that the value is one branch of a condition (SO-5).
	Condition bool
	// Local says that the address is on the machine itself (SO-3).
	Local bool
	// ToReplace says that the text looks like one to be replaced.
	ToReplace bool
	// Public says that the service means the key to be public (SO-2).
	Public bool
	// InTest says that the place stands in a Rust module that is built for
	// tests only (SO-8): it counts in the group test, whatever the file's is.
	InTest bool
}

// File is what one file holds.
type File struct {
	Group  string
	Places []Place
	// Part says why the file was not read in full, "" when it was.
	Part string
}

// Reasons of a file that was not read in full. Private keys and tokens of
// known services were looked for in all of it.
const (
	// LongLines: lines of a program over maxLine characters were left out.
	LongLines = "long_lines"
	// TooLarge: the file is over maxSize.
	TooLarge = "too_large"
)

// maxSize is the largest file read for names and values. The parser of
// programs stops at the same size.
const maxSize = 2 << 20

// Reading is how much of a file's text the rows are looked for in.
type Reading int

const (
	// ReadKeys: private keys only (lock files, bundles, source maps).
	ReadKeys Reading = iota
	// ReadTokens: private keys and tokens of known services (prose, files
	// of translations, kinds of files no row names).
	ReadTokens
	// ReadAll: every row.
	ReadAll
)

// ReadingOf says what the rows are looked for in a file of this name.
func ReadingOf(file string) Reading {
	switch {
	case noFacts.MatchString(file):
		return ReadKeys
	case kindOf(file) == kindNone:
		return ReadTokens
	}
	return ReadAll
}

// Link reads every retained source. rules are the user's test and
// documentation folders. A failure in one file is that file's diagnostic.
func Link(sources map[string][]byte, tests, docs testscope.Rules) (map[string]File, []contract.Diagnostic) {
	files := make([]string, 0, len(sources))
	for f := range sources {
		files = append(files, f)
	}
	sort.Strings(files)
	out := map[string]File{}
	var diagnostics []contract.Diagnostic
	groups := make(map[string]string, len(files))
	for _, f := range files {
		groups[f] = Group(f, tests, docs)
	}
	copied := copiedEnv(sources, files)
	found := make([]readFile, len(files))
	inParallel(len(files), func(i int, w *worker) {
		f, group := files[i], groups[files[i]]
		text := string(sources[f])
		if (group == GroupCode || group == GroupDeployment) && (apiDescription(f, text) || generatedDescription(f, text)) {
			group = GroupDocumentation
		}
		if group == GroupDeployment && copied[f] {
			group = GroupExample
		}
		found[i].group = group
		found[i].places, found[i].part, found[i].ok = read(f, text, group, w)
	})
	var held []string // files whose group their use may decide
	for i, f := range files {
		group, places, part := found[i].group, found[i].places, found[i].part
		if !found[i].ok {
			diagnostics = append(diagnostics, contract.Diagnostic{Type: "diagnostic", File: f, Severity: "warning", Code: FailedCode,
				Message: f + ": Graphvein couldn't look for passwords and tokens in this file"})
			continue
		}
		if len(places) > 0 || part != "" {
			out[f] = File{Group: group, Places: places, Part: part}
			if group == GroupCode || group == GroupDeployment {
				held = append(held, f)
			}
		}
	}
	for f := range workflowFiles(sources, held, func(f string) string { return groups[f] }) {
		read := out[f]
		read.Group = GroupCI
		out[f] = read
	}
	return out, diagnostics
}

// readFile is what read gave for one file.
type readFile struct {
	group, part string
	places      []Place
	ok          bool
}

// worker is what the reading of one file leaves for the next.
type worker struct {
	// names are the names of programs looked at, and whether each is secret.
	names map[string]bool
	// tokens is the room of the last program's tokens.
	tokens []token
}

// inParallel calls do for 0..n-1 on every processor.
func inParallel(n int, do func(i int, w *worker)) {
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), n) {
		wg.Go(func() {
			w := &worker{names: map[string]bool{}}
			for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
				do(i, w)
			}
		})
	}
	wg.Wait()
}

// read finds the places of one file. w keeps what is decided about a name
// of a program for the next file. The text of a panic could quote the
// source, so it is dropped.
func read(file, source, group string, w *worker) (places []Place, part string, ok bool) {
	defer func() {
		if recover() != nil {
			places, part, ok = nil, "", false
		}
	}()
	r := &reader{file: file, source: source, group: group, kind: kindOf(file), worker: w}
	r.privateKeys()
	r.serviceTokens()
	r.shell = environmentFile(file) || shellFile.MatchString(file)
	switch {
	case r.kind != kindNone && len(source) > maxSize:
		r.part = TooLarge
	case r.kind == kindYAML:
		r.yaml()
	case r.kind == kindLines:
		r.lines()
	case r.kind == kindCode:
		r.code()
	}
	if strings.HasSuffix(file, ".rs") && group != GroupTest && len(r.places) > 0 {
		inside := testModules(source)
		for i := range r.places {
			r.places[i].InTest = inside(r.places[i].Line)
		}
	}
	if r.part != "" {
		tag("SO-21")
	}
	sort.SliceStable(r.places, func(i, j int) bool { return r.places[i].Line < r.places[j].Line })
	type key struct {
		row, name string
		line      int
	}
	seen := map[key]bool{}
	for _, p := range r.places {
		k := key{p.Row, p.Name, p.Line}
		if !seen[k] {
			seen[k] = true
			tag(p.Row)
			places = append(places, p)
		}
	}
	if len(places) == 0 {
		tag("SO-D")
	}
	return places, r.part, true
}

// Value is the stored form of a file's places.
func Value(f File) map[string]any {
	places := make([]any, 0, len(f.Places))
	for _, p := range f.Places {
		family := FamilyOf(p.Form)
		m := map[string]any{"row": p.Row, "form": p.Form, "name": p.Name, "line": p.Line,
			"provenance": "inferred", "confidence": family.Confidence, "assumes": family.Assumes}
		if p.Service != "" {
			m["service"] = p.Service
		}
		if p.Setting != "" {
			m["setting"] = p.Setting
		}
		if p.Condition {
			m["condition"] = true
		}
		if p.Local {
			m["local"] = true
		}
		if p.ToReplace {
			m["to_replace"] = true
		}
		if p.Public {
			m["public"] = true
		}
		if p.InTest {
			m["in_test"] = true
		}
		places = append(places, m)
	}
	out := map[string]any{"group": f.Group, "places": places}
	if f.Part != "" {
		out["part"] = f.Part
	}
	return out
}

// rustTests matches the start of a module or function that Rust builds for
// tests only.
var rustTests = regexp.MustCompile(`(?m)^([ \t]*)#\[cfg\(\s*(?:test|all\(\s*test\s*,[^()]*\))\s*\)\]`)

// testModules reports the lines of a Rust file that stand in an item under
// #[cfg(test)]. An item ends at the first line that closes a bracket as far
// left as its attribute stands, which is how rustfmt writes it; one that never
// does so ends nowhere and holds nothing.
func testModules(source string) func(line int) bool {
	type span struct{ from, to int }
	var spans []span
	for _, m := range rustTests.FindAllStringSubmatchIndex(source, -1) {
		indent := source[m[2]:m[3]]
		first := 1 + strings.Count(source[:m[0]], "\n")
		opened := false
		for i, text := range strings.Split(source[m[1]:], "\n") {
			if i > 0 && !opened && strings.HasSuffix(strings.TrimRight(text, " \t\r"), ";") {
				break // mod tests;
			}
			opened = opened || strings.Contains(text, "{")
			if i > 0 && opened && strings.HasPrefix(text, indent+"}") {
				spans = append(spans, span{first, first + i})
				break
			}
		}
	}
	return func(line int) bool {
		for _, s := range spans {
			if s.from <= line && line <= s.to {
				return true
			}
		}
		return false
	}
}
