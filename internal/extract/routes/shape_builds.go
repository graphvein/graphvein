package routes

import (
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/routeshape"
	"github.com/graphvein/graphvein/internal/lang/typescript"
)

// Packages of the workspace read through their build (row SH-E50). A
// package whose entry is a build output the checkout does not hold is not
// read by the plain module resolver. A route for which that stops the
// reading is read again with the sources rows WS-1 and WS-2 of
// docs/lang/typescript-structure.md name for such outputs, and what only
// the second reading finds rests on the assumption WS-V1.

// withBuilds is the route's shape read through the workspace's builds, or
// shape when they read no more.
func (l *shapeLinker) withBuilds(n *contract.Node, framework string, shape *routeshape.Shape) *routeshape.Shape {
	before := stops(shape)
	if before == 0 {
		return shape
	}
	if l.built == nil {
		l.built = &shapeLinker{}
		if modules := l.r.modules.NewBuilt(); modules != nil {
			l.built = &shapeLinker{r: &resolver{files: l.r.files, objects: map[string]string{}, objectFiles: map[string]string{}, objectScopes: map[string]int{}, modules: modules}, depth: l.depth, rules: l.rules, nextGET: l.nextGET, touched: map[string]bool{}}
		}
	}
	if l.built.r == nil {
		return shape
	}
	l.built.touched = map[string]bool{}
	read := l.built.route(n, framework)
	uses := l.built.usesOf(l.built.touched)
	if len(uses) == 0 || stops(read) >= before && len(lostResponses(shape, read)) == 0 {
		return shape
	}
	tagShape("SH-E50")
	return restOnBuilds(shape, read, uses)
}

// stops counts the places a route's reading stopped at that a package may
// be the cause of.
func stops(s *routeshape.Shape) int {
	n := 0
	for _, sec := range []routeshape.Section{s.Query.Section, s.Header.Section, s.Cookie.Section, s.Body.Section, s.Responses.Section} {
		for _, g := range sec.Gaps {
			switch g.Cause {
			case routeshape.CauseHandlerNotRead:
				n += 100
			case routeshape.CauseMiddlewareChanges, routeshape.CauseCall, routeshape.CauseMiddlewareReads, routeshape.CauseMiddlewareAnswers:
				n += max(1, len(g.Places))
			}
		}
	}
	return n
}

// touch remembers a file a function was read from.
func (l *shapeLinker) touch(file string) {
	if l.touched != nil {
		l.touched[file] = true
	}
}

// usesOf are the build outputs that led to the files read. A file of a
// package none of them belongs to names every build of the package read.
func (l *shapeLinker) usesOf(files map[string]bool) []typescript.BuildUse {
	var names []string
	for f := range files {
		names = append(names, f)
	}
	slices.Sort(names)
	var out []typescript.BuildUse
	add := func(u typescript.BuildUse) {
		if !slices.ContainsFunc(out, func(o typescript.BuildUse) bool { return o.Source == u.Source }) {
			out = append(out, u)
		}
	}
	for _, f := range names {
		for _, u := range l.r.modules.BuildsOf(f) {
			add(u)
		}
	}
	entered := slices.Clone(out)
	inPackage := func(u typescript.BuildUse, f string) bool {
		config, _, _ := strings.Cut(u.Config, ":")
		return strings.HasPrefix(f, path.Dir(config)+"/")
	}
	for _, f := range names {
		if slices.ContainsFunc(entered, func(u typescript.BuildUse) bool { return inPackage(u, f) }) {
			continue
		}
		for _, u := range l.r.modules.BuildUses() {
			if inPackage(u, f) {
				add(u)
			}
		}
	}
	slices.SortFunc(out, func(a, b typescript.BuildUse) int { return strings.Compare(a.Output, b.Output) })
	return out
}

