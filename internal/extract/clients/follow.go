package clients

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// follower follows a set of names through one file's masked code
// (value_flow.go). In axios mode (row AX-T1) the names hold axios objects:
// it records the `defaults` and `interceptors` members read on them (the
// shapes the audit then judges) and every escape. In load mode (row WO-R2)
// the names hold a value a dynamic import() or require() returned: it
// records whether the value is written, escapes, or has a `defaults` or
// `interceptors` member read.
type follower struct {
	code      string
	text      *codeText
	axiosMode bool
	// gaveUp marks a file whose steps are spent (code_text.go).
	gaveUp bool
	// record collects what followLoaded keeps.
	record *loadedReading
	// names maps a followed name to whether it is a factory (its calls
	// give the value).
	names map[string]bool
	done  map[string]bool
	// props are the property names an axios object is stored under,
	// followed in every file (shared by the files' followers; axios
	// mode): every member `X.P` holds the object, and a destructuring key
	// P binds it.
	props     map[string]bool
	propsDone map[string]bool
	// holders maps a local holding an object literal to the properties
	// of it that hold a followed object (axios mode); holdersDone counts
	// the properties already followed.
	holders     map[string]map[string]bool
	holdersDone map[string]int
	// args are the calls a followed object (or a literal holding it) is
	// an argument of (axios mode): the tracking reads the function.
	args []argFlow
	// packageCall reports a callee bound to a function of an installed
	// package (axios mode).
	packageCall func(callee string) bool
	// src is the unmasked text (computed keys with string literals).
	src string
	// skip holds the extents of import and export-from statements.
	skip [][2]int
	// sites are the offsets of `defaults` and `interceptors` member names
	// read on a followed value (axios mode).
	sites map[int]bool
	// touches marks such a member read in load mode.
	touches bool
	// exportDefault marks a followed value that is the module's anonymous
	// default export (axios mode).
	exportDefault  bool
	defaultOrigins origins
	// exported marks a followed name declared by an export statement.
	exported bool
	// syntax reads the syntax trees that check the text reading
	// (value_tree.go); seen and failed are what the reading of the current
	// occurrence recorded.
	syntax *syntaxCache
	// creators are the names bound to axios's exported create: a call of one
	// gives a new object.
	creators map[string]bool
	// scripts is the text the trees are read from ("": code).
	scripts string
	seen    map[string]bool
	failed  bool
	// file and parents name the origins (axios mode): an object is the
	// package's default object or one created by a create() call, known by
	// its file and offset; parents holds the objects each was created from.
	file    string
	parents map[string]origins
	// cur holds the origins of the value being followed; nameOrigins,
	// propOrigins and holderOrigins those of the names, properties and
	// holders.
	cur           origins
	nameOrigins   map[string]origins
	propOrigins   map[string]origins
	holderOrigins map[string]origins
	// issues are the escapes: every one in axios mode, and in load mode
	// too (a later write matters more than an earlier escape).
	issues []followIssue
	// siteOrigins are the origins of the objects read at each site.
	siteOrigins map[int]origins
	escape      string
	escapeAt    int
}

// origins is a set of axios objects by key (objectKey).
type origins map[string]bool

// merge adds b to the set and reports whether it grew.
func (o origins) merge(b origins) bool {
	grew := false
	for k := range b {
		if !o[k] {
			o[k] = true
			grew = true
		}
	}
	return grew
}

// defaultOrigin is the key of the package's default object.
const defaultOrigin = "axios:default"

// followIssue is one escape of followed objects: written when a member of
// the object itself is written there.
type followIssue struct {
	at      int
	reason  string
	written bool
	objects origins
}

func newFollower(c *codeText, axiosMode bool, skip [][2]int) *follower {
	return &follower{code: c.code, text: c, axiosMode: axiosMode, names: map[string]bool{}, done: map[string]bool{}, skip: skip, sites: map[int]bool{}, props: map[string]bool{}, propsDone: map[string]bool{}, holders: map[string]map[string]bool{}, holdersDone: map[string]int{}, cur: origins{defaultOrigin: true}, nameOrigins: map[string]origins{}, propOrigins: map[string]origins{}, holderOrigins: map[string]origins{}, siteOrigins: map[int]origins{}, defaultOrigins: origins{}, parents: map[string]origins{}}
}

