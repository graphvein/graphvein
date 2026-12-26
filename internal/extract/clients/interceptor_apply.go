package clients

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/parse"
)

// interceptorFinding is an interceptor whose writes of the address are
// read, and the axios objects it is registered on.
type interceptorFinding struct {
	objects origins
	// certain is the object it certainly runs for; for the others the
	// effects may not happen.
	certain string
	effects []addressEffect
	// file and at are the place of the `interceptors` name.
	file string
	at   int
	// managed says that some code of the repository removes interceptors.
	managed bool
}

// guardFinding is a write that only a build with another value of a
// variable runs, and the objects it concerns.
type guardFinding struct {
	finding auditFinding
	guard   buildGuard
}

// readFindings takes out of an audit the interceptors and adapter writes the
// syntax tree reads whole.
func (r *resolver) readFindings(a axiosAudit) axiosAudit {
	out := axiosAudit{baseWrites: a.baseWrites}
	for _, f := range a.findings {
		if f.file != "" && auditedJS(f.file) && f.objects != nil {
			if f.row == "WO-R3" {
				if effects, object, ok := r.interceptorEffects(f.file, f.at); ok {
					out.effects = append(out.effects, interceptorFinding{objects: f.objects, certain: object, effects: effects, file: f.file, at: f.at})
					continue
				}
			} else if guard, ok := r.adapterGuard(f.file, f.at); ok {
				out.guards = append(out.guards, guardFinding{finding: f, guard: guard})
				continue
			}
		}
		out.find(f)
	}
	if len(out.effects) > 0 && r.removesInterceptors() {
		for i := range out.effects {
			out.effects[i].managed = true
		}
	}
	return out
}

// appliedEffects are the effects of one interceptor of an object. certain
// says that its registration runs whenever file is loaded.
type appliedEffects struct {
	effects []addressEffect
	certain bool
	file    string
}

// orderMatters reports interceptors whose order changes what is sent: axios
// runs the last registered first, and which one that is, is not read. It
// matters when one writes the address and another decides on it.
func (r *resolver) orderMatters(lists []appliedEffects) bool {
	if len(lists) < 2 {
		return false
	}
	for i, a := range lists {
		writes := slices.ContainsFunc(a.effects, func(e addressEffect) bool {
			if e.kind == "prefix" {
				lead, read := r.effectValue(e)
				return !read || !allLiteral(lead) || leadingText(lead) != ""
			}
			return e.kind == "opaque"
		})
		if !writes {
			continue
		}
		for j, b := range lists {
			if i != j && slices.ContainsFunc(b.effects, func(e addressEffect) bool {
				return slices.ContainsFunc(e.tests, func(t addressTest) bool { return t.kind != "unknown" && t.kind != "nobase" })
			}) {
				return true
			}
		}
	}
	return false
}

// loadedWith reports whether the module of a registration runs before the
// requests of a file: it creates the object, or static imports reach it from
// the module that does, from the calling file, or from an entry that a page
// or the build names.
func (r *resolver) loadedWith(registration, file string, v object) bool {
	creator, _, _ := strings.Cut(objectKey(v), ":")
	if i := strings.LastIndexByte(objectKey(v), ':'); v.kind != "external" && i > 0 {
		creator = objectKey(v)[:i]
	}
	if registration == creator || registration == file {
		return true
	}
	above := r.importersOf(registration)
	if above[creator] || above[file] {
		return true
	}
	return slices.ContainsFunc(r.entries(), func(e string) bool { return e == registration || above[e] })
}

// applied reports an interceptor whose effects the audit applies to the one
// object it is certainly registered on: it concerns no other.
func (a axiosAudit) applied(file string, at int, object string) bool {
	return object != "" && slices.ContainsFunc(a.effects, func(f interceptorFinding) bool {
		return f.file == file && f.at == at && f.certain == object && f.objects[object]
	})
}

// applyEffects puts on an object's reading what concerns it.
func (a axiosAudit) applyEffects(key string, out *axiosReading) {
	_, created := a.tracking.parents[key]
	known := created || key == defaultOrigin
	for _, f := range a.effects {
		if len(f.effects) == 0 {
			continue
		}
		if !known {
			out.refused, out.row = true, "WO-R3"
			return
		}
		if !f.objects[key] {
			continue
		}
		if f.managed {
			out.refused, out.row = true, "WO-R3"
			return
		}
		out.effects = append(out.effects, appliedEffects{effects: f.effects, certain: f.certain == key, file: f.file})
	}
	for _, g := range a.guards {
		if len(a.concerning(key, []auditFinding{g.finding})) > 0 && !slices.ContainsFunc(out.guards, func(b buildGuard) bool { return b.name == g.guard.name && b.value == g.guard.value }) {
			out.guards = append(out.guards, g.guard)
		}
	}
}

