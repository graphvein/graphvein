package schema

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/models/sqlalchemy"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file discovers Alembic sets and orders their revisions (T101, ADR
// 0111, rows AL-K1 of docs/extract/schema-alembic.md). It reads the
// alembic.ini sources the scanner retained and the cached Alembic payload of
// each revision file (internal/lang/python/alembic.go); it never runs a
// revision, an environment script or a configuration file.

// alembicSet is one Alembic script directory.
type alembicSet struct {
	// ini is the alembic.ini that declares the set.
	ini string
	// dir is the script directory; versions its versions directory.
	dir, versions string
	// relative is the relative script_location AL-V5 resolves ("" when
	// %(here)s or Flask-Migrate's layout names the directory).
	relative string
	// flaskMigrate marks Flask-Migrate's default migrations/ directory
	// (an alembic.ini there without script_location).
	flaskMigrate bool
	// refusal, when not empty, is why the set's revisions and order are
	// unknown (an unread configuration form or a set Alembic refuses).
	refusal string
	// refusalRow is the contract row of the refusal.
	refusalRow string
	// revisions are the revision files, sorted by path.
	revisions []*alembicRevision
	// order is the revisions in the order the set applies them, for a set
	// without refusal; an order Alembic may vary is flagged per revision
	// (alembicRevision.parallel).
	order []*alembicRevision
	// heads is the number of revisions no other revision names as parent.
	heads int
	// pin is the audited Alembic version the repository pins for the set
	// ("" when it pins none: assumption AL-V1).
	pin string
	// unreadable are .py files of the versions directory the scanner did not
	// retain (Revision 1 R5 as for SQL sets).
	unreadable []string
	// rows counts the contract rows used (TestAlembicContract).
	rows map[string]int
}

// alembicRevision is one revision file of a set.
type alembicRevision struct {
	file    string
	payload *facts.PythonAlembic
	// id is the literal revision; parents the literal down_revision ids.
	id      string
	parents []string
	// labels are the literal branch_labels.
	labels []string
	// refusal is why this file's place in the DAG is unknown.
	refusal string
	// module are the file's module-level bindings (imports of op and
	// sqlalchemy).
	module map[string]facts.PythonBinding
	// position is the index in alembicSet.order, -1 when unordered.
	position int
	// parallel marks a revision that some other revision of the set is
	// neither an ancestor nor a descendant of: Alembic may apply the two in
	// either order (revision.py _topological_sort follows load order).
	parallel bool
	// touches are the classes of names the revision's body may touch or
	// read, from its syntax alone (AL-K1), whole those of tables it creates,
	// drops or renames, and cols the
	// columns it adds, drops or renames, uses those it alters or keys; touchesAll is set when it may touch
	// any table. changes holds the names as written.
	touches, whole map[string]bool
	cols, uses     map[string]map[string]bool
	changes        alembicTouches
	touchesAll     bool
}

// alembicRevisionFile is Alembic's revision file name filter
// (script/base.py _only_source_rev_file: `(?!\.\#|__init__)(.*\.py)$`).
func alembicRevisionFile(name string) bool {
	return strings.HasSuffix(name, ".py") && !strings.HasPrefix(name, ".#") && !strings.HasPrefix(name, "__init__")
}

// iniSection reads one section of an INI file as Python's configparser does
// for the forms Alembic files use: `key = value` and `key: value`, full-line
// comments (# and ;), indented continuation lines, case-folded keys. ok is
// false when the section is absent.
func iniSection(src []byte, section string) (map[string]string, bool) {
	out := map[string]string{}
	found, in := false, false
	last := ""
	for _, raw := range strings.Split(string(src), "\n") {
		line := strings.TrimRight(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			last = ""
			continue
		}
		if strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, ";") {
			continue
		}
		if line[0] == ' ' || line[0] == '\t' {
			if in && last != "" {
				out[last] += "\n" + trimmed
			}
			continue
		}
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			in = trimmed[1:len(trimmed)-1] == section
			found = found || in
			last = ""
			continue
		}
		if !in {
			continue
		}
		i := strings.IndexAny(trimmed, "=:")
		if i <= 0 {
			last = ""
			continue
		}
		last = strings.ToLower(strings.TrimSpace(trimmed[:i]))
		out[last] = strings.TrimSpace(trimmed[i+1:])
	}
	return out, found
}

