package entry

import (
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file reads clap's derive (rows ECL-K1, ECL-K2, ECL-R1..ECL-R6,
// ECL-S1, ECL-U1, ECL-C2, ECL-D of docs/contract/claims/entry-rust.md):
// which types derive `Parser`, `Subcommand` or `Args` from clap, and the
// command tree a Parser type builds, in clap_derive's emission order.

// rsDerive is what the derives of one struct or enum are.
type rsDerive struct {
	parser, subcommand, args bool
	// other marks a derive the rows do not read (not std's, not clap's):
	// a proc macro whose output is not visible (EA-1).
	other bool
	// unread marks a clap derive that does not resolve to clap with its
	// derive feature on.
	unread bool
	// featureDefault marks a clap derive whose `derive` feature the
	// package enables only through its own `default` feature (Cargo row
	// DF-10): read under EA-7.
	featureDefault bool
	// macro marks a non-inert attribute on the item or an item around it
	// (an attribute macro: EA-1, grammar row RSG-196).
	macro bool
}

// rsStdDerives are std's derive macros (prelude names, not shadowed).
var rsStdDerives = map[string]bool{"Debug": true, "Clone": true, "Copy": true, "PartialEq": true, "Eq": true, "PartialOrd": true,
	"Ord": true, "Hash": true, "Default": true}

// rsClapHelpers are clap_derive's helper attributes (API audit RA-390..
// RA-402).
var rsClapHelpers = map[string]bool{"command": true, "clap": true, "arg": true, "group": true, "value": true}

// derives returns (and caches) the derives of a struct or enum item.
func (p *rsPass) derives(ref rsItemRef) rsDerive {
	d := p.derivesOf(ref)
	if d.featureDefault {
		p.featureDefault = true
	}
	return d
}

// derivesOf computes (and caches) derives.
func (p *rsPass) derivesOf(ref rsItemRef) rsDerive {
	key := rsItemKey(ref)
	if d, ok := p.deriveCache[key]; ok {
		return d
	}
	var d rsDerive
	it := ref.f.e.Items[ref.i]
	for _, a := range it.Attrs {
		if a.Path != "derive" {
			continue
		}
		for _, path := range a.Derives {
			last := path
			if i := strings.LastIndex(path, "::"); i >= 0 {
				last = path[i+2:]
			}
			crate, name, ok := p.r.EntryExternal(ref.f.path, it.Span.Contract(), path)
			switch {
			case ok && (crate == "clap" || crate == "clap_derive") && (name == "Parser" || name == "Subcommand" || name == "Args"):
				if row, ok := rsAPI("clap_derive", name); !ok || row.Class != "read" {
					d.unread = true
				}
				if crate == "clap" && !p.r.EntryFeature(ref.f.path, []string{"clap"}, []string{"derive"}) {
					// DF rows: clap re-exports the derives only with its
					// `derive` feature; row DF-10: through the package's
					// own default feature, under EA-7.
					if p.r.EntryFeatureDefault(ref.f.path, []string{"clap"}, []string{"derive"}) {
						tag("DF-10")
						d.featureDefault = true
					} else {
						d.unread = true
					}
				}
				switch name {
				case "Parser":
					d.parser = true
				case "Subcommand":
					d.subcommand = true
				case "Args":
					d.args = true
				}
			case ok && (crate == "clap" || crate == "clap_derive") && name == "ValueEnum":
			case !ok && !strings.Contains(path, "::") && rsStdDerives[last] && !p.r.EntryScanned(ref.f.path, it.Span.Contract(), last):
			case !ok && (last == "Parser" || last == "Subcommand" || last == "Args"):
				d.unread = true
			default:
				d.other = true
			}
		}
	}
	d.macro = ref.f.itemMacroAttrs(ref.i, func(a facts.RsAttr) bool { return rsClapHelpers[a.Path] })
	p.deriveCache[key] = d
	return d
}

func rsItemKey(ref rsItemRef) string { return ref.f.path + "\x00" + itoa(ref.i) }

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	neg := i < 0
	if neg {
		i = -i
	}
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

// deriveType resolves a type path written at span to a struct or enum
// item of the repository (without configured code).
func (p *rsPass) deriveType(f *rsFile, span facts.RsSpan, path string) (rsItemRef, bool) {
	path = strings.TrimPrefix(path, "<")
	if strings.ContainsAny(path, "<> ") {
		return rsItemRef{}, false
	}
	id, _, ok := p.r.EntryResolve(f.path, span.Contract(), path)
	if !ok {
		return rsItemRef{}, false
	}
	ref, ok := p.byID[id]
	if !ok {
		return rsItemRef{}, false
	}
	switch ref.f.e.Items[ref.i].Kind {
	case facts.RsItemStruct, facts.RsItemEnum:
		return ref, true
	}
	return rsItemRef{}, false
}

// rsWrapper reports a prelude `Option` or `Box` (not shadowed) around a
// type, returning the inner type.
func (p *rsPass) unwrapType(f *rsFile, span facts.RsSpan, t *facts.RsExpr) (inner *facts.RsExpr, option bool, ok bool) {
	if t == nil || t.Kind != facts.RsType {
		return nil, false, false
	}
	switch t.Name {
	case "Option", "std::option::Option", "::std::option::Option", "core::option::Option":
		if len(t.Args) != 1 || t.Name == "Option" && p.r.EntryScanned(f.path, span.Contract(), "Option") {
			return nil, false, false
		}
		in, _, ok := p.unwrapType(f, span, &t.Args[0])
		if !ok {
			return nil, false, false
		}
		return in, true, true
	case "Box", "std::boxed::Box", "::std::boxed::Box":
		if len(t.Args) != 1 || t.Name == "Box" && p.r.EntryScanned(f.path, span.Contract(), "Box") {
			return nil, false, false
		}
		in, opt, ok := p.unwrapType(f, span, &t.Args[0])
		return in, opt, ok
	}
	if len(t.Args) != 0 {
		return nil, false, false
	}
	return t, false, true
}

// rsFlag is a boolean setting: known (a literal last writer) or not.
type rsFlag struct {
	set, known, value bool
}

func (f *rsFlag) write(v bool) { *f = rsFlag{set: true, known: true, value: v} }
func (f *rsFlag) unknown()     { *f = rsFlag{set: true} }

// rsCmd is one command of a clap tree (derive or builder) before it is
// emitted.
type rsCmd struct {
	name   string
	file   *rsFile
	span   facts.RsSpan
	owner  string
	parent *rsCmd
	// children in registration order; childrenUnread when a part of the
	// level is not read (ECL-K2, ECL-B2, ECL-D).
	children []*rsCmd
	// types are the structs whose fields the command takes (row EF-19).
	types          []rsItemRef
	childrenUnread bool
	aliases        []string
	aliasesUnknown bool
	hidden         rsFlag
	subRequired    rsFlag
	// needsSub: the parsed value needs a subcommand (a non-Option
	// subcommand field, a `#[command(subcommand)]` variant, a Parser
	// enum: ECL-S1), so the command never runs alone.
	needsSub bool
	// runnableUnknown: `arg_required_else_help` not proven false, an
	// argument group (ECL-S1).
	runnableUnknown bool
	// asserted: arguments or asserted settings on the level (ECL-P2): its
	// handler rests on clap's startup checks (EA-3).
	asserted  bool
	inferSub  rsFlag
	noHelpSub rsFlag
	external  bool
	// conditional: configured code registers it (ECL-C2, ECL-C1).
	conditional bool
	// assumes are the assumptions its existence rests on (EA-1 for an
	// attribute macro or unread derive on its item).
	assumes rsSet
	// duplicate: a word of its level repeats (ECL-P2); shadowed: an
	// earlier registration (or the implicit help) holds its name.
	duplicate, shadowed bool
	// handler as the dispatch proves it (fact) and the assumptions a
	// handler that needs them rests on.
	handler        Handler
	dispatched     bool
	handlerAssumes rsSet
	dispatchNote   string
	// Derive: the enum and variant the command is, the enum of its
	// children, the field (of its struct or named variant) holding them,
	// and how an arm reaches its value.
	enum     rsItemRef
	variant  string
	subEnum  rsItemRef
	hasEnum  bool
	subField string
	// subOptional: the subcommand field is an `Option` (arms match
	// `Some(..)` and `None`).
	subOptional bool
	// groupAbove: an argument group on the command (validated at parse
	// time whatever subcommand is given: ECL-S1).
	group bool
	// argsType is the Args struct of a tuple variant (its fields hold
	// subField), argsTuple marks a tuple variant, subVariant a
	// `#[command(subcommand)]` variant (the arm binding is the enum).
	argsType   rsItemRef
	argsTuple  bool
	subVariant bool
	// Builder: the identity of the command's chain (for dispatch).
	builderID int
}

func (c *rsCmd) path() []string {
	var out []string
	for x := c; x != nil && x.parent != nil; x = x.parent {
		out = append([]string{x.name}, out...)
	}
	return out
}

// rsDeriveCtx carries a derive walk: the version file, the types on the
// way (cycles refuse) and whether the tree is readable at all.
type rsDeriveCtx struct {
	seen   []string
	unread bool
	// build is what the key values of the tree's helper attributes rest
	// on (keyValues): clap_derive evaluates them while it builds the
	// command, inside the parse (review finding RV-A4).
	build rsStart
}

// values reads the key values of a list of helper attributes into the
// walk's build state (keyValues).
func (p *rsPass) values(ctx *rsDeriveCtx, f *rsFile, span facts.RsSpan, attrs []facts.RsAttr, fieldType *facts.RsExpr) {
	ctx.build = ctx.build.merge(p.keyValues(f, span, attrs, fieldType))
}

// keysOf returns the key items of a clap helper attribute, ok false for a
// form the rows do not read.
func keysOf(a facts.RsAttr) ([]rsKey, bool) {
	return rsKeys(a)
}

// applyKeys applies the command keys of a list of attributes (the helper
// attributes `command` and `clap`) to a command in order; ok is false for
// a key the rows do not read (ECL-D: an unaudited or refused key, a
// `cfg_attr`, an unreadable argument list). Keys handled by the structure
// (subcommand, flatten, skip, external_subcommand, rename_all) are left to
// the caller.
func (p *rsPass) applyKeys(c *rsCmd, attrs []facts.RsAttr, named *string) bool {
	for _, a := range attrs {
		switch a.Path {
		case "cfg_attr":
			tag("ECL-D")
			return false
		case "group":
			tag("ECL-P2")
			c.asserted, c.runnableUnknown, c.group = true, true, true
			continue
		case "arg", "value":
			c.asserted = true
			continue
		case "command", "clap":
		default:
			continue
		}
		keys, ok := keysOf(a)
		if !ok {
			tag("ECL-D")
			return false
		}
		for _, k := range keys {
			if !p.applyKey(c, k, named) {
				tag("ECL-D")
				return false
			}
		}
	}
	return true
}

// rsStructureKeys are the magic keys the structure reads.
var rsStructureKeys = map[string]bool{"subcommand": true, "flatten": true, "skip": true, "external_subcommand": true, "rename_all": true}

func (p *rsPass) applyKey(c *rsCmd, k rsKey, named *string) bool {
	if rsStructureKeys[k.Key] {
		return true
	}
	row, ok := rsDeriveKey(k.Key)
	if !ok || row.Class == "refuse" {
		return false
	}
	if row.Class == "no-effect" {
		return true
	}
	switch k.Key {
	case "name":
		tag("ECL-R1")
		if s, ok := rsTokString(k.Value); ok && k.Form == rsKeyAssign && named != nil {
			*named = s
			return true
		}
		return false
	case "alias", "visible_alias":
		tag("ECL-R4")
		if s, ok := rsTokString(k.Value); ok && k.Form == rsKeyAssign {
			c.aliases = append(c.aliases, s)
		} else if k.Form == rsKeyAssign && rsTokNone(k.Value) {
			c.aliases, c.aliasesUnknown = nil, false
		} else {
			c.aliasesUnknown = true
		}
	case "aliases", "visible_aliases":
		tag("ECL-R4")
		if l, ok := rsTokStrings(k.Value); ok && k.Form == rsKeyAssign {
			c.aliases = append(c.aliases, l...)
		} else {
			c.aliasesUnknown = true
		}
	case "hide":
		tag("ECL-R4")
		if v, ok := rsTokBool(k.Value); ok && k.Form == rsKeyAssign {
			c.hidden.write(v)
		} else {
			c.hidden.unknown()
		}
	case "subcommand_required":
		tag("ECL-S1")
		if v, ok := rsTokBool(k.Value); ok && k.Form == rsKeyAssign {
			c.subRequired.write(v)
		} else {
			c.subRequired.unknown()
		}
	case "arg_required_else_help":
		tag("ECL-S1")
		if v, ok := rsTokBool(k.Value); !ok || k.Form != rsKeyAssign || v {
			c.runnableUnknown = true
		}
	case "infer_subcommands":
		tag("ECL-U1")
		if v, ok := rsTokBool(k.Value); ok && k.Form == rsKeyAssign {
			c.inferSub.write(v)
		} else {
			c.inferSub.unknown()
		}
	case "disable_help_subcommand":
		tag("ECL-P2")
		if v, ok := rsTokBool(k.Value); ok && k.Form == rsKeyAssign {
			c.noHelpSub.write(v)
		} else {
			c.noHelpSub.unknown()
		}
	case "allow_external_subcommands", "external_subcommand_value_parser":
		tag("ECL-R5")
		c.external = true
	default:
		// Every other read key is an asserted setting, an argument or a
		// flag form (ECL-P2; flag forms add words: ECL-B3).
		tag("ECL-P2")
		c.asserted = true
		if strings.Contains(k.Key, "flag") {
			c.aliasesUnknown = true
		}
	}
	return true
}

// hasKey reports whether a list of helper attributes holds a flag key.
func hasKey(attrs []facts.RsAttr, key string) bool {
	for _, a := range attrs {
		if a.Path != "command" && a.Path != "clap" {
			continue
		}
		keys, _ := rsKeys(a)
		for _, k := range keys {
			if k.Key == key {
				return true
			}
		}
	}
	return false
}

// renameAll returns the last literal `rename_all` of helper attributes;
// ok false for a non-literal one.
func renameAll(attrs []facts.RsAttr) (string, bool, bool) {
	style, set := "", false
	for _, a := range attrs {
		if a.Path != "command" && a.Path != "clap" {
			continue
		}
		keys, _ := rsKeys(a)
		for _, k := range keys {
			if k.Key != "rename_all" {
				continue
			}
			s, ok := rsTokString(k.Value)
			if !ok || k.Form != rsKeyAssign {
				return "", true, false
			}
			style, set = s, true
		}
	}
	return style, set, true
}

// fieldAttrs returns whether a field's configuration attributes make it
// conditional (cfg) or unread (cfg_attr on a clap field: ECL-C2).
func fieldCfg(attrs []facts.RsAttr) (conditional, unread bool) {
	st := rsCfgOf(attrs)
	return st.cfg, st.cfgAttr
}

// deriveTree builds the command tree of a Parser type (ECL-K1): its
// fields, its own settings and, for a Parser enum, its variants.
func (p *rsPass) deriveTree(root rsItemRef) *rsCmd {
	it := root.f.e.Items[root.i]
	c := &rsCmd{file: root.f, span: it.Span, owner: root.f.ids[root.i], assumes: rsSet{}}
	ctx := &rsDeriveCtx{}
	p.featureDefault = false
	d := p.derives(root)
	if d.unread {
		return nil
	}
	if d.other || d.macro {
		tag("ECL-D")
		c.assumes.add("EA-1")
	}
	if root.f.itemCfg(root.i).cfg {
		tag("ECL-C2")
		c.conditional = true
	}
	switch it.Kind {
	case facts.RsItemStruct:
		rootName := ""
		if !p.structInto(c, root, ctx, &rootName) {
			return nil
		}
	case facts.RsItemEnum:
		// A Parser enum: its variants are the subcommands, and a value
		// needs one (ECL-S1).
		c.needsSub = true
		c.subEnum, c.hasEnum = root, true
		// ECL-R1: a Parser enum's own `name` names the root command
		// (clap_derive's `Command::new(name)`, as a Parser struct's).
		rootName := ""
		if !p.enumInto(c, root, ctx, &rootName) {
			return nil
		}
	default:
		return nil
	}
	if ctx.unread {
		return nil
	}
	if ctx.build.refused {
		// A key value that visibly ends the program while clap builds
		// the command: nothing is claimed (RV-A4).
		tag("ECL-K1")
		return nil
	}
	c.assumes.add(ctx.build.assumes.list()...)
	if p.featureDefault {
		// Row DF-10: a derive of the tree resolves to clap only with the
		// package's default features, a build option not read (EA-7):
		// every command of the tree rests on it.
		var mark func(x *rsCmd)
		mark = func(x *rsCmd) {
			x.assumes.add("EA-7")
			for _, ch := range x.children {
				mark(ch)
			}
		}
		mark(c)
	}
	return c
}

// structInto applies a struct's fields and own settings to a command, in
// clap_derive's order (fields, then the struct's own keys); false when the
// struct is not read at all.
func (p *rsPass) structInto(c *rsCmd, ref rsItemRef, ctx *rsDeriveCtx, named *string) bool {
	key := rsItemKey(ref)
	if slices.Contains(ctx.seen, key) {
		return false
	}
	ctx.seen = append(ctx.seen, key)
	defer func() { ctx.seen = ctx.seen[:len(ctx.seen)-1] }()
	it := ref.f.e.Items[ref.i]
	c.types = append(c.types, ref)
	p.values(ctx, ref.f, it.Span, it.Attrs, nil)
	if it.Shape != "named" && it.Shape != "unit" && len(it.Fields) > 0 {
		c.childrenUnread = true
		return true
	}
	p.fieldsInto(c, ref.f, it.Fields, ctx)
	return p.applyKeys(c, it.Attrs, named)
}

// fieldsInto applies the fields of a struct or named variant to a
// command (ECL-K2, ECL-R3 for flatten).
func (p *rsPass) fieldsInto(c *rsCmd, f *rsFile, fields []facts.RsField, ctx *rsDeriveCtx) {
	for _, fd := range fields {
		p.values(ctx, f, fd.Span, fd.Attrs, fd.Type)
		conditional, unread := fieldCfg(fd.Attrs)
		if unread {
			tag("ECL-C2")
			c.childrenUnread = true
			continue
		}
		switch {
		case hasKey(fd.Attrs, "subcommand"):
			tag("ECL-K2")
			inner, optional, ok := p.unwrapType(f, fd.Span, fd.Type)
			var ref rsItemRef
			if ok {
				ref, ok = p.deriveType(f, fd.Span, inner.Name)
			}
			if ok {
				d := p.derives(ref)
				ok = ref.f.e.Items[ref.i].Kind == facts.RsItemEnum && (d.subcommand || d.parser) && !d.unread
			}
			if !ok || c.hasEnum {
				if inner != nil && !optional {
					// The value needs a subcommand whatever the enum is.
					c.needsSub = true
				} else if inner == nil {
					c.runnableUnknown = true
				}
				c.childrenUnread = true
				p.b.Diagnose(f.path, "info", CodeChildUnproven, "a clap subcommand field whose type is not a read Subcommand enum: its commands are not read")
				continue
			}
			if p.derives(ref).other || p.derives(ref).macro {
				c.assumes.add("EA-1")
			}
			c.subEnum, c.hasEnum, c.subField, c.subOptional = ref, true, fd.Name, optional
			if !optional && !conditional {
				// The value needs a subcommand whatever the enum's read
				// gives (review finding RV-A6).
				c.needsSub = true
			}
			before := len(c.children)
			// A Parser enum as a field's type is read through its
			// Subcommand impl: its own `name` names no command there
			// (clap_derive applies it only in its CommandFactory, RV-A6).
			var fieldName *string
			if p.derives(ref).parser {
				fieldName = new(string)
			}
			if !p.enumInto(c, ref, ctx, fieldName) {
				// The children read before the refused key are not
				// claimed.
				c.children = c.children[:before]
				c.childrenUnread = true
				continue
			}
			if conditional {
				for _, ch := range c.children[before:] {
					ch.conditional = true
				}
			}
			if !optional {
				// clap_derive emits subcommand_required(true) after the
				// enum's own keys; the value needs a subcommand.
				if conditional {
					c.subRequired.unknown()
				} else {
					c.subRequired.write(true)
					c.needsSub = true
				}
			}
		case hasKey(fd.Attrs, "flatten"):
			tag("ECL-R3")
			inner, _, ok := p.unwrapType(f, fd.Span, fd.Type)
			var ref rsItemRef
			if ok {
				ref, ok = p.deriveType(f, fd.Span, inner.Name)
			}
			if ok {
				d := p.derives(ref)
				ok = ref.f.e.Items[ref.i].Kind == facts.RsItemStruct && (d.args || d.parser) && !d.unread
			}
			if !ok {
				// The flattened type's fields may hold subcommands.
				c.childrenUnread = true
				c.asserted = true
				continue
			}
			c.asserted = true
			if !p.structInto(c, ref, ctx, nil) {
				c.childrenUnread = true
			}
		case hasKey(fd.Attrs, "skip"):
		default:
			c.asserted = true
			if !p.applyKeys(c, rsAttrs(fd.Attrs, "cfg_attr"), nil) {
				c.childrenUnread = true
			}
		}
	}
}

// enumInto applies a Subcommand enum's variants (ECL-R1..ECL-R6) and then
// its own keys to a command; false when the enum's keys are not read.
// named receives the enum's own `name` (a Parser enum's root; nil for a
// Subcommand enum, where the key is not read).
func (p *rsPass) enumInto(c *rsCmd, ref rsItemRef, ctx *rsDeriveCtx, named *string) bool {
	key := rsItemKey(ref)
	if slices.Contains(ctx.seen, key) {
		return false
	}
	ctx.seen = append(ctx.seen, key)
	defer func() { ctx.seen = ctx.seen[:len(ctx.seen)-1] }()
	it := ref.f.e.Items[ref.i]
	p.values(ctx, ref.f, it.Span, it.Attrs, nil)
	style, _, ok := renameAll(it.Attrs)
	if !ok {
		return false
	}
	for _, v := range it.Variants {
		p.variantInto(c, ref, v, style, ctx)
	}
	return p.applyKeys(c, it.Attrs, named)
}

// variantInto adds the command of one variant (or the variants a
// flattened variant brings).
func (p *rsPass) variantInto(c *rsCmd, enum rsItemRef, v facts.RsVariant, enumStyle string, ctx *rsDeriveCtx) {
	f := enum.f
	p.values(ctx, f, v.Span, v.Attrs, nil)
	if v.Shape == "tuple" {
		for _, fd := range v.Fields {
			p.values(ctx, f, fd.Span, fd.Attrs, fd.Type)
		}
	}
	conditional, unread := fieldCfg(v.Attrs)
	if unread || f.attrsMacro(v.Attrs) {
		tag("ECL-D")
		c.childrenUnread = true
		return
	}
	switch {
	case hasKey(v.Attrs, "skip"):
		tag("ECL-R6")
		return
	case hasKey(v.Attrs, "external_subcommand"):
		tag("ECL-R5")
		if conditional {
			c.childrenUnread = true
		} else {
			c.external = true
		}
		return
	case hasKey(v.Attrs, "flatten"):
		tag("ECL-R3")
		ref, ok := p.variantFieldType(f, v)
		if ok {
			d := p.derives(ref)
			ok = ref.f.e.Items[ref.i].Kind == facts.RsItemEnum && (d.subcommand || d.parser) && !d.unread
		}
		before := len(c.children)
		if !ok || !p.enumInto(c, ref, ctx, nil) {
			c.children = c.children[:before]
			c.childrenUnread = true
			return
		}
		if conditional {
			for _, ch := range c.children[before:] {
				ch.conditional = true
			}
		}
		return
	}
	tag("ECL-R1")
	child := &rsCmd{file: f, span: v.Span, owner: f.ids[enum.i], parent: c, enum: enum, variant: v.Name, conditional: conditional || c.conditional,
		assumes: rsSet{}}
	style, set, ok := renameAll(v.Attrs)
	if !ok {
		c.childrenUnread = true
		return
	}
	if !set {
		style = enumStyle
	}
	if style == "" {
		style = "kebab-case"
	}
	named := ""
	switch {
	case hasKey(v.Attrs, "subcommand"):
		tag("ECL-R2")
		ref, ok := p.variantFieldType(f, v)
		if ok {
			d := p.derives(ref)
			ok = ref.f.e.Items[ref.i].Kind == facts.RsItemEnum && (d.subcommand || d.parser) && !d.unread
		}
		child.needsSub, child.subVariant = true, true
		if !ok {
			child.childrenUnread = true
			break
		}
		child.subEnum, child.hasEnum = ref, true
		if !p.enumInto(child, ref, ctx, nil) {
			child.childrenUnread = true
		}
		child.subRequired.write(true)
	case v.Shape == "named":
		p.fieldsInto(child, f, v.Fields, ctx)
	case v.Shape == "tuple":
		if len(v.Fields) != 1 {
			c.childrenUnread = true
			return
		}
		child.argsTuple = true
		ref, ok := p.variantFieldType(f, v)
		if ok {
			d := p.derives(ref)
			ok = ref.f.e.Items[ref.i].Kind == facts.RsItemStruct && (d.args || d.parser) && !d.unread
			if ok && (d.other || d.macro) {
				child.assumes.add("EA-1")
			}
		}
		if !ok {
			child.childrenUnread, child.asserted = true, true
			break
		}
		child.argsType = ref
		if !p.structInto(child, ref, ctx, &named) {
			child.childrenUnread = true
		}
	}
	if !p.applyKeys(child, v.Attrs, &named) {
		c.childrenUnread = true
		if named == "" {
			p.b.Diagnose(f.path, "info", CodeCommandNameDynamic, "a clap variant whose command keys are not read: its command is not claimed")
		}
		return
	}
	if named != "" {
		child.name = named
	} else {
		name, ok := rsCasing(v.Name, style)
		if !ok {
			c.childrenUnread = true
			return
		}
		child.name = name
	}
	c.children = append(c.children, child)
}

// variantFieldType resolves the type of a variant's one unnamed field.
func (p *rsPass) variantFieldType(f *rsFile, v facts.RsVariant) (rsItemRef, bool) {
	if v.Shape != "tuple" || len(v.Fields) != 1 {
		return rsItemRef{}, false
	}
	inner, _, ok := p.unwrapType(f, v.Fields[0].Span, v.Fields[0].Type)
	if !ok {
		return rsItemRef{}, false
	}
	return p.deriveType(f, v.Fields[0].Span, inner.Name)
}

// attrsMacro reports an attribute in a list that is neither inert, a
// configuration attribute nor a clap helper (an attribute macro).
func (f *rsFile) attrsMacro(attrs []facts.RsAttr) bool {
	for _, a := range attrs {
		if rsAttrInert(a) || a.Path == "cfg" || a.Path == "cfg_attr" || rsClapHelpers[a.Path] {
			continue
		}
		return true
	}
	return false
}