// addressBase is the base address an interceptor gives a request.
type addressBase struct {
	kind, text, expression string
	// always replaces the request's own base; otherwise it stands only in
	// place of a missing one, or with keepEmpty false of an empty one.
	always, keepEmpty bool
	source            *baseSource
}

// replaces reports a base that stands in place of the request's own.
func (b addressBase) replaces(text, kind string) bool {
	return b.kind != "" && (b.always || kind != "unresolved" && text == "" && (kind == "none" || !b.keepEmpty))
}

// over is the base of a request that has the given one of its own.
func (b addressBase) over(text, kind, expression string) (string, string, string) {
	if !b.replaces(text, kind) {
		return text, kind, expression
	}
	return b.text, b.kind, b.expression
}

// intercepted applies the effects of the object's interceptors to one
// address. ok is false when an effect may change it in a way that is not
// read, or when the interceptors of two registrations both change it.
func (r *resolver) intercepted(file string, scope int, v object, pieces []piece) ([]piece, addressBase, bool) {
	var base addressBase
	reading := r.axiosReadingOf(v)
	if reading.refused || len(reading.effects) == 0 {
		return pieces, base, true
	}
	if r.orderMatters(reading.effects) {
		pageTag("IW-U")
		return pieces, base, false
	}
	changing := 0
	for _, list := range reading.effects {
		effects := list.effects
		certain := list.certain && r.loadedWith(list.file, file, v)
		changed := false
		// states are the addresses before each write: a condition is
		// decided on the one it reads.
		states := make([][]piece, 0, len(effects)+1)
		for _, e := range effects {
			states = append(states, pieces)
			holds := always
			if !certain {
				holds = unknownAnswer
			}
			for _, t := range e.tests {
				switch t.holds(states[min(t.at, len(states)-1)], &r.matchSteps) {
				case never:
					holds = never
				case unknownAnswer:
					if holds == always {
						holds = unknownAnswer
					}
				}
			}
			if holds == never {
				pageTag("IW-3")
				continue
			}
			var lead []piece
			var text, kind, expression string
			read := e.kind != "opaque"
			if read {
				lead, read = r.effectValue(e)
				text, kind, expression = baseOf(lead, read, e)
			}
			if e.kind == "prefix" {
				if read && allLiteral(lead) && leadingText(lead) == "" {
					// Nothing before the address, whatever the conditions.
					pageTag("IW-4")
					continue
				}
				if !read || holds != always || len(pieces) == 0 || !pieces[0].literal || absolute.MatchString(pieces[0].text) {
					pageTag("IW-U")
					return pieces, base, false
				}
				pageTag("IW-4")
				pieces = append(slices.Clone(lead), pieces...)
				changed = true
				continue
			}
			if e.kind == "opaque" || holds != always {
				pageTag("IW-U")
				return pieces, base, false
			}
			pageTag("IW-2")
			next := addressBase{kind: kind, text: text, expression: expression, always: e.kind == "base", keepEmpty: e.keepEmpty, source: &baseSource{file: e.file, value: e.value}}
			if base.kind != "" && !next.always {
				// Two defaults: the first one stands unless it is empty.
				pageTag("IW-U")
				return pieces, base, false
			}
			base = next
			changed = true
		}
		if changed {
			changing++
		}
	}
	if changing > 1 {
		pageTag("IW-U")
		return pieces, base, false
	}
	return pieces, base, true
}

// effectValue is the text an effect writes: written text, after at most one
// base address that is not read.
func (r *resolver) effectValue(e addressEffect) ([]piece, bool) {
	ev := newEvaluation(r)
	values := ev.expression(evaluationContext{file: e.file}, e.value)
	if len(values) != 1 || values[0].kind != "string" && values[0].kind != "dynamic" {
		return nil, false
	}
	out := slices.Clone(values[0].pieces)
	for i, p := range out {
		if p.literal {
			continue
		}
		if i > 0 || !r.baseShaped(e.file, 0, p.expression) {
			return nil, false
		}
		out[i].expression = expr{Kind: "environment_base", Text: p.expression.Text}
	}
	return out, len(out) > 0
}

// baseOf is a base address as the audit of defaults states one.
func baseOf(lead []piece, read bool, e addressEffect) (string, string, string) {
	if !read || !allLiteral(lead) {
		return "", "unresolved", compact(e.value.Text)
	}
	kind := "literal"
	if e.value.Kind != "literal" {
		kind = "constant"
	}
	return leadingText(lead), kind, ""
}