var iniInterpolation = regexp.MustCompile(`%\(([^)]*)\)s|%%|%`)

// iniValue expands configparser's basic interpolation for the one default
// Alembic sets, here (the ini's directory). Any other reference is unread.
func iniValue(value, here string) (string, bool) {
	ok := true
	out := iniInterpolation.ReplaceAllStringFunc(value, func(m string) string {
		switch {
		case m == "%%":
			return "%"
		case m == "%(here)s":
			return here
		default:
			ok = false
			return m
		}
	})
	return out, ok
}

// alembicDiscover finds the Alembic sets of the retained sources and orders
// their revisions from the cached payloads (python maps a path to its
// Python facts; dropped reports a file whose records the index refused).
// listDir lists a versions directory (nil skips the
// unreadable-member check).
func alembicDiscover(sources map[string][]byte, python map[string]*facts.PythonFacts, dropped func(string) bool, listDir func(dir string) ([]string, error)) []*alembicSet {
	var inis []string
	for p := range sources {
		if path.Base(p) == "alembic.ini" {
			inis = append(inis, p)
		}
	}
	sort.Strings(inis)
	var sets []*alembicSet
	seen := map[string]bool{}
	for _, ini := range inis {
		set := alembicFromIni(ini, sources[ini])
		if set == nil {
			continue
		}
		if set.refusal == "" && seen[set.versions] {
			set.refusal, set.refusalRow = fmt.Sprintf("the versions directory %s is also declared by another alembic.ini", set.versions), "AL-K1"
		}
		seen[set.versions] = true
		if set.refusal == "" {
			set.readPin(sources)
		}
		if set.refusal == "" {
			set.collect(sources, python, dropped, listDir)
		}
		if set.refusal == "" {
			set.orderRevisions()
		}
		sets = append(sets, set)
	}
	return sets
}

// alembicFromIni reads an alembic.ini's [alembic] section; nil when the file
// declares no set (no section, or neither script_location nor
// Flask-Migrate's layout).
func alembicFromIni(ini string, src []byte) *alembicSet {
	here := path.Dir(ini)
	options, ok := iniSection(src, "alembic")
	if !ok {
		return nil
	}
	set := &alembicSet{ini: ini, rows: map[string]int{}}
	location, has := options["script_location"]
	switch {
	case !has && path.Base(here) == "migrations":
		// Flask-Migrate writes alembic.ini without script_location into its
		// migrations directory and passes that directory itself.
		set.dir, set.flaskMigrate = here, true
	case !has:
		return nil
	default:
		value, ok := iniValue(location, "/"+here)
		switch {
		case !ok:
			set.refusal = "script_location uses an interpolation other than %(here)s"
		case strings.Contains(value, ":"):
			set.refusal = "script_location names a package resource (package:path), which is not read"
		case value == "" || strings.Contains(value, "\n"):
			set.refusal = "script_location is empty or spans several lines"
		default:
			// A relative location is relative to the directory alembic runs
			// in, assumed to be the ini's directory (assumption AL-V5).
			if strings.HasPrefix(value, "/") {
				value = strings.TrimPrefix(path.Clean(value), "/")
			} else {
				set.relative = value
				value = path.Join(here, value)
			}
			if value == ".." || strings.HasPrefix(value, "../") {
				set.refusal = "script_location points outside the repository"
			}
			set.dir = value
		}
	}
	if set.refusal != "" {
		set.refusalRow = "AL-K1"
		return set
	}
	for _, key := range []string{"version_locations", "recursive_version_locations", "sourceless"} {
		if v, ok := options[key]; ok && (key == "version_locations" || isTrue(v)) {
			set.refusal, set.refusalRow = key+" is set, which is not read in v1", "AL-K1"
			return set
		}
	}
	set.versions = path.Join(set.dir, "versions")
	if set.dir == "." {
		set.versions = "versions"
	}
	return set
}

// isTrue reads configparser's boolean words.
func isTrue(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "yes", "true", "on":
		return true
	}
	return false
}

// alembicAudited are the release lines the rows were read at.
var alembicAudited = []string{"1.18.", "1.19.", "1.20."}