// restOnBuilds marks what read holds beyond plain as resting on the
// builds. A section says that nothing is used only when plain does: a
// section has no place for an assumption.
func restOnBuilds(plain, read *routeshape.Shape, uses []typescript.BuildUse) *routeshape.Shape {
	var ids []string
	for i, u := range uses {
		id := routeshape.AssumptionRuleBuild
		if i > 0 {
			id += "." + strconv.Itoa(i+1)
		}
		ids = append(ids, id)
		file, line, _ := strings.Cut(u.Config, ":")
		at, _ := strconv.Atoi(line)
		read.Assumptions = append(read.Assumptions, routeshape.Assumption{ID: id, Rule: routeshape.AssumptionRuleBuild, Text: u.Text(), Short: u.Short(), Places: []routeshape.Step{{File: file, Line: max(at, 1), Function: u.Package}}})
	}
	mark := func(p *routeshape.Provenance) {
		p.Assumes = append(p.Assumes, ids...)
		p.Confidence = routeshape.AssumptionConfidence
	}
	// An item the plain reading has stays as it has it, whatever type or
	// condition the second reading gives the same place.
	// What a validator there enforces would be a fact, which can rest on no
	// assumption: such a section stays as the plain reading has it.
	params := func(a, b *routeshape.ParamSection) {
		items, ok := keepPlain(a.Items, b.Items, func(it *routeshape.Param) (string, *routeshape.Provenance) { return it.Name, &it.Provenance }, mark)
		if !ok {
			*b = *a
			return
		}
		b.Items = items
	}
	params(&plain.Query, &read.Query)
	params(&plain.Header, &read.Header)
	params(&plain.Cookie, &read.Cookie)
	if items, ok := keepPlain(plain.Body.Items, read.Body.Items, func(it *routeshape.Content) (string, *routeshape.Provenance) { return "", &it.Provenance }, mark); ok {
		read.Body.Items = items
	} else {
		read.Body = plain.Body
	}
	// A response the second reading no longer has is dropped, and one it
	// knows more of (its content type or body) is taken from it.
	lost := lostResponses(plain, read)
	more := map[string]bool{}
	for _, it := range read.Responses.Items {
		if it.ContentType != nil || it.Schema != nil {
			more[responseKey(it)] = true
		}
	}
	var responses []routeshape.Response
	for _, it := range plain.Responses.Items {
		if k := responseKey(it); !lost[k] && !(more[k] && it.ContentType == nil && it.Schema == nil) {
			responses = append(responses, it)
		}
	}
	items, ok := keepPlain(responses, read.Responses.Items, func(it *routeshape.Response) (string, *routeshape.Provenance) { return it.Status, &it.Provenance }, mark)
	if !ok {
		return plain
	}
	read.Responses.Items = items
	for _, sec := range [][2]*routeshape.Section{{&plain.Query.Section, &read.Query.Section}, {&plain.Header.Section, &read.Header.Section}, {&plain.Cookie.Section, &read.Cookie.Section}, {&plain.Body.Section, &read.Body.Section}} {
		switch {
		case sec[1].State == routeshape.NoneFound && sec[0].State == routeshape.NoneFound:
			*sec[1] = *sec[0]
		case sec[1].State == routeshape.NoneFound, handlerNotRead(sec[1]) && !handlerNotRead(&read.Responses.Section):
			gap := routeshape.Gap{Cause: routeshape.CausePackageBuild}
			for _, a := range read.Assumptions {
				if a.Rule == routeshape.AssumptionRuleBuild {
					if !slices.Contains(gap.Names, a.Places[0].Function) {
						gap.Names = append(gap.Names, a.Places[0].Function)
					}
					gap.Places = append(gap.Places, a.Places...)
				}
			}
			sec[1].State, sec[1].Reason, sec[1].Gaps = routeshape.NotRead, "", []routeshape.Gap{gap}
		}
	}
	read.Security, read.Schemes = plain.Security, plain.Schemes
	// Only the assumptions an item still names are stated.
	named := map[string]bool{}
	name := func(p routeshape.Provenance) {
		for _, id := range p.Assumes {
			named[id] = true
		}
	}
	for _, sec := range [][]routeshape.Param{read.Query.Items, read.Header.Items, read.Cookie.Items} {
		for _, it := range sec {
			name(it.Provenance)
		}
	}
	for _, it := range read.Body.Items {
		name(it.Provenance)
	}
	for _, it := range read.Responses.Items {
		name(it.Provenance)
	}
	if !slices.ContainsFunc(ids, func(id string) bool { return named[id] }) && len(lost) == 0 {
		return plain
	}
	read.Assumptions = slices.DeleteFunc(read.Assumptions, func(a routeshape.Assumption) bool { return !named[a.ID] })
	return read
}

func handlerNotRead(s *routeshape.Section) bool {
	return slices.ContainsFunc(s.Gaps, func(g routeshape.Gap) bool { return g.Cause == routeshape.CauseHandlerNotRead })
}

// lostResponses are the responses of plain that read does not have: the
// second reading knows a middleware that never passes a request on, or one
// that may replace the status (rows SH-E39 and SH-E50).
func lostResponses(plain, read *routeshape.Shape) map[string]bool {
	has := map[string]bool{}
	for _, it := range read.Responses.Items {
		has[responseKey(it)] = true
	}
	out := map[string]bool{}
	for _, it := range plain.Responses.Items {
		if k := responseKey(it); !has[k] {
			out[k] = true
		}
	}
	return out
}

func responseKey(it routeshape.Response) string {
	p := it.Provenance
	return strings.Join([]string{it.Status, string(p.Kind), p.File, strconv.Itoa(p.Line)}, "\x00")
}

// keepPlain is the facts of plain followed by the items of read at places
// they do not have, marked. An assumed item of plain is taken from read:
// its ids number the assumptions of its own shape. It is false when read
// holds a fact plain does not have.
func keepPlain[T any](plain, read []T, of func(*T) (string, *routeshape.Provenance), mark func(*routeshape.Provenance)) ([]T, bool) {
	key := func(it *T) string {
		what, p := of(it)
		return strings.Join([]string{what, string(p.Kind), p.File, strconv.Itoa(p.Line)}, "\x00")
	}
	known := map[string]bool{}
	var out []T
	for i := range plain {
		if _, p := of(&plain[i]); len(p.Assumes) == 0 {
			known[key(&plain[i])] = true
			out = append(out, plain[i])
		}
	}
	for i := range read {
		if !known[key(&read[i])] {
			_, p := of(&read[i])
			if p.Kind == routeshape.Fact || p.Kind == routeshape.Mapped {
				return nil, false
			}
			mark(p)
			out = append(out, read[i])
		}
	}
	return out, true
}