func (f *follower) fail(at int, reason string) {
	f.record.fail(at, reason)
	f.failed = true
	written := reason == "written" || reason == "member written"
	f.text.spend(len(f.issues))
	for i := range f.issues {
		if f.issues[i].at == at && f.issues[i].reason == reason {
			f.issues[i].objects.merge(f.cur)
			return
		}
	}
	objects := origins{}
	objects.merge(f.cur)
	f.issues = append(f.issues, followIssue{at: at, reason: reason, written: written, objects: objects})
	if f.escape == "" || written && !f.wrote() {
		f.escape, f.escapeAt = reason, at
	}
}

// wrote reports whether the reported escape is a write.
func (f *follower) wrote() bool { return f.escape == "written" || f.escape == "member written" }

// argFlow is a followed object handed to a function: the callee as
// written (a name or `namespace.name`), the argument's index, and the
// property of an object literal argument that holds it ("" for the object
// itself).
type argFlow struct {
	callee string
	index  int
	prop   string
	at     int
	// objects are the followed objects handed on.
	objects origins
}

// argument records an object handed to a function.
func (f *follower) argument(a argFlow) {
	f.saw(sink{kind: sinkArg, name: a.callee, prop: a.prop, index: a.index})
	f.args = append(f.args, a)
}

// addHolder follows a local holding an object literal whose property prop
// holds a followed object.
func (f *follower) addHolder(name, prop string) {
	if name == "" || prop == "" {
		return
	}
	f.saw(sink{kind: sinkHolder, name: name, prop: prop})
	if _, ok := f.names[name]; ok {
		f.fail(0, "a name holds both a followed object and an object holding one: "+name)
		return
	}
	if f.holders[name] == nil {
		f.holders[name] = map[string]bool{}
		f.holderOrigins[name] = origins{}
	}
	f.holders[name][prop] = true
	if f.holderOrigins[name].merge(f.cur) {
		f.holdersDone[name] = 0
	}
}

// add follows a name (factory: its calls give the value).
func (f *follower) add(name string, factory bool) {
	if name == "" {
		return
	}
	if f.record != nil {
		// What add itself reports depends on the names of this run.
		f.record.names = append(f.record.names, loadedName{name, factory})
		defer func(r *loadedReading) { f.record = r }(f.record)
		f.record = nil
	}
	if factory {
		f.saw(sink{kind: sinkFactory, name: name})
	} else {
		f.saw(sink{kind: sinkName, name: name})
	}
	if _, ok := f.holders[name]; ok {
		f.fail(0, "a name holds both a followed object and an object holding one: "+name)
		return
	}
	if old, ok := f.names[name]; ok {
		if old != factory {
			f.fail(0, "a name holds both a value and a function giving it: "+name)
			return
		}
		if f.nameOrigins[name].merge(f.cur) {
			f.done[name] = false
		}
		return
	}
	f.names[name] = factory
	f.nameOrigins[name] = origins{}
	f.nameOrigins[name].merge(f.cur)
}

// run follows every name, or gives the file up.
func (f *follower) run() {
	held := f.held()
	f.settle()
	if f.text.spent() {
		f.giveUp(held)
	}
}

// held is what the file's names, holders and properties hold before the run.
func (f *follower) held() map[string]origins {
	out := map[string]origins{}
	for _, m := range []map[string]origins{f.nameOrigins, f.propOrigins, f.holderOrigins} {
		for name, o := range m {
			if out[name] == nil {
				out[name] = origins{}
			}
			out[name].merge(o)
		}
	}
	return out
}

// giveUp puts one place, the file, in the stead of what was read of a file
// that takes too many steps: every object given to it by a name the file
// holds may be changed there.
func (f *follower) giveUp(held map[string]origins) {
	objects := origins{}
	for name, o := range held {
		if len(f.text.occurrences(name)) > 0 {
			objects.merge(o)
		}
	}
	f.gaveUp = true
	f.issues, f.args, f.siteOrigins, f.parents = nil, nil, map[int]origins{}, map[string]origins{}
	f.exportDefault, f.exported = false, false
	f.escape, f.escapeAt, f.touches = "", 0, false
	if len(objects) > 0 || !f.axiosMode {
		f.use(objects)
		f.fail(0, "the file takes too many steps to follow")
	}
}

// settle follows every name until no new name is added.
func (f *follower) settle() {
	for rounds := 0; rounds < 256; rounds++ {
		progressed := false
		if f.text.spent() {
			return
		}
		for _, prop := range sortedKeys(f.props) {
			if f.propsDone[prop] {
				continue
			}
			f.propsDone[prop] = true
			progressed = true
			f.followProperty(prop)
		}
		for _, name := range sortedKeys(f.holders) {
			props := f.holders[name]
			if f.holdersDone[name] == len(props) {
				continue
			}
			f.holdersDone[name] = len(props)
			progressed = true
			f.followHolder(name, props)
		}
		for _, name := range sortedKeys(f.names) {
			factory := f.names[name]
			if f.done[name] {
				continue
			}
			f.done[name] = true
			progressed = true
			f.followLoaded(name, factory)
		}
		if !progressed {
			return
		}
	}
	f.cur = f.every()
	f.fail(0, "the tracking did not settle")
}