// readPin reads the Alembic version the repository pins for the set (the
// files and forms of SA-V1, from the ini's directory up): a release
// outside the audited lines refuses the set, one inside proves what AL-V1
// assumes.
func (set *alembicSet) readPin(sources map[string][]byte) {
	pins := sqlalchemy.PinnedVersions(sources, set.ini, "alembic")
	for _, v := range pins {
		if !slices.ContainsFunc(alembicAudited, func(line string) bool { return strings.HasPrefix(v+".", line) }) {
			set.refusal, set.refusalRow = "the repository pins alembic "+v+", outside the releases the rows were read at (1.18.x, 1.19.x and 1.20.x)", "AL-K1"
			return
		}
	}
	if len(pins) == 0 {
		if spec := sqlalchemy.ExcludedBy(sources, set.ini, "alembic", []string{"1.18", "1.19", "1.20"}); spec != "" {
			set.refusal, set.refusalRow = "the repository requires "+spec+", which admits none of the releases the rows were read at (1.18.x, 1.19.x and 1.20.x)", "AL-K1"
			return
		}
	}
	set.pin = strings.Join(pins, ", ")
}

// collect gathers the set's revision files and reads their bindings.
func (set *alembicSet) collect(sources map[string][]byte, python map[string]*facts.PythonFacts, dropped func(string) bool, listDir func(string) ([]string, error)) {
	for p := range sources {
		if path.Dir(p) == set.versions && alembicRevisionFile(path.Base(p)) {
			set.revisions = append(set.revisions, &alembicRevision{file: p, position: -1})
		}
	}
	sort.Slice(set.revisions, func(i, j int) bool { return set.revisions[i].file < set.revisions[j].file })
	if listDir != nil {
		names, err := listDir(set.versions)
		if err != nil {
			set.refusal, set.refusalRow = "the versions directory could not be listed", "AL-K1"
			return
		}
		for _, name := range names {
			p := path.Join(set.versions, name)
			if _, ok := sources[p]; !ok && alembicRevisionFile(name) {
				set.unreadable = append(set.unreadable, p)
			}
		}
		sort.Strings(set.unreadable)
		if len(set.unreadable) > 0 {
			set.refusal, set.refusalRow = fmt.Sprintf("%d revision file(s) in the versions directory were not read: %s", len(set.unreadable), strings.Join(set.unreadable, ", ")), "AL-K1"
			return
		}
	}
	for _, r := range set.revisions {
		if dropped != nil && dropped(r.file) {
			r.refusal = "the file's records failed validation, so its revision is not read"
			continue
		}
		var p *facts.PythonFacts
		if python != nil {
			p = python[r.file]
		}
		if p == nil || p.Alembic == nil || !p.AlembicValid() {
			r.refusal = "the file binds no literal revision and down_revision (no Alembic payload)"
			continue
		}
		r.payload = p.Alembic
		if len(p.Scopes) > 0 {
			r.module = p.Scopes[0].Bindings
		}
		r.read()
	}
}

