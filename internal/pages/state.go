package pages

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The states of a statement and of a place.
const (
	Current = "current"
	Changed = "changed"
	Gone    = "gone"
)

// PlaceState is a place of a stored page against the current index.
type PlaceState struct {
	// Now is the place as it stands now: its file and line lead the links.
	// For a place that is gone it is the stored one.
	Now   Place
	State string
	// Reason is the sentence shown, empty for a current place.
	Reason string
	// Lines are the lines of a document the place names, as they stand on the
	// disk now, from Now.Line on: credentials masked, characters that do not
	// show left out, a very long line cut. They are nil when the lines are not
	// found unchanged, and without a checkout.
	Lines []string
	// counts are the numbers of files, calls and uses that were given and
	// changed, with the sentence. They change with every file somebody adds,
	// so only a statement that repeats the number is marked.
	counts map[string]string
}

// Review of a stored page against the current index.
type Review struct {
	Places map[string]PlaceState
	// NewSince names parts, tables and outside systems that a package holds
	// now and that the index did not have when the page was written.
	NewSince []string
	// Changed is the number of statements that refer to changed code, and
	// Total that of all statements.
	Changed, Total int
}

// Index is what a page is compared with: the places of the current index and
// the package it would give. It holds for one index run.
type Index struct {
	facts *facts
	// Package is what the agent would get now.
	Package *Package
}

// ReadIndex prepares the comparison.
func ReadIndex(ctx context.Context, src Source) (*Index, error) {
	f, err := collect(ctx, src)
	if err != nil {
		return nil, err
	}
	p, err := f.build(ctx)
	if err != nil {
		return nil, err
	}
	return &Index{facts: f, Package: p}, nil
}

// Refresh forgets the documents read so far: they are compared as they stand
// on the disk.
func (x *Index) Refresh() { x.facts.disk.lines = map[string][]string{} }

// Compare applies the rules of outdated pages: hashes first, then the lines
// the agent was given, made again from the current index. Line numbers alone
// change nothing.
func (x *Index) Compare(ctx context.Context, p *Page) (Review, error) {
	out := Review{Places: map[string]PlaceState{}, Total: p.Statements()}
	var ids []string
	var again []*Place
	for _, was := range p.Places {
		for _, a := range was.Anchors {
			ids = append(ids, a.Identity)
		}
		if now := x.facts.places[was.Key]; now != nil {
			again = append(again, now)
		}
	}
	nodes, err := x.facts.nodesOf(ctx, ids)
	if err != nil {
		return out, err
	}
	if err := x.facts.complete(ctx, again); err != nil {
		return out, err
	}
	for id, was := range p.Places {
		if was.Kind == KindDocument {
			out.Places[id] = x.document(was)
			continue
		}
		st := PlaceState{Now: was, State: Current}
		now := x.facts.places[was.Key]
		if now != nil {
			st.Now = *now
		}
		for _, a := range was.Anchors {
			n, ok := nodes[a.Identity]
			switch {
			case !ok:
				st.State, st.Reason = Gone, gone(a.Name, a.File)
			case st.State == Current && a.Hash != "" && n.ContentHash != a.Hash:
				st.State, st.Reason = Changed, a.Name+" in "+n.File+" changed since this was written."
			}
			if st.State == Gone {
				break
			}
		}
		if st.State == Current {
			switch {
			case now == nil:
				st.State, st.Reason = Gone, gone(was.Name, was.File)
			case was.Name != now.Name || was.Kind != KindNotRead && !slices.Equal(firm(was.Facts), firm(now.Facts)):
				st.State, st.Reason = Changed, different(was, *now)
			case was.Note != "" && now.Note != was.Note && x.facts.disk.read(now.File) != nil:
				st.State, st.Reason = Changed, "The comment that describes "+now.Name+" in "+now.File+" changed since this was written."
			}
		}
		if st.State == Gone {
			st.Now = was
		}
		if st.State == Current {
			for _, old := range was.Facts {
				if (loose.MatchString(old) || was.Kind == KindNotRead) && !slices.Contains(now.Facts, old) {
					for _, n := range numbersIn(old) {
						if st.counts == nil {
							st.counts = map[string]string{}
						}
						st.counts[n] = different(Place{Facts: append([]string{old}, was.Facts...)}, *now)
					}
				}
			}
		}
		out.Places[id] = st
	}
	for _, s := range p.Sections {
		for _, st := range s.Statements {
			if state, _ := out.Statement(st); state != Current {
				out.Changed++
			}
		}
	}
	known := map[string]bool{}
	for _, k := range p.Known {
		known[k] = true
	}
	for _, id := range sortedNumbers(x.Package.Places) {
		place := x.Package.Places[id]
		if (place.Kind == KindPart || place.Kind == KindTable || place.Kind == KindOutside) && !known[place.known()] && !slices.Contains(out.NewSince, place.Name) {
			out.NewSince = append(out.NewSince, place.Name)
		}
	}
	return out, nil
}