// every is the set of all objects this file's names hold.
func (f *follower) every() origins {
	out := origins{}
	for _, m := range []map[string]origins{f.nameOrigins, f.propOrigins, f.holderOrigins} {
		for _, o := range m {
			out.merge(o)
		}
	}
	return out
}

// use starts following an occurrence of a name, property or holder that
// holds the given objects.
func (f *follower) use(o origins) {
	f.cur = origins{}
	f.cur.merge(o)
}

func (f *follower) skipped(at int) bool {
	f.text.spend(len(f.skip))
	for _, s := range f.skip {
		if at >= s[0] && at < s[1] {
			return true
		}
	}
	return false
}

// computedKey reports a computed access `[ 'P' ]` (any quote) in src.
func computedKey(src, prop string) bool {
	for i := strings.Index(src, prop); i >= 0; {
		before := strings.TrimRight(src[:i], " \t\r\n")
		after := strings.TrimLeft(src[i+len(prop):], " \t\r\n")
		if len(before) > 0 && len(after) > 0 && strings.ContainsRune("'\"`", rune(before[len(before)-1])) && after[0] == before[len(before)-1] {
			b := strings.TrimRight(before[:len(before)-1], " \t\r\n")
			a := strings.TrimLeft(after[1:], " \t\r\n")
			if strings.HasSuffix(b, "[") && strings.HasPrefix(a, "]") {
				return true
			}
		}
		next := strings.Index(src[i+1:], prop)
		if next < 0 {
			break
		}
		i += 1 + next
	}
	return false
}

var declarationWords = []string{"const", "let", "var", "function", "class", "interface", "type", "enum", "namespace", "import", "module", "declare"}

// loadedName is a name that holds a loaded module (load mode), or, as a
// factory, a function giving one.
type loadedName struct {
	name    string
	factory bool
}

// loadedReading is what following a loadedName through its file does: the
// names it adds, the first failure and the first written one, and whether a
// member is touched. It is the same for every load of the file.
type loadedReading struct {
	names   []loadedName
	fails   []followIssue
	touches bool
}

func (r *loadedReading) fail(at int, reason string) {
	if r == nil {
		return
	}
	written := reason == "written" || reason == "member written"
	if len(r.fails) == 0 || written && !r.fails[len(r.fails)-1].written {
		r.fails = append(r.fails, followIssue{at: at, reason: reason, written: written})
	}
}

// followLoaded is followName, read once per name of the file in load mode: a
// script of many loads often gives them all one name.
func (f *follower) followLoaded(name string, factory bool) {
	if f.axiosMode || f.skip != nil {
		f.followName(name, factory)
		return
	}
	key := loadedName{name, factory}
	known, ok := f.text.loaded[key]
	if !ok {
		known = &loadedReading{}
		touched := f.touches
		f.record, f.touches = known, false
		f.followName(name, factory)
		known.touches, f.record = f.touches, nil
		f.touches = touched || known.touches
		if f.text.spent() {
			return
		}
		if f.text.loaded == nil {
			f.text.loaded = map[loadedName]*loadedReading{}
		}
		f.text.loaded[key] = known
		return
	}
	f.text.spend(1 + len(known.names))
	f.touches = f.touches || known.touches
	for _, n := range known.names {
		f.add(n.name, n.factory)
	}
	for _, i := range known.fails {
		f.fail(i.at, i.reason)
	}
}

func (f *follower) followName(name string, factory bool) {
	code, c := f.code, f.text
	mode := "name"
	if factory {
		mode = "factory"
	}
	for _, at := range c.occurrences(name) {
		if c.spent() {
			return
		}
		f.use(f.nameOrigins[name])
		a, b := at[0], at[1]
		if a > 0 && (code[a-1] == '$' || code[a-1] == '#') || b < len(code) && code[b] == '$' || f.skipped(a) {
			continue
		}
		f.checked(a, mode, func(t *syntax) []sink { return t.nameSinks(a, !f.axiosMode, factory, f.packageCall) }, func() {
			f.readName(a, b, factory)
		})
	}
}