// buildGuard is a comparison of a build variable with a text.
type buildGuard struct{ name, value, place string }

// adapterGuard reads the statement `X.defaults.adapter = E` at the offset of
// its `defaults` (row IW-5): it runs only when a build variable has a given
// value, because it stands in `if (FLAG) { … }` or after `if (!FLAG)
// return`, where FLAG compares `import.meta.env.K` or `process.env.K` with
// a string literal, directly or as a constant of the module.
func (r *resolver) adapterGuard(file string, at int) (buildGuard, bool) {
	t := r.tree(file)
	if t == nil || t.broken {
		return buildGuard{}, false
	}
	n := t.parents[t.names[at]]
	if n == nil || n.Kind != "member_expression" {
		return buildGuard{}, false
	}
	m := t.parents[n]
	if m == nil || m.Kind != "member_expression" || m.Fields["object"] != n || text(m.Fields["property"]) != "adapter" {
		return buildGuard{}, false
	}
	a := t.parents[m]
	if a == nil || a.Kind != "assignment_expression" || a.Fields["left"] != m || t.parents[a].Kind != "expression_statement" {
		return buildGuard{}, false
	}
	src := r.source(file).src
	for n := t.parents[a]; n != nil; n = t.parents[n] {
		p := t.parents[n]
		if p == nil || functionKind(p) || p.Kind == "method_definition" {
			break
		}
		switch p.Kind {
		case "if_statement":
			if p.Fields["consequence"] != n {
				continue
			}
			if name, value, negated, ok := r.buildFlag(t, p.Fields["condition"], 0); ok && !negated {
				return r.guardOf(file, name, value, r.texts.site(file, src, at))
			}
		case "statement_block":
			for _, s := range uncommented(p) {
				if s == n {
					break
				}
				if s.Kind != "if_statement" || s.Fields["alternative"] != nil || !leaves(s.Fields["consequence"]) {
					continue
				}
				if name, value, negated, ok := r.buildFlag(t, s.Fields["condition"], 0); ok && negated {
					return r.guardOf(file, name, value, r.texts.site(file, src, at))
				}
			}
		}
	}
	return buildGuard{}, false
}

// leaves reports a statement that is, or ends in, a return.
func leaves(n *parse.Node) bool {
	if n != nil && n.Kind == "statement_block" {
		list := uncommented(n)
		return len(list) > 0 && leaves(list[len(list)-1])
	}
	return n != nil && n.Kind == "return_statement"
}

var buildVariable = regexp.MustCompile(`^(?:import\.meta|process)\.env\.([A-Za-z_][A-Za-z0-9_]*)$`)

// buildFlag reads a comparison of a build variable with a string literal:
// the variable, the text, and whether the condition holds for any other
// value.
func (r *resolver) buildFlag(t *syntax, n *parse.Node, depth int) (string, string, bool, bool) {
	n = unwrapped(n)
	if n == nil || depth > 4 {
		return "", "", false, false
	}
	switch n.Kind {
	case "unary_expression":
		if operator(n) == "!" {
			name, value, negated, ok := r.buildFlag(t, n.Fields["argument"], depth+1)
			return name, value, !negated, ok
		}
	case "binary_expression":
		op := operator(n)
		if op != "===" && op != "==" && op != "!==" && op != "!=" {
			break
		}
		left, right := unwrapped(n.Fields["left"]), unwrapped(n.Fields["right"])
		if right.Kind != "string" {
			left, right = right, left
		}
		m := buildVariable.FindStringSubmatch(compactText(left.Text))
		value, ok := writtenText(right)
		if m != nil && ok && right.Kind == "string" {
			return m[1], value, op[0] == '!', true
		}
	case "identifier":
		var found *parse.Node
		for _, s := range uncommented(t.root) {
			if s.Kind == "export_statement" {
				s = s.Fields["declaration"]
			}
			if s == nil || s.Kind != "lexical_declaration" || !slices.Contains(s.Tokens, "const") {
				continue
			}
			for _, d := range uncommented(s) {
				if name := d.Fields["name"]; name != nil && name.Text == n.Text {
					found = d.Fields["value"]
				}
			}
		}
		if found != nil && len(t.code.occurrences(n.Text)) > 0 {
			return r.buildFlag(t, found, depth+1)
		}
	}
	return "", "", false, false
}

// workflowFile reports a file of a build service: its jobs build variants
// too, such as a demonstration without a server, so a value one of them sets
// is not the production build's.
func workflowFile(file string) bool {
	base := path.Base(file)
	return strings.Contains("/"+file, "/.github/workflows/") || base == ".gitlab-ci.yml" || strings.Contains("/"+file, "/.circleci/") || base == "azure-pipelines.yml" || base == "Jenkinsfile"
}