// document compares an excerpt with the document on the disk. Without a
// checkout here nothing is known, and nothing is marked.
func (x *Index) document(was Place) PlaceState {
	st := PlaceState{Now: was, State: Current}
	if x.facts.disk.root == "" {
		return st
	}
	lines := x.facts.disk.read(was.File)
	if lines == nil {
		st.State, st.Reason = Gone, was.File+" is no longer there or cannot be read."
		return st
	}
	line, times := 0, 0
	if was.Excerpt != nil {
		line, times = findLines(lines, *was.Excerpt)
	}
	if times != 1 {
		st.State, st.Reason = Changed, "The part of "+was.File+" this rests on changed since this was written."
		return st
	}
	st.Now.Line = line
	for _, l := range lines[line-1 : line-1+was.Excerpt.Lines] {
		st.Lines = append(st.Lines, cutLine(strings.TrimRight(visible(l), " ")))
	}
	return st
}

// maxShownLine is the most bytes of one line of a document that are shown, as
// in the source view.
const maxShownLine = 4096

func cutLine(s string) string {
	if len(s) <= maxShownLine {
		return s
	}
	cut := maxShownLine
	for !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + " …"
}

// Statement is the state of a statement: the first of its places that is not
// current gives the reason, one that is gone before one that changed.
func (r Review) Statement(st Statement) (state, reason string) {
	state = Current
	for _, ref := range st.Refs {
		p := r.Places[ref]
		if p.State == Gone && state != Gone || p.State == Changed && state == Current {
			state, reason = p.State, p.Reason
		}
	}
	if state != Current {
		return state, reason
	}
	for _, n := range numbersIn(codeMark.ReplaceAllString(st.Text, "`")) {
		for _, ref := range st.Refs {
			if reason := r.Places[ref].counts[n]; reason != "" {
				return Changed, reason
			}
		}
	}
	return Current, ""
}

// loose are the facts that count files, calls and uses, and those that say how
// many uses were not read: what the code does with tables is in the others.
var loose = regexp.MustCompile(`^(?:called from|used at) \d+ |^(?:may (?:use|be used)|there may be) .*couldn't read \d+ uses?$|^\d+ (?:files?|calls?|uses?|classes|class|functions?|methods?)(?: \(|$)`)

func firm(facts []string) []string {
	return slices.DeleteFunc(slices.Clone(facts), loose.MatchString)
}

func gone(name, file string) string {
	if file == "" {
		return name + " is no longer in the index."
	}
	return name + " is no longer in " + file + "."
}

// different says what changed in the line of a place: "orders-service now has
// 5 routes; it had 2 when this was written."
func different(was, now Place) string {
	if now.Kind == KindNotRead && len(was.Facts) > 0 && len(now.Facts) > 0 {
		return now.Name + ": " + now.Facts[0] + " now, " + was.Facts[0] + " when this was written."
	}
	for _, old := range was.Facts {
		if slices.Contains(now.Facts, old) {
			continue
		}
		n, noun, ok := counted(old)
		if !ok {
			continue
		}
		for _, f := range now.Facts {
			if m, other, ok := counted(f); ok && other == noun && m != n {
				f, _, _ = strings.Cut(f, ":")
				return fmt.Sprintf("%s now has %s; it had %d when this was written.", now.Name, f, n)
			}
		}
		if !countsNoun(now.Facts, noun) {
			old, _, _ = strings.Cut(old, ":")
			return fmt.Sprintf("%s had %s when this was written; it has none now.", now.Name, old)
		}
	}
	for _, f := range now.Facts {
		if !slices.Contains(was.Facts, f) {
			if _, noun, ok := counted(f); ok && !countsNoun(was.Facts, noun) {
				f, _, _ = strings.Cut(f, ":")
				return fmt.Sprintf("%s now has %s; it had none when this was written.", now.Name, f)
			}
		}
	}
	if now.Kind == KindRoute || now.Kind == KindCommand || now.Kind == KindCode || now.Kind == KindTable {
		return "What Graphvein reads about " + now.Name + " changed since this was written."
	}
	return now.Name + " changed since this was written."
}

func countsNoun(facts []string, noun string) bool {
	return slices.ContainsFunc(facts, func(f string) bool {
		_, other, ok := counted(f)
		return ok && other == noun
	})
}

// counted reads a fact that is a number with its noun, in its singular form.
func counted(f string) (n int, noun string, ok bool) {
	f, _, _ = strings.Cut(f, ":")
	number, noun, _ := strings.Cut(f, " ")
	n, err := strconv.Atoi(number)
	if err != nil || strings.Contains(noun, " ") || noun == "" {
		return 0, "", false
	}
	if strings.HasSuffix(noun, "ies") {
		return n, strings.TrimSuffix(noun, "ies") + "y", true
	}
	return n, strings.TrimSuffix(noun, "s"), true
}

// sortedNumbers are the numbers of a package in their order: p1, p2, p10.
func sortedNumbers(places map[string]Place) []string {
	out := make([]string, 0, len(places))
	for id := range places {
		out = append(out, id)
	}
	slices.SortFunc(out, func(a, b string) int {
		if a[0] != b[0] {
			return int(a[0]) - int(b[0])
		}
		x, _ := strconv.Atoi(a[1:])
		y, _ := strconv.Atoi(b[1:])
		return x - y
	})
	return out
}