// readName reads one occurrence [a,b) of a followed name from the text.
func (f *follower) readName(a, b int, factory bool) {
	c := f.text
	{
		before := c.before(a)
		after := c.after(b)
		if (strings.HasSuffix(before, ".") && !strings.HasSuffix(before, "...")) || strings.HasSuffix(before, "?.") {
			// A member of that name: followed as a property (props).
			return
		}
		if bindingSite(c, a, b, before, after) {
			if exportedBinding(c, a) {
				if !f.axiosMode {
					// A loaded value (or a function giving one) other
					// modules import is not followed there.
					f.fail(a, "exported")
				}
				f.exported = true
			}
			return
		}
		if wordBefore(before, "typeof") || wordBefore(before, "keyof") {
			return
		}
		if factory {
			links, _ := postfixChain(c, b)
			if len(links) > 0 && links[0].kind == '(' {
				if f.creators[f.code[a:b]] {
					key := fmt.Sprintf("%s:%d", f.file, a)
					if f.parents[key] == nil {
						f.parents[key] = origins{}
					}
					f.parents[key].merge(f.cur)
					f.cur = origins{key: true}
				}
				f.value(a, links[0].end, a)
				return
			}
			f.reference(a, b)
			return
		}
		f.value(a, b, a)
	}
}

// followHolder follows a local holding an object whose properties props
// hold followed objects: `H.P` is the followed object, a member of
// another key is read, `const { P } = H` binds it, and H handed to a call
// hands the properties to the function; anything else escapes.
func (f *follower) followHolder(name string, props map[string]bool) {
	code, c := f.code, f.text
	for _, at := range c.occurrences(name) {
		if c.spent() {
			return
		}
		f.use(f.holderOrigins[name])
		a, b := at[0], at[1]
		if a > 0 && (code[a-1] == '$' || code[a-1] == '#') || b < len(code) && code[b] == '$' || f.skipped(a) {
			continue
		}
		f.checked(a, "holder:"+propsKey(props), func(t *syntax) []sink { return t.holderSinks(a, name, props, f.packageCall) }, func() {
			f.readHolder(a, b, props)
		})
	}
}

// readHolder reads one occurrence [a,b) of a holder from the text.
func (f *follower) readHolder(a, b int, props map[string]bool) {
	c := f.text
	{
		before := c.before(a)
		after := c.after(b)
		if (strings.HasSuffix(before, ".") && !strings.HasSuffix(before, "...")) || strings.HasSuffix(before, "?.") {
			return
		}
		if bindingSite(c, a, b, before, after) {
			if exportedBinding(c, a) && !f.followedProps(props) {
				// An importer may read the property (row AX-T1).
				f.fail(a, "exported object holding an axios object")
			}
			return
		}
		if wordBefore(before, "typeof") {
			return
		}
		links, end := postfixChain(c, b)
		if len(links) > 0 {
			l := links[0]
			switch {
			case l.kind == '.' && props[l.name]:
				f.value(a, l.end, a)
			case l.kind == '.':
				if writtenTarget(c, a, end) && len(links) == 1 {
					// Another key of the holder is written: it holds no
					// followed object unless written with one (that value
					// is followed on its own).
					return
				}
			default:
				f.fail(a, "holder read by a computed member or called")
			}
			return
		}
		if writtenTarget(c, a, b) {
			// The local is bound to another object.
			return
		}
		fl := valueFlow(c, a, b, func(int, []chainLink, int) (bool, string) {
			return false, "holder in an expression"
		})
		switch {
		case fl.kind == flowRead && len(fl.also) == 0:
		case fl.kind == flowArgument && fl.prop == "" && len(fl.also) == 0:
			for prop := range props {
				f.argument(argFlow{callee: fl.name, index: fl.index, prop: prop, at: a, objects: f.cur})
			}
		case fl.kind == flowEscape && fl.reason == "destructuring":
			f.destructure(a, props)
		default:
			f.fail(a, "object holding an axios object: "+fl.reason)
		}
	}
}

// followedProps reports whether every property is followed by its name in
// every file.
func (f *follower) followedProps(props map[string]bool) bool {
	for p := range props {
		if !f.props[p] {
			return false
		}
	}
	return true
}