// guardOf is the guard, unless an environment file the repository commits
// for the production build gives the variable the value.
func (r *resolver) guardOf(file, name, value, place string) (buildGuard, bool) {
	if (name == "NODE_ENV" || name == "MODE") && value == "production" {
		pageTag("IW-U")
		return buildGuard{}, false
	}
	command := regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `["']?\s*[=:]\s*["'\\]*` + regexp.QuoteMeta(value) + `\b`)
	sets := regexp.MustCompile(`(?m)^\s*(?:export\s+)?` + regexp.QuoteMeta(name) + `\s*=\s*["']?` + regexp.QuoteMeta(value) + `["']?\s*(?:#.*)?$`)
	for f, data := range r.sources {
		base := path.Base(f)
		if commandFile(f) && !workflowFile(f) && command.Match(data) {
			pageTag("IW-U")
			return buildGuard{}, false
		}
		if (base == ".env" || base == ".env.production") && sets.Match(data) && (path.Dir(f) == "." || strings.HasPrefix(file, path.Dir(f)+"/")) {
			pageTag("IW-U")
			return buildGuard{}, false
		}
	}
	return buildGuard{name: name, value: value, place: place}, true
}

// AssumeBuildGuard is the id of the assumption that the build does not turn
// a mock adapter on (row IW-5).
const AssumeBuildGuard = "MB-V1"

// buildGuardAdjudicated counts the adjudicated links under AssumeBuildGuard
// (all correct); it changes only with an adjudication of real links.
const buildGuardAdjudicated = 0

// BuildGuardBand is the confidence of a link under AssumeBuildGuard.
func BuildGuardBand() float64 {
	c, _, ok := entry.InferredFamily{Family: "IW-5", Set: AssumeBuildGuard, Adjudicated: buildGuardAdjudicated}.Band()
	if !ok {
		return 0
	}
	return c
}

// markBuildGuards puts the assumption on a linked axios call and lowers its
// links to the band.
func (r *resolver) markBuildGuards(attrs map[string]any, q request, edges []contract.Edge) {
	if q.library != "axios" {
		return
	}
	guards := r.axiosReadingOf(q.object).guards
	if len(guards) == 0 {
		return
	}
	pageTag("IW-5")
	var list []map[string]any
	for _, g := range guards {
		list = append(list, map[string]any{"name": g.name, "value": g.value, "place": g.place})
	}
	// Kept without a link too: a project may link the call.
	attrs["build_guards"] = list
	if len(edges) == 0 {
		return
	}
	band := BuildGuardBand()
	for i := range edges {
		if edges[i].Confidence > band {
			edges[i].Confidence = band
		}
	}
}

func buildGuardAssumes(attrs map[string]any) {
	if len(objectList(attrs["build_guards"])) == 0 || !slices.ContainsFunc(objectList(attrs["paths"]), func(p map[string]any) bool { return p["status"] == "linked" }) {
		return
	}
	assumes, _ := attrs["assumes"].([]string)
	attrs["assumes"] = append(append([]string(nil), assumes...), AssumeBuildGuard)
}

// BuildGuardTexts are the shown texts of a call's AssumeBuildGuard, one per
// build variable.
func BuildGuardTexts(attrs map[string]any) []LinkAssumption {
	var out []LinkAssumption
	for _, g := range objectList(attrs["build_guards"]) {
		name, _ := g["name"].(string)
		value, _ := g["value"].(string)
		if name == "" {
			continue
		}
		out = append(out, LinkAssumption{ID: AssumeBuildGuard, Text: "the production build does not set " + name + " to " + value})
	}
	return out
}

// AddressAssumptions are the assumptions the address of one alternative of a
// call rests on whichever route it reaches (rows PB-1 and IW-5), with the
// highest confidence a link under them may have. Project links read them
// from the stored attributes.
func AddressAssumptions(attrs map[string]any, template string) ([]LinkAssumption, float64) {
	var out []LinkAssumption
	band := 1.0
	var paths []map[string]any
	for _, p := range objectList(attrs["paths"]) {
		if p["template"] == template && p["page_base"] != nil {
			paths = append(paths, p)
		}
	}
	if len(paths) > 0 {
		out = append(out, LinkAssumption{ID: AssumePageBase, Text: PageBaseText(map[string]any{"paths": paths})})
		band = min(band, PageBaseBand())
	}
	if guards := BuildGuardTexts(attrs); len(guards) > 0 {
		out = append(out, guards...)
		band = min(band, BuildGuardBand())
	}
	return out, band
}