// read applies row AL-K1 to the module-level bindings: one unconditional
// literal binding each of revision (str) and down_revision (None, str, or a
// tuple or list of str); branch_labels None, a str or a tuple or list of
// str; depends_on None.
func (r *alembicRevision) read() {
	bound := map[string][]facts.PythonAlembicBinding{}
	for _, b := range r.payload.Bindings {
		bound[b.Name] = append(bound[b.Name], b)
	}
	// single reads the value Python leaves bound after the module runs: the
	// last unconditional assignment, provided no conditional assignment
	// follows it.
	single := func(name string) (facts.PythonModelExpr, bool, string) {
		list := bound[name]
		if len(list) == 0 {
			return facts.PythonModelExpr{}, false, ""
		}
		last := -1
		for i, b := range list {
			if !b.Conditional {
				last = i
			}
		}
		if last < len(list)-1 {
			return facts.PythonModelExpr{}, true, name + " is bound inside a compound statement"
		}
		return list[last].Value, true, ""
	}
	if why := r.rebound(); why != "" {
		r.refusal = why
		return
	}
	strList := func(e facts.PythonModelExpr) ([]string, bool) {
		switch {
		case e.Kind == "literal" && e.LitKind == "none":
			return nil, true
		case e.Kind == "literal" && e.LitKind == "str":
			return []string{e.Literal}, true
		case e.Kind == "tuple" || e.Kind == "list":
			var out []string
			for _, a := range e.Args {
				if a.Kind != "literal" || a.LitKind != "str" {
					return nil, false
				}
				out = append(out, a.Literal)
			}
			return out, true
		}
		return nil, false
	}
	rev, ok, why := single("revision")
	switch {
	case why != "":
		r.refusal = why
		return
	case !ok:
		r.refusal = "the file binds no revision"
		return
	case rev.Kind != "literal" || rev.LitKind != "str" || rev.Literal == "":
		r.refusal = "revision is not a literal string"
		return
	}
	r.id = rev.Literal
	down, ok, why := single("down_revision")
	switch {
	case why != "":
		r.refusal = why
		return
	case !ok:
		r.refusal = "the file binds no down_revision"
		return
	}
	parents, ok := strList(down)
	if !ok {
		r.refusal = "down_revision is not None, a literal string or a tuple of literal strings"
		return
	}
	r.parents = parents
	if labels, ok, why := single("branch_labels"); why != "" {
		r.refusal = why
		return
	} else if ok {
		list, lit := strList(labels)
		if !lit {
			r.refusal = "branch_labels is not None, a literal string or a tuple of literal strings"
			return
		}
		r.labels = list
	}
	if deps, ok, why := single("depends_on"); why != "" {
		r.refusal = why
		return
	} else if ok && !(deps.Kind == "literal" && deps.LitKind == "none") {
		r.refusal = "depends_on is set, which is not read in v1"
	}
}

// rebound reports a binding of a name Alembic reads from the revision
// module other than the plain single-name assignments of the payload (row
// AL-K1): a tuple, starred, chained, augmented, walrus, for, with, import,
// match or del binding, a global write of a function, a write to an
// attribute or element of its value, or code that rebinds module names by
// their string.
func (r *alembicRevision) rebound() string {
	plain := map[string]int{}
	first := 0
	for _, b := range r.payload.Bindings {
		plain[b.Name]++
		if first == 0 || b.Line < first {
			first = b.Line
		}
	}
	for _, name := range []string{"revision", "down_revision", "branch_labels", "depends_on"} {
		if r.module != nil && r.module[name].Count != plain[name] {
			return name + " is also bound by a statement other than a plain assignment"
		}
	}
	if why := r.otherwiseBound("revision", "down_revision", "branch_labels", "depends_on"); why != "" {
		return why
	}
	if star, ok := r.module["*"]; ok && (star.Import == nil || star.Import.Span.StartLine > first) {
		return "a star import after the revision names may rebind them"
	}
	calls := false
	eachCall(r.payload.Module, func(facts.PythonModelExpr) { calls = true })
	for _, d := range r.payload.Dynamic {
		if d.What != "global" && (d.Function == "" || calls && d.Function != "upgrade" && d.Function != "downgrade") {
			return fmt.Sprintf("line %d uses %s, which may rebind the revision names", d.Line, d.What)
		}
	}
	return ""
}

// otherwiseBound reports a binding of one of the names the scope's binding
// count does not see: a del, a match capture, a global declaration, a
// write to an attribute or element, or a method called on it.
func (r *alembicRevision) otherwiseBound(names ...string) string {
	why := ""
	root := func(text string) string {
		if i := strings.IndexAny(text, ".["); i > 0 {
			return strings.TrimSpace(text[:i])
		}
		return text
	}
	var walk func(list []facts.PythonAlembicStmt)
	walk = func(list []facts.PythonAlembicStmt) {
		for _, st := range list {
			for _, n := range st.Binds {
				if slices.Contains(names, n) {
					why = fmt.Sprintf("line %d binds %s by a statement other than a plain assignment", st.Line, n)
				}
			}
			for _, w := range st.Writes {
				if slices.Contains(names, root(w)) {
					why = fmt.Sprintf("line %d writes %s", st.Line, w)
				}
			}
			walk(st.Body)
			walk(st.Else)
		}
	}
	walk(r.payload.Module)
	eachCall(r.payload.Module, func(c facts.PythonModelExpr) {
		if strings.Contains(c.Name, ".") && slices.Contains(names, root(c.Name)) {
			why = c.Name + " is called at module level"
		}
	})
	for _, d := range r.payload.Dynamic {
		if d.What == "global" && slices.Contains(names, d.Name) && d.Function != "downgrade" {
			why = fmt.Sprintf("line %d declares %s global in %s", d.Line, d.Name, d.Function)
		}
	}
	return why
}