// destructure reads `const { P, Q: x } = H` (H at offset a): the names
// bound to the followed properties are followed; a nested pattern or a
// rest element escapes.
func (f *follower) destructure(a int, props map[string]bool) {
	code, c := f.code, f.text
	before := c.before(a)
	if !strings.HasSuffix(before, "=") {
		f.fail(a, "holder destructured")
		return
	}
	pat := strings.TrimRight(before[:len(before)-1], " \t\r\n")
	if !strings.HasSuffix(pat, "}") {
		f.fail(a, "holder destructured")
		return
	}
	open, ok := c.openOf(len(pat) - 1)
	if !ok {
		f.fail(a, "holder destructured")
		return
	}
	bound, ok := patternBindings(code[open+1 : len(pat)-1])
	if !ok {
		f.fail(a, "holder destructured with a rest or nested element")
		return
	}
	for key, local := range bound {
		if props[key] {
			if local == "" {
				f.fail(a, "nested pattern of a followed property")
				return
			}
			f.add(local, false)
		}
	}
}

// callbackParameter reads the first parameter of an inline arrow or
// function expression: its name, or the locals its object pattern binds.
func callbackParameter(fn string) ([]string, bool) {
	s := strings.TrimSpace(fn)
	if strings.HasPrefix(s, "async") && !isIdentifierByte(s[min(5, len(s)-1)]) {
		s = strings.TrimSpace(s[5:])
	}
	if strings.HasPrefix(s, "function") {
		s = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(s[8:]), "*"))
		s = strings.TrimSpace(s[len(leadingName(s)):])
	}
	if !strings.HasPrefix(s, "(") {
		name := leadingName(s)
		if name == "" || !strings.HasPrefix(strings.TrimSpace(s[len(name):]), "=>") {
			return nil, false
		}
		return []string{name}, true
	}
	close, ok := closeOf(s, 0)
	if !ok {
		return nil, false
	}
	params := splitTopLevel(s[1:close])
	if len(params) == 0 {
		return nil, true
	}
	p := strings.TrimSpace(params[0])
	if strings.HasPrefix(p, "{") {
		end, ok := closeOf(p, 0)
		if !ok {
			return nil, false
		}
		bound, ok := patternBindings(p[1:end])
		if !ok {
			return nil, false
		}
		var out []string
		for _, local := range bound {
			if local == "" {
				return nil, false
			}
			out = append(out, local)
		}
		return out, true
	}
	name := leadingName(p)
	return []string{name}, name != ""
}

// patternBindings reads the entries of an object pattern: key to the
// local it binds ("" for a nested pattern). A rest element fails.
func patternBindings(body string) (map[string]string, bool) {
	out := map[string]string{}
	for _, part := range splitTopLevel(body) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.HasPrefix(part, "...") {
			return nil, false
		}
		key := leadingName(part)
		if key == "" {
			return nil, false
		}
		rest := strings.TrimSpace(part[len(key):])
		switch {
		case rest == "" || strings.HasPrefix(rest, "="):
			out[key] = key
		case strings.HasPrefix(rest, ":"):
			target := strings.TrimSpace(rest[1:])
			local := leadingName(target)
			if local == "" {
				out[key] = ""
				continue
			}
			out[key] = local
		default:
			return nil, false
		}
	}
	return out, true
}

// followProperty follows the property P in this file: every member
// `X.P` (also `?.`) holds the followed object, a destructuring key P binds
// it to the name the pattern gives; a computed access with the key as a
// string literal is an escape.
func (f *follower) followProperty(prop string) {
	code, c := f.code, f.text
	f.use(f.propOrigins[prop])
	c.spend(len(f.src) / 8)
	if f.src != "" && computedKey(f.src, prop) {
		f.fail(strings.Index(f.src, prop), "computed access of the property "+prop)
	}
	for _, at := range c.occurrences(prop) {
		if c.spent() {
			return
		}
		f.use(f.propOrigins[prop])
		a, b := at[0], at[1]
		if a > 0 && code[a-1] == '$' || b < len(code) && code[b] == '$' || f.skipped(a) {
			continue
		}
		if a > 0 && code[a-1] == '#' {
			continue
		}
		f.checked(a, "property", func(t *syntax) []sink { return t.propertySinks(a, f.packageCall) }, func() {
			f.readProperty(prop, a, b)
		})
	}
}

// readProperty reads one occurrence [a,b) of a followed property's name
// from the text.
func (f *follower) readProperty(prop string, a, b int) {
	c := f.text
	{
		before := c.before(a)
		after := c.after(b)
		if (strings.HasSuffix(before, ".") && !strings.HasSuffix(before, "...")) || strings.HasSuffix(before, "?.") {
			f.value(memberChainStart(c, a), b, a)
			return
		}
		if !(strings.HasSuffix(before, "{") || strings.HasSuffix(before, ",")) || !enclosingPattern(c, a) {
			return
		}
		switch {
		case strings.HasPrefix(after, ":") && !strings.HasPrefix(after, "::"):
			rest := strings.TrimLeft(after[1:], " \t\r\n")
			name := leadingName(rest)
			if name == "" {
				f.fail(a, "nested pattern of the property "+prop)
				return
			}
			f.add(name, false)
		case strings.HasPrefix(after, ",") || strings.HasPrefix(after, "}") || strings.HasPrefix(after, "=") && !strings.HasPrefix(after, "=="):
			f.add(prop, false)
		}
	}
}

// bindingSite reports a declaration, parameter, pattern binding, key, or a
// name that only appears in a type or an export list.
func bindingSite(c *codeText, a, b int, before, after string) bool {
	code := c.code
	for _, w := range declarationWords {
		if wordBefore(before, w) {
			return true
		}
	}
	if strings.HasPrefix(after, "=>") {
		// A single arrow parameter.
		return true
	}
	if open := c.enclosingOpen(a); open >= 0 && code[open] == '{' && classBody(c, open) {
		// A class member's name (the value of a field is read on its
		// own).
		st := statementStart(c, open+1, a)
		if classModifiers.MatchString(code[st:a]) {
			return true
		}
	}
	if (strings.HasPrefix(after, ":") && !strings.HasPrefix(after, "::") || strings.HasPrefix(after, "?:")) &&
		(strings.HasSuffix(before, "{") || strings.HasSuffix(before, ",") || strings.HasSuffix(before, ";") || before == "") {
		if open := c.enclosingOpen(a); open >= 0 && code[open] == '{' {
			// A key of an object literal, a pattern or a type member.
			return true
		}
	}
	member := strings.HasPrefix(after, ".") || strings.HasPrefix(after, "?.") || strings.HasPrefix(after, "[") || strings.HasPrefix(after, "(")
	if !member && (strings.HasSuffix(before, "{") || strings.HasSuffix(before, ",") || strings.HasSuffix(before, "[") || strings.HasSuffix(before, ":") || strings.HasSuffix(before, "...")) && enclosingPattern(c, a) {
		return true
	}
	if (strings.HasSuffix(before, "(") || strings.HasSuffix(before, ",")) && parameterList(c, a) {
		return true
	}
	if strings.HasSuffix(before, "{") || strings.HasSuffix(before, ",") {
		// An export list `export { name }` or `export { name as other }`.
		if open := c.enclosingOpen(a); open >= 0 && code[open] == '{' {
			head := c.before(open)
			if wordBefore(head, "export") || wordBefore(head, "type") && wordBefore(strings.TrimSuffix(head, "type"), "export") {
				return true
			}
		}
	}
	return false
}

var classModifiers = regexp.MustCompile(`^\s*(?:(?:public|private|protected|readonly|static|declare|override|accessor|async|get|set)\s+)*#?$`)

var exportLine = regexp.MustCompile(`^\s*export\b`)

// exportedBinding reports a binding of an export statement: a declaration
// on a line starting with `export`, or a name in an export list.
func exportedBinding(c *codeText, a int) bool {
	code := c.code
	line := c.lineStart(a)
	if exportLine.MatchString(code[line:a]) {
		return true
	}
	if open := c.enclosingOpen(a); open >= 0 && code[open] == '{' {
		return wordBefore(c.before(open), "export")
	}
	return false
}

// memberChainStart returns where the member chain ending at the name at a
// starts (`window.axios`, `this.$root.axios`).
func memberChainStart(c *codeText, a int) int {
	s := a
	for !c.spent() {
		before := c.before(s)
		switch {
		case strings.HasSuffix(before, "?."):
			before = strings.TrimRight(before[:len(before)-2], " \t\r\n")
		case strings.HasSuffix(before, ".") && !strings.HasSuffix(before, "..."):
			before = strings.TrimRight(before[:len(before)-1], " \t\r\n")
		default:
			return s
		}
		for strings.HasSuffix(before, ")") || strings.HasSuffix(before, "]") || strings.HasSuffix(before, "!") {
			if strings.HasSuffix(before, "!") {
				before = before[:len(before)-1]
				continue
			}
			open, ok := c.openOf(len(before) - 1)
			if !ok {
				return s
			}
			before = c.before(open)
		}
		w := lastWord(before)
		if w == "" {
			return len(before)
		}
		s = len(before) - len(w)
	}
	return s
}