// eachCall visits every reduced call of a statement list, nested blocks and
// arguments included.
func eachCall(list []facts.PythonAlembicStmt, f func(facts.PythonModelExpr)) {
	for _, st := range list {
		if st.Call != nil {
			exprCalls(*st.Call, f)
		} else if st.Value != nil {
			exprCalls(*st.Value, f)
		}
		eachCall(st.Body, f)
		eachCall(st.Else, f)
	}
}

func exprCalls(e facts.PythonModelExpr, f func(facts.PythonModelExpr)) {
	if e.Kind == "call" {
		f(e)
	}
	if e.Object != nil {
		exprCalls(*e.Object, f)
	}
	for _, a := range e.Keys {
		exprCalls(a, f)
	}
	for _, a := range e.Args {
		exprCalls(a, f)
	}
	for _, k := range e.Keywords {
		exprCalls(k.Value, f)
	}
}

// orderRevisions builds the DAG and the application order (row AL-K1). Any
// refused revision, duplicate id, missing parent or cycle makes the whole
// order unknown: Alembic refuses such a set or its order cannot be read.
func (set *alembicSet) orderRevisions() {
	byID := map[string]*alembicRevision{}
	for _, r := range set.revisions {
		set.rows["AL-K1"]++
		if r.refusal != "" {
			set.refusal, set.refusalRow = fmt.Sprintf("%s: %s", r.file, r.refusal), "AL-K1"
			return
		}
		if r.id == "" {
			set.refusal, set.refusalRow = r.file+": its revision was not read", "AL-K1"
			return
		}
		if other, dup := byID[r.id]; dup {
			set.refusal, set.refusalRow = fmt.Sprintf("revision %s is bound by both %s and %s", r.id, other.file, r.file), "AL-K1"
			return
		}
		byID[r.id] = r
	}
	children := map[string][]*alembicRevision{}
	indegree := map[*alembicRevision]int{}
	for _, r := range set.revisions {
		seen := map[string]bool{}
		for _, p := range r.parents {
			if _, ok := byID[p]; !ok {
				set.refusal, set.refusalRow = fmt.Sprintf("%s names down_revision %s, which no revision file of the set binds (alembic refuses the set)", r.file, p), "AL-P1"
				return
			}
			if seen[p] {
				continue
			}
			seen[p] = true
			children[p] = append(children[p], r)
			indegree[r]++
		}
	}
	// Kahn's algorithm with ties broken by file path: one linear extension.
	var ready []*alembicRevision
	for _, r := range set.revisions {
		if indegree[r] == 0 {
			ready = append(ready, r)
		}
	}
	for len(ready) > 0 {
		sort.Slice(ready, func(i, j int) bool { return ready[i].file < ready[j].file })
		r := ready[0]
		ready = ready[1:]
		r.position = len(set.order)
		set.order = append(set.order, r)
		for _, c := range children[r.id] {
			indegree[c]--
			if indegree[c] == 0 {
				ready = append(ready, c)
			}
		}
	}
	if len(set.order) != len(set.revisions) {
		set.refusal, set.refusalRow = "the revisions form a cycle (alembic refuses the set)", "AL-P1"
		set.order = nil
		for _, r := range set.revisions {
			r.position = -1
		}
		return
	}
	for _, r := range set.revisions {
		if len(children[r.id]) == 0 {
			set.heads++
		}
	}
	// A revision's position is fixed when every other revision is its
	// ancestor or its descendant.
	ancestors := make([]map[int]bool, len(set.order))
	for i, r := range set.order {
		ancestors[i] = map[int]bool{}
		for _, p := range r.parents {
			j := byID[p].position
			ancestors[i][j] = true
			for k := range ancestors[j] {
				ancestors[i][k] = true
			}
		}
	}
	for i, r := range set.order {
		for j := range set.order {
			if i != j && !ancestors[i][j] && !ancestors[j][i] {
				r.parallel = true
				break
			}
		}
	}
}