// reference handles a factory named without a call.
func (f *follower) reference(a, b int) {
	if writtenTarget(f.text, a, b) {
		return
	}
	fl := valueFlow(f.text, a, b, func(s int, links []chainLink, end int) (bool, string) {
		return false, "function value used"
	})
	switch fl.kind {
	case flowRead:
	case flowName:
		f.add(fl.name, true)
	default:
		f.fail(a, "function giving the value: "+fl.reason)
	}
}

// value follows the value of the expression starting at s whose postfix
// chain starts at b (at is the occurrence, for the report).
func (f *follower) value(s, b, at int) {
	links, end := postfixChain(f.text, b)
	if len(links) == 0 {
		end = b
	}
	valued, consumedEnd, escape := f.chain(s, links, end)
	if escape != "" {
		f.fail(at, escape)
		return
	}
	if !valued {
		return
	}
	_ = consumedEnd
	if name, ok := defaultValueOf(f.text, s); ok {
		// `{ c = V }`, `[c = V]`, `(c = V) =>`: the name may hold it.
		if name == "" || !f.axiosMode {
			f.fail(at, "default value")
			return
		}
		f.add(name, false)
		return
	}
	if writtenTarget(f.text, s, end) {
		if len(links) == 0 {
			// The name is bound to another value.
			return
		}
		f.fail(at, "written")
		return
	}
	fl := valueFlow(f.text, s, end, func(gs int, links []chainLink, gend int) (bool, string) {
		valued, _, escape := f.chain(gs, links, gend)
		if escape == "" && valued && writtenTarget(f.text, gs, gend) {
			escape = "written"
		}
		return !valued, escape
	})
	for _, name := range fl.also {
		if !f.axiosMode {
			f.fail(at, "assigned inside an expression")
			return
		}
		f.add(name, false)
	}
	switch fl.kind {
	case flowRead:
	case flowName:
		f.add(fl.name, false)
	case flowFactory:
		f.add(fl.name, true)
	case flowProperty:
		f.saw(sink{kind: sinkProp, name: fl.name})
		if f.axiosMode && f.props[fl.name] {
			// Stored as a property every member of whose name is
			// followed (`window.axios = axios`).
			if f.propOrigins[fl.name].merge(f.cur) {
				f.propsDone[fl.name] = false
			}
			break
		}
		f.fail(at, "stored as the property "+fl.name)
	case flowHolder:
		if !f.axiosMode {
			f.fail(at, "stored in an object")
			return
		}
		f.addHolder(fl.name, fl.prop)
	case flowArgument:
		if !f.axiosMode {
			f.fail(at, "call argument")
			return
		}
		if f.packageCall != nil && f.packageCall(fl.name) {
			// A function of an installed package: what it does with the
			// object is not read (a known gap, as for every package), and
			// its result may be the object itself. Arguments that name an
			// address key or the members say what it does.
			if f.callNamesAddress(fl.callStart, fl.callEnd) {
				f.fail(at, "written")
				return
			}
			f.value(fl.callStart, fl.callEnd, at)
			return
		}
		f.argument(argFlow{callee: fl.name, index: fl.index, prop: fl.prop, at: at, objects: f.cur})
	case flowExportDefault:
		if f.axiosMode {
			f.saw(sink{kind: sinkExport})
			f.exportDefault = true
			f.defaultOrigins.merge(f.cur)
			return
		}
		f.fail(at, "exported")
	default:
		if !f.axiosMode && fl.reason == "destructuring" {
			// `const { a, b: c } = await import(…)`: the bound members of
			// the loaded value are followed.
			if bound, ok := destructuredFrom(f.text, s); ok {
				for _, local := range bound {
					if local == "" {
						f.fail(at, "nested pattern of a loaded value")
						return
					}
					f.add(local, false)
				}
				return
			}
		}
		f.fail(at, fl.reason)
	}
}

var patternHead = regexp.MustCompile(`^(?:export\s+)?(?:const|let|var)\s*\{`)

// destructuredFrom reads the object pattern of `const { … } = [await] V`
// for the value V at s: the keys and the locals they bind.
func destructuredFrom(c *codeText, s int) (map[string]string, bool) {
	code := c.code
	block := c.enclosingOpen(s)
	st := statementStart(c, block+1, s)
	prefix := strings.TrimSpace(code[st:s])
	if !patternHead.MatchString(prefix) {
		return nil, false
	}
	open := st + strings.Index(code[st:s], "{")
	close, ok := c.closeOf(open)
	if !ok || close > s {
		return nil, false
	}
	rest := strings.TrimSpace(code[close+1 : s])
	rest = strings.TrimSpace(strings.TrimPrefix(rest, "="))
	if rest != "" && rest != "await" {
		return nil, false
	}
	return patternBindings(code[open+1 : close])
}

// axiosStatics are the members of the axios module other than those of an
// instance (axios 1.21.0): reading or calling one hands on no axios object.
var axiosStatics = map[string]bool{
	"isAxiosError": true, "isCancel": true, "all": true, "spread": true, "toFormData": true, "formToJSON": true,
	"AxiosError": true, "AxiosHeaders": true, "HttpStatusCode": true, "CancelToken": true, "CanceledError": true, "Cancel": true,
	"VERSION": true, "getAdapter": true, "mergeConfig": true,
}

// defaultValueOf reports a value at s that is the default of a pattern
// element or a parameter, and the name it is the default of ("" when the
// text before `=` is not one plain name).
func defaultValueOf(c *codeText, s int) (string, bool) {
	before := c.before(s)
	if !strings.HasSuffix(before, "=") {
		return "", false
	}
	inPattern := enclosingPattern(c, s)
	if !inPattern && !parameterList(c, s) {
		return "", false
	}
	head := strings.TrimRight(before[:len(before)-1], " \t\r\n")
	name := lastWord(head)
	lead := strings.TrimRight(head[:len(head)-len(name)], " \t\r\n")
	if leadingName(name) != name || lead == "" {
		return "", true
	}
	switch c := lead[len(lead)-1]; {
	case c == ',' || c == '{' || c == '[' || c == '(':
	case c == ':' && inPattern:
	default:
		return "", true
	}
	return name, true
}

// chain evaluates the postfix chain of a followed value: whether the value
// at its end is still the followed value (valued), and an escape.
func (f *follower) chain(s int, links []chainLink, end int) (bool, int, string) {
	called := false
	for i := 0; i < len(links); i++ {
		l := links[i]
		if f.axiosMode {
			switch {
			case l.kind == '.' && (l.name == "defaults" || l.name == "interceptors"):
				// The audit judges the member's shape.
				f.saw(sink{kind: sinkSite, name: strconv.Itoa(l.start)})
				f.sites[l.start] = true
				if f.siteOrigins[l.start] == nil {
					f.siteOrigins[l.start] = origins{}
				}
				f.siteOrigins[l.start].merge(f.cur)
				return false, l.end, ""
			case l.kind == '.' && l.name == "default":
				continue
			case l.kind == '.' && l.name == "create":
				if i+1 < len(links) && links[i+1].kind == '(' {
					// Another object, whose defaults start as a copy of
					// this one's.
					i++
					key := fmt.Sprintf("%s:%d", f.file, s)
					if f.parents[key] == nil {
						f.parents[key] = origins{}
					}
					f.parents[key].merge(f.cur)
					f.cur = origins{key: true}
					continue
				}
				return false, l.end, "axios.create read as a value"
			case l.kind == '.' && l.name == "Axios":
				return false, l.end, "the Axios class read"
			case l.kind == '[':
				return false, l.end, "computed member"
			}
			// A request method, a helper or a call of the object: its value
			// is no axios object. A write through a member of the object
			// (`axios.get = f`) escapes.
			if l.kind == '(' {
				return false, l.end, ""
			}
			rest := links[i:]
			for _, r := range rest {
				if r.kind == '(' {
					called = true
				}
			}
			if !called && writtenTarget(f.text, s, end) {
				return false, end, "member written"
			}
			if !instanceMembers[l.name] && !axiosStatics[l.name] {
				// `then` of a promise of it, `valueOf`, a member the
				// repository added: it may hand the object on.
				return false, end, "member " + l.name
			}
			return false, end, ""
		}
		// Load mode: members keep the loaded value; a call ends it, except
		// `then(callback)`, whose callback parameter receives it.
		switch l.kind {
		case '.', '[':
			if l.name == "defaults" || l.name == "interceptors" {
				f.touches = true
			}
			continue
		}
		if i > 0 && links[i-1].kind == '.' && links[i-1].name == "then" {
			args := splitTopLevel(f.code[l.start+1 : l.end-1])
			if len(args) == 0 {
				return false, l.end, ""
			}
			params, ok := callbackParameter(args[0])
			if !ok {
				return false, l.end, "then callback not inline"
			}
			for _, p := range params {
				f.add(p, false)
			}
		}
		return false, l.end, ""
	}
	if !f.axiosMode && len(links) > 0 && writtenTarget(f.text, s, end) {
		return false, end, "written"
	}
	return true, end, ""
}
