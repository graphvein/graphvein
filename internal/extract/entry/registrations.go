package entry

import (
	"bytes"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/rust"
)

// Registrations found and not read (row EF-19). A pass claims a command or
// tool only when it can follow the program that registers it; a file may
// hold registrations no claimed program has. "None found" would then be
// wrong, so each such file gets one diagnostic per library with the count
// and the reason. The registrations are syntax: the row claims that they
// are written in the file, never a name, a program or a handler.

// registration is one command or tool registration, or (made) the
// construction of a program or server.
type registration struct {
	file, transport, library string
	span                     contract.Span
	// why is the reason it is not read, when the syntax shows one.
	why string
	// uncounted marks a form that registers a number of commands or tools
	// the syntax does not show; no pass reads one.
	uncounted bool
}

// Transports of a registration.
const (
	regCommand = "commands"
	regTool    = "tools"
)

// registrationSet is what the files of one language register and make.
type registrationSet struct {
	regs, made []registration
}

// Hold marks a registration site a claimed record rests on beside its own
// site (a click command attached by add_command).
func (b *Builder) Hold(file string, span contract.Span) {
	if b.held == nil {
		b.held = map[string]bool{}
	}
	b.held[holdKey(file, span)] = true
}

func holdKey(file string, s contract.Span) string {
	return fmt.Sprintf("%s\x00%d:%d-%d:%d", file, s.StartLine, s.StartColumn, s.EndLine, s.EndColumn)
}

// spanWithin reports that inner lies inside outer.
func spanWithin(inner, outer contract.Span) bool {
	after := inner.StartLine > outer.StartLine || inner.StartLine == outer.StartLine && inner.StartColumn >= outer.StartColumn
	before := inner.EndLine < outer.EndLine || inner.EndLine == outer.EndLine && inner.EndColumn <= outer.EndColumn
	return after && before
}

// unread is row EF-19: one diagnostic per file and library whose
// registrations no record of the pass holds. A registration is held when a
// record of its transport is written at it, inside it, or was made from it
// (Hold). When a language has neither a record nor a registration of a
// transport but makes a program or server of a read library, the files
// that make one are named.
func (s registrationSet) unread(nodes []contract.Node, held map[string]bool) []contract.Diagnostic {
	kind := map[string]string{regCommand: KindCommand, regTool: KindTool}
	at := map[string][]contract.Span{}
	any := map[string]bool{}
	for _, n := range nodes {
		any[n.Kind] = true
		if n.Span != nil {
			k := n.Kind + "\x00" + n.File
			at[k] = append(at[k], *n.Span)
		}
	}
	type group struct {
		file, transport, library string
		uncounted                bool
	}
	count, why := map[group]int{}, map[group]string{}
	seen, found := map[string]bool{}, map[string]bool{}
	for _, r := range s.regs {
		if r.uncounted {
			found[r.transport] = true
			g := group{r.file, r.transport, r.library, true}
			count[g], why[g] = 0, r.why
			continue
		}
		key := holdKey(r.file, r.span) + r.transport
		if seen[key] {
			continue
		}
		seen[key] = true
		found[r.transport] = true
		read := held[holdKey(r.file, r.span)]
		for _, sp := range at[kind[r.transport]+"\x00"+r.file] {
			read = read || spanWithin(sp, r.span)
		}
		if read {
			continue
		}
		g := group{r.file, r.transport, r.library, false}
		count[g]++
		if why[g] == "" {
			why[g] = r.why
		}
	}
	var out []contract.Diagnostic
	add := func(file, message string) {
		tag("EF-19")
		out = append(out, contract.Diagnostic{Type: "diagnostic", File: file, Severity: "info", Code: CodeRegistrationsUnread, Message: message})
	}
	for g, n := range count {
		add(g.file, RegistrationsMessage(g.transport, g.library, n, why[g]))
	}
	made := map[string]bool{}
	for _, m := range s.made {
		text := MadeMessage(m.transport, m.library)
		if any[kind[m.transport]] || found[m.transport] || made[m.file+text] {
			continue
		}
		made[m.file+text] = true
		add(m.file, text)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].File < out[j].File || out[i].File == out[j].File && out[i].Message < out[j].Message
	})
	return out
}

// RegistrationsMessage is the text of a file's registrations not read; n
// is 0 when the syntax does not show how many there are.
func RegistrationsMessage(transport, library string, n int, why string) string {
	if n == 0 {
		return fmt.Sprintf("%s registered with %s in this file are not read: %s", strings.ToUpper(transport[:1])+transport[1:], library, why)
	}
	what, are := transport, "are"
	if n == 1 {
		what, are = strings.TrimSuffix(transport, "s"), "is"
	}
	if why == "" {
		owner := "program"
		if transport == regTool {
			owner = "MCP server"
		}
		why = fmt.Sprintf("Graphvein could not read their names or the %s they belong to", owner)
		if n == 1 {
			why = fmt.Sprintf("Graphvein could not read its name or the %s it belongs to", owner)
		}
	}
	return fmt.Sprintf("%d %s registered with %s in this file %s not read: %s", n, what, library, are, why)
}

// MadeMessage is the text of a program or server whose registrations the
// syntax does not show.
func MadeMessage(transport, library string) string {
	if transport == regTool {
		return fmt.Sprintf("An MCP server is made with %s in this file: Graphvein could not read its tools", library)
	}
	return fmt.Sprintf("A command program is made with %s in this file: Graphvein could not read its commands", library)
}

var (
	registrationsText = regexp.MustCompile(`^(?:(\d+) (command|tool)s?|(Command|Tool)s) registered with (.+?) in this file (?:is|are) not read: `)
	madeText          = regexp.MustCompile(`^An? (command program|MCP server) is made with (.+?) in this file: `)
)

// Registrations is what a stored notice of row EF-19 or of a hand-written
// tools handler says: the transport (cli or mcp), the library ("" when the
// notice names none), and the count, 0 when it is not known. Made says that
// only the program or server is known.
type Registrations struct {
	Transport, Library string
	Count              int
	Made               bool
}

// ReadRegistrations reads a notice; ok is false for any other diagnostic.
func ReadRegistrations(code, message string) (r Registrations, ok bool) {
	if code == CodeToolsUnread {
		return Registrations{Transport: "mcp"}, true
	}
	if code != CodeRegistrationsUnread {
		return r, false
	}
	transport := func(tool bool) string {
		if tool {
			return "mcp"
		}
		return "cli"
	}
	if m := registrationsText.FindStringSubmatch(message); m != nil {
		n := 0
		if m[1] != "" {
			var err error
			if n, err = strconv.Atoi(m[1]); err != nil {
				return r, false
			}
		}
		return Registrations{Transport: transport(m[2] == "tool" || m[3] == "Tool"), Library: m[4], Count: n}, true
	}
	if m := madeText.FindStringSubmatch(message); m != nil {
		return Registrations{Transport: transport(m[1] == "MCP server"), Library: m[2], Made: true}, true
	}
	return r, false
}

// Library names as the texts write them.
const (
	libMCPPython     = "the MCP Python SDK"
	libFastMCP       = "fastmcp"
	libMCPTypeScript = "the MCP TypeScript SDK"
	libMCPGo         = "the MCP Go SDK"
	libMark3labs     = "mcp-go"
)

// goRegistrations reads the Go files' registrations: cobra.Command
// literals and AddTool calls of the two MCP libraries.
func goRegistrations(files map[string]facts.Facts) registrationSet {
	var out registrationSet
	for _, file := range facts.Paths(files) {
		g := files[file].Go
		if g == nil || g.Entry == nil || g.Entry.Lite {
			continue
		}
		cobraNames, mcpLib := map[string]bool{}, ""
		for _, imp := range files[file].Imports {
			switch imp.Module {
			case goCobra:
				for name := range imp.Bindings {
					if !imp.ExplicitAlias {
						name = "cobra"
					}
					cobraNames[name] = true
				}
			case goSDK:
				mcpLib = libMCPGo
			case goM3Server, goM3MCP:
				mcpLib = libMark3labs
			}
		}
		if len(cobraNames) == 0 && mcpLib == "" {
			continue
		}
		sites := map[int]bool{}
		var walk func(e *facts.GoExpr)
		walk = func(e *facts.GoExpr) {
			if e == nil {
				return
			}
			if t := e.Type; e.Kind == facts.GoComposite && t != nil && t.Kind == facts.GoSelector && t.Name == "Command" && t.Object != nil && cobraNames[t.Object.Name] &&
				e.Site > 0 && e.Site <= len(g.Entry.Sites) && len(e.Elements) > 0 {
				sites[e.Site-1] = true
			}
			walk(e.Object)
			walk(e.Callee)
			walk(e.Left)
			walk(e.Right)
			for i := range e.Args {
				walk(&e.Args[i])
			}
			for i := range e.Elements {
				walk(&e.Elements[i].Value)
			}
		}
		for _, v := range g.Entry.Vars {
			for i := range v.Values {
				walk(&v.Values[i])
			}
		}
		for i := range g.Entry.Funcs {
			fn := &g.Entry.Funcs[i]
			for _, bd := range fn.Bindings {
				for j := range bd.Values {
					walk(&bd.Values[j])
				}
			}
			for _, st := range fn.Stores {
				walk(&st.Value)
			}
			for _, r := range fn.Returns {
				for j := range r.Values {
					walk(&r.Values[j])
				}
			}
			for _, c := range fn.Calls {
				walk(&c.Call)
				cal := callee(c.Call)
				if mcpLib != "" && cal != nil && cal.Kind == facts.GoSelector && cal.Name == "AddTool" && len(c.Call.Args) >= 2 {
					out.regs = append(out.regs, registration{file: file, transport: regTool, library: mcpLib, span: c.Span})
				}
			}
		}
		for i := range g.Entry.Sites {
			if sites[i] {
				out.regs = append(out.regs, registration{file: file, transport: regCommand, library: "cobra", span: g.Entry.Sites[i].Span})
			}
		}
	}
	return out
}

// rustRegistrations reads the Rust files' registrations: the variants of
// enums that derive clap's Subcommand or Parser, structs that derive Parser,
// `Command::new(..)` of clap's builder, and functions marked #[tool]. A
// struct that is a variant's value or is flattened into another type is no
// command of its own.
func rustRegistrations(files map[string]facts.Facts, resolver *rust.ModuleResolver) registrationSet {
	var out registrationSet
	type parser struct {
		file, name string
		span       contract.Span
	}
	var parsers []parser
	// part maps the name of a type used as a variant's value or flattened
	// to the module names it is written behind ("" for none).
	part := map[string]map[string]bool{}
	use := func(t *facts.RsExpr) {
		for t != nil && (t.Name == "Box" || t.Name == "Option") && len(t.Args) == 1 {
			t = &t.Args[0]
		}
		if t == nil || t.Kind != facts.RsType {
			return
		}
		segments := strings.Split(strings.TrimPrefix(t.Name, "::"), "::")
		name, module := segments[len(segments)-1], ""
		if len(segments) > 1 {
			module = segments[len(segments)-2]
		}
		if part[name] == nil {
			part[name] = map[string]bool{}
		}
		part[name][module] = true
	}
	for _, file := range facts.Paths(files) {
		r := files[file].Rust
		if r == nil || r.Entry == nil || r.Entry.Rejected || r.Entry.Lite {
			continue
		}
		libs := map[string]bool{}
		for _, l := range r.Entry.Libraries {
			libs[l] = true
		}
		// used holds the names the use declarations of each module of the
		// file take from clap ("*" for all of them).
		used := map[string]bool{}
		var uses func(module, prefix string, u facts.RsUseTree)
		uses = func(module, prefix string, u facts.RsUseTree) {
			full := strings.TrimPrefix(prefix+u.Path, "::")
			for _, c := range u.List {
				uses(module, full+"::", c)
			}
			if top, last, ok := strings.Cut(full, "::"); top == "clap" && !u.Group {
				switch {
				case u.Glob:
					used[module+"\x00*"] = true
				case !ok || last != "Parser" && last != "Subcommand":
				case u.Alias != "":
					used[module+"\x00"+u.Alias] = true
				default:
					used[module+"\x00"+last] = true
				}
			}
		}
		for _, it := range r.Entry.Items {
			if it.Use != nil {
				uses(it.Module, "", *it.Use)
			}
		}
		for _, it := range r.Entry.Items {
			clap, tool := false, false
			for _, a := range it.Attrs {
				for _, d := range a.Derives {
					path := strings.TrimPrefix(d, "::")
					clap = clap || path == "clap::Parser" || path == "clap::Subcommand" || used[it.Module+"\x00"+d] || used[it.Module+"\x00*"] && (d == "Parser" || d == "Subcommand")
				}
				tool = tool || it.Kind == facts.RsItemFn && (a.Path == "tool" && libs["rmcp"] || a.Path == "rmcp::tool")
			}
			if tool {
				out.regs = append(out.regs, registration{file: file, transport: regTool, library: "rmcp", span: it.Span.Contract()})
			}
			for _, f := range it.Fields {
				if hasKey(f.Attrs, "flatten") {
					use(f.Type)
				}
			}
			switch {
			case !clap:
			case it.Kind == facts.RsItemEnum:
				for _, v := range it.Variants {
					flat := hasKey(v.Attrs, "flatten")
					if v.Shape == "tuple" && len(v.Fields) == 1 {
						use(v.Fields[0].Type)
					}
					if !flat && !hasKey(v.Attrs, "skip") && !hasKey(v.Attrs, "external_subcommand") {
						out.regs = append(out.regs, registration{file: file, transport: regCommand, library: "clap", span: v.Span.Contract()})
					}
				}
			case it.Kind == facts.RsItemStruct:
				parsers = append(parsers, parser{file, it.Name, it.Span.Contract()})
			}
		}
		if !libs["clap"] && !libs["clap_builder"] || resolver == nil {
			continue
		}
		for _, fn := range r.Entry.Funcs {
			for _, c := range fn.Calls {
				if c.Call.Kind != facts.RsCall || len(c.Call.Args) != 1 {
					continue
				}
				owner, method, ok := rsSplitLast(rsCalleePath(c.Call))
				if !ok || method != "new" {
					continue
				}
				crate, name, ok := resolver.EntryExternal(file, c.Span.Contract(), owner)
				if ok && (crate == "clap" || crate == "clap_builder") && (name == "Command" || name == "builder::Command") {
					out.regs = append(out.regs, registration{file: file, transport: regCommand, library: "clap", span: c.Span.Contract()})
				}
			}
		}
	}
	for _, p := range parsers {
		if modules := part[p.name]; modules != nil {
			stem := strings.TrimSuffix(path.Base(p.file), ".rs")
			if modules[""] || modules[stem] || modules[path.Base(path.Dir(p.file))] {
				continue
			}
		}
		out.regs = append(out.regs, registration{file: p.file, transport: regCommand, library: "clap", span: p.span})
	}
	return out
}

// tsStatedType reads the type written after a parameter's name.
var tsStatedType = regexp.MustCompile(`^[\w$]+\s*\??\s*:\s*([A-Za-z_$][\w$]*)`)

// tsRegistrations reads the TypeScript and JavaScript files'
// registrations: `.command(...)` on a value of commander or yargs,
// `new Command(name)` and `createCommand(name)` of commander, `.registerTool(...)`
// and `.tool(...)` on a server of the MCP SDK; and, without a count, yargs'
// `.commandDir(...)` and a hand-written tools handler of the SDK (a file in
// read already has its notice). A value is the library's when its name is
// bound to one of its exports or constructors (imported or required), or to
// the result of a call on such a value; a parameter counts when its stated
// type is a name the file takes from the library, or, without a stated type,
// like a member of `this`, in a file that imports the library.
func tsRegistrations(files map[string]facts.Facts, sources map[string][]byte, read map[string]bool) registrationSet {
	var out registrationSet
	library := func(source string) string {
		switch facts.TSEntryLibrary(source) {
		case "commander", "@commander-js/extra-typings":
			return "commander"
		case "yargs":
			return "yargs"
		case "@modelcontextprotocol/sdk", "@modelcontextprotocol/server":
			return libMCPTypeScript
		}
		return ""
	}
	for _, file := range facts.Paths(files) {
		t := files[file].TypeScript
		if t == nil || t.Entry == nil || !t.EntryValid() || t.Entry.Rejected || tsDeclarationFile(file) {
			continue
		}
		// names maps a local name to its library, exported to the name the
		// library exports it under; other libraries' names are absent.
		names, exported, imported := map[string]string{}, map[string]string{}, map[string]bool{}
		for _, m := range t.Entry.Modules {
			lib := library(m.Source)
			if lib == "" {
				continue
			}
			if m.Kind == facts.TSModRequire {
				imported[lib] = true
			}
			for _, n := range m.Names {
				if n.Local != "" {
					exported[n.Local] = n.Name
				}
				if lib == libMCPTypeScript && n.Name != "McpServer" && n.Name != "Server" {
					continue
				}
				imported[lib] = true
				if n.Local != "" {
					names[n.Local] = lib
				}
			}
			if m.Namespace != "" {
				imported[lib] = true
				names[m.Namespace] = lib
			}
		}
		if len(imported) == 0 {
			continue
		}
		e := t.Entry
		type key struct {
			rec  int
			name string
		}
		// params holds each parameter's stated type, "" for none.
		params := map[key]string{}
		values := map[key]*facts.TSExpr{}
		for i := range e.Funcs {
			for _, p := range e.Funcs[i].Params {
				stated := ""
				if m := tsStatedType.FindSubmatch(sourceAt(sources[file], p.Span)); m != nil {
					stated = string(m[1])
				}
				for _, n := range p.Names {
					params[key{i, n}] = stated
				}
			}
			for j := range e.Funcs[i].Bindings {
				bd := &e.Funcs[i].Bindings[j]
				if bd.Value == nil {
					continue
				}
				if len(bd.Names) == 1 {
					values[key{i, bd.Names[0]}] = bd.Value
				}
				// const { Command } = require("commander")
				if lib := requiredLibrary(bd.Value, e.Funcs[i].Calls, library); lib != "" && bd.Pattern != nil {
					for _, n := range bd.Names {
						names[n], exported[n] = lib, n
					}
					if len(bd.Names) == 1 {
						delete(values, key{i, bd.Names[0]})
					}
				}
			}
		}
		// root names the library of an expression's value: param reports a
		// value only the file's import says is one.
		var root func(rec int, x *facts.TSExpr, depth int) (lib string, param bool)
		root = func(rec int, x *facts.TSExpr, depth int) (string, bool) {
			for x != nil && depth < 40 {
				depth++
				if lib := requiredLibrary(x, e.Funcs[rec].Calls, library); lib != "" {
					return lib, false
				}
				switch x.Kind {
				case facts.TSRef:
					if x.Ref < 1 || x.Ref > len(e.Funcs[rec].Calls) {
						return "", false
					}
					x = &e.Funcs[rec].Calls[x.Ref-1].Call
				case facts.TSCall, facts.TSNew, facts.TSMember, facts.TSAwait:
					x = x.Object
				case facts.TSThis:
					return "", true
				case facts.TSIdent:
					for r := rec; ; {
						if v := values[key{r, x.Name}]; v != nil {
							return root(r, v, depth)
						}
						if stated, ok := params[key{r, x.Name}]; ok {
							if stated != "" {
								return names[stated], false
							}
							return "", true
						}
						if p := e.Funcs[r].Parent - 1; r > 0 && p >= 0 && p < r {
							r = p
							continue
						}
						break
					}
					return names[x.Name], false
				default:
					return "", false
				}
			}
			return "", false
		}
		handler := false
		for i := range e.Funcs {
			for _, c := range e.Funcs[i].Calls {
				x := &c.Call
				span := contract.Span{StartLine: c.Span[0], StartColumn: c.Span[1], EndLine: c.Span[2], EndColumn: c.Span[3]}
				if x.Object == nil {
					continue
				}
				made, member := "", ""
				switch x.Object.Kind {
				case facts.TSIdent:
					if names[x.Object.Name] != "" {
						made = exported[x.Object.Name]
					}
				case facts.TSMember:
					member = x.Object.Name
					if o := x.Object.Object; o != nil && o.Kind == facts.TSIdent && names[o.Name] == "commander" {
						made = member
					}
				}
				switch {
				case x.Kind == facts.TSNew && made == "Command", x.Kind == facts.TSCall && made == "createCommand":
					if len(x.Args) > 0 {
						out.regs = append(out.regs, registration{file: file, transport: regCommand, library: "commander", span: span})
					} else {
						out.made = append(out.made, registration{file: file, transport: regCommand, library: "commander"})
					}
				case x.Kind == facts.TSNew && (made == "McpServer" || made == "Server"):
					out.made = append(out.made, registration{file: file, transport: regTool, library: libMCPTypeScript})
				}
				if x.Kind != facts.TSCall || member == "" || len(x.Args) == 0 {
					continue
				}
				switch member {
				case "command", "commandDir", "registerTool", "tool", "setRequestHandler":
				default:
					continue
				}
				lib, param := root(i, x.Object.Object, 0)
				if param {
					switch {
					case member == "command" && imported["commander"]:
						lib = "commander"
					case (member == "command" || member == "commandDir") && imported["yargs"]:
						lib = "yargs"
					case member != "command" && member != "commandDir" && imported[libMCPTypeScript]:
						lib = libMCPTypeScript
					}
				}
				switch {
				case member == "command" && (lib == "commander" || lib == "yargs"):
					out.regs = append(out.regs, registration{file: file, transport: regCommand, library: lib, span: span})
				case member == "commandDir" && lib == "yargs":
					out.regs = append(out.regs, registration{file: file, transport: regCommand, library: lib, uncounted: true, why: "Graphvein does not read the folder commandDir loads"})
				case (member == "registerTool" || member == "tool") && lib == libMCPTypeScript:
					out.regs = append(out.regs, registration{file: file, transport: regTool, library: lib, span: span})
				case member == "setRequestHandler" && lib == libMCPTypeScript && !read[file] && !handler:
					a := x.Args[0]
					if a.Kind == facts.TSIdent && (strings.HasPrefix(exported[a.Name], "ListTools") || strings.HasPrefix(exported[a.Name], "CallTool")) || a.Kind == facts.TSString && strings.HasPrefix(a.Value, "tools/") {
						handler = true
						out.regs = append(out.regs, registration{file: file, transport: regTool, library: lib, uncounted: true, why: handlerWhy})
					}
				}
			}
		}
	}
	return out
}

// handlerWhy is the reason of a low-level server's tools.
const handlerWhy = "the code that answers with the list of tools is written by hand"

// requiredLibrary is the library `require("name")` loads, also below a call
// of the result (`require("yargs")(argv)`), "" for any other expression.
func requiredLibrary(x *facts.TSExpr, calls []facts.TSEntryCall, library func(string) string) string {
	if x != nil && x.Kind == facts.TSRef && x.Ref >= 1 && x.Ref <= len(calls) {
		x = &calls[x.Ref-1].Call
	}
	if x == nil || x.Kind != facts.TSCall || x.Object == nil || x.Object.Kind != facts.TSIdent || x.Object.Name != "require" || len(x.Args) != 1 || x.Args[0].Kind != facts.TSString {
		return ""
	}
	return library(x.Args[0].Value)
}

// sourceAt is the text of a span (columns in bytes).
func sourceAt(src []byte, s facts.TSSpan) []byte {
	line, start := 1, 0
	for line < s[0] {
		i := bytes.IndexByte(src[start:], '\n')
		if i < 0 {
			return nil
		}
		start += i + 1
		line++
	}
	rest := src[min(start+s[1], len(src)):]
	if s[2] == s[0] && s[3] >= s[1] && s[3]-s[1] <= len(rest) {
		return rest[:s[3]-s[1]]
	}
	if i := bytes.IndexByte(rest, '\n'); i >= 0 {
		return rest[:i]
	}
	return rest
}

// pyRegistrar collects the Python files' registrations: click's and
// typer's decorators and the tool decorators of the two MCP libraries, on
// an imported library name, on a name of the module (or of a repository
// module it is imported from) bound to a group, an app or a server, or on
// a parameter annotated with a server or app class. It keeps names only,
// so the payloads need not stay loaded.
type pyRegistrar struct {
	external func(file, module string) (external bool, repository string)
	names    map[string]map[string]pyRegName
	uses     []pyRegUse
	made     []registration
	// ownClass names the class a file's group decorators pass as cls.
	ownClass map[string]string
}

// pyRegName is what a module-level name is: a library path, an object of
// a library, or a name of another module.
type pyRegName struct {
	path         string // dotted library path
	object       string // pyReg* below
	module, name string // from module import name (module as written)
}

const (
	pyRegClick   = "click"
	pyRegTyper   = "typer"
	pyRegMCP     = "mcp"
	pyRegFastMCP = "fastmcp"
	// Flask's application (its command group is app.cli) and command
	// groups, and the MCP SDK's low-level server.
	pyRegFlask      = "flask"
	pyRegFlaskGroup = "flask-group"
	pyRegLowLevel   = "mcp-lowlevel"
)

// pyRegModule reports a module whose names the registrar follows.
func pyRegModule(module string) bool {
	return facts.PyEntryLibrary(module) != "" || module == "flask" || strings.HasPrefix(module, "flask.")
}

// pyRegUse is a decorator or call whose root name decides what it is.
type pyRegUse struct {
	file, root string
	path       []string
	// object is set when an annotation already decided the root.
	object string
	span   facts.PySpan
	call   bool
}

func (p *pyRegistrar) object(path string) string {
	switch {
	case path == "click.Group" || path == "click.core.Group":
		return pyRegClick
	case path == "typer.Typer" || path == "typer.main.Typer":
		return pyRegTyper
	case pyMCPServers[path] != "":
		return pyRegMCP
	case pyFastMCPServers[path]:
		return pyRegFastMCP
	case path == "flask.Flask" || path == "flask.app.Flask" || path == "flask.Blueprint" || path == "flask.blueprints.Blueprint":
		return pyRegFlask
	case path == "flask.cli.AppGroup" || path == "flask.cli.FlaskGroup":
		return pyRegFlaskGroup
	case path == "mcp.server.Server" || path == "mcp.server.lowlevel.Server" || path == "mcp.server.lowlevel.server.Server":
		return pyRegLowLevel
	}
	return ""
}

// dotted splits a name and its attributes (a.b.c); calls gives the calls
// a reference names. A call's callee is read when callee is set.
func pyDotted(x *facts.PyExpr, calls []facts.PyEntryCall, callee bool) (string, []string) {
	var path []string
	for depth := 0; x != nil && depth < 32; depth++ {
		switch x.Kind {
		case facts.PyRef:
			if x.Ref < 1 || x.Ref > len(calls) {
				return "", nil
			}
			x = &calls[x.Ref-1].Call
		case facts.PyCall:
			if !callee {
				return "", nil
			}
			callee = false
			x = x.Object
		case facts.PyAttr:
			path = append([]string{x.Name}, path...)
			x = x.Object
		case facts.PyIdent:
			return x.Name, path
		default:
			return "", nil
		}
	}
	return "", nil
}

func (p *pyRegistrar) library(names map[string]pyRegName, root string, path []string) string {
	n, ok := names[root]
	if !ok || n.path == "" {
		return ""
	}
	return strings.Join(append([]string{n.path}, path...), ".")
}

// read collects one file.
func (p *pyRegistrar) read(file string, e *facts.PyEntry) {
	if e == nil || e.Rejected || len(e.Funcs) == 0 {
		return
	}
	names := map[string]pyRegName{}
	for _, imp := range e.Imports {
		for _, n := range imp.Names {
			local := n.Local
			if local == "" {
				local = n.Name
			}
			if imp.Module == "" {
				// import a.b (as c)
				if !pyRegModule(n.Name) {
					continue
				}
				if ext, _ := p.external(file, n.Name); !ext {
					continue
				}
				if local == n.Name || strings.HasPrefix(n.Name, local+".") {
					names[local] = pyRegName{path: local}
				} else {
					names[local] = pyRegName{path: n.Name}
				}
				continue
			}
			if imp.Level == 0 && pyRegModule(imp.Module) {
				if ext, _ := p.external(file, imp.Module); ext {
					names[local] = pyRegName{path: imp.Module + "." + n.Name}
					continue
				}
			}
			names[local] = pyRegName{module: imp.Module, name: n.Name}
		}
	}
	p.names[file] = names
	for i := range e.Funcs {
		fn := &e.Funcs[i]
		for _, bd := range fn.Bindings {
			if bd.Kind != facts.PyBindAssign || len(bd.Names) != 1 || bd.Value == nil {
				continue
			}
			root, path := pyDotted(bd.Value, fn.Calls, true)
			if o := p.object(p.library(names, root, path)); o != "" && i == 0 {
				names[bd.Names[0]] = pyRegName{object: o}
			}
		}
		for _, c := range fn.Calls {
			root, path := pyDotted(&c.Call, fn.Calls, true)
			if o := p.object(p.library(names, root, path)); o != "" {
				t, lib := pyRegLibrary(o)
				if o == pyRegFlask || o == pyRegFlaskGroup {
					// An application makes no command by itself.
					continue
				}
				p.made = append(p.made, registration{file: file, transport: t, library: lib})
			}
			if len(path) > 0 && path[len(path)-1] == "add_tool" && len(c.Call.Args) > 0 {
				p.uses = append(p.uses, p.use(file, e, i, root, path, c.Span, true))
			}
		}
		if len(fn.Decorators) == 0 || fn.Kind != facts.PyFuncFunction {
			continue
		}
		parent := 0
		if fn.Parent > 0 && fn.Parent <= len(e.Funcs) {
			parent = fn.Parent - 1
		}
		calls := e.Funcs[parent].Calls
		for j := range fn.Decorators {
			d := &fn.Decorators[j]
			root, path := pyDotted(&d.Expr, calls, true)
			lib := p.library(names, root, path)
			last := ""
			if len(path) > 0 {
				last = path[len(path)-1]
			}
			if !pyClickDecos[lib] && last != "command" && last != "group" && last != "tool" && last != "list_tools" {
				continue
			}
			span := d.Span
			if d.Expr.Kind == facts.PyRef && d.Expr.Ref >= 1 && d.Expr.Ref <= len(calls) {
				c := calls[d.Expr.Ref-1]
				span = c.Span
				for _, a := range c.Call.Args {
					if a.Kind == facts.PyKeyword && a.Name == "cls" {
						if r, ps := pyDotted(a.Object, calls, false); r != "" && p.ownClass[file] == "" {
							p.ownClass[file] = strings.Join(append([]string{r}, ps...), ".")
						}
					}
				}
			}
			p.uses = append(p.uses, p.use(file, e, parent, root, path, span, false))
			if strings.HasSuffix(lib, "group") && pyClickDecos[lib] || last == "group" {
				if parent == 0 && names[fn.Name].object == "" {
					names[fn.Name] = pyRegName{object: pyRegClick}
				}
			}
			break
		}
	}
}

// use makes a use; a root that is a parameter of an enclosing function is
// what its annotation says.
func (p *pyRegistrar) use(file string, e *facts.PyEntry, rec int, root string, path []string, span facts.PySpan, call bool) pyRegUse {
	u := pyRegUse{file: file, root: root, path: path, span: span, call: call}
	for r := rec; r > 0; {
		fn := &e.Funcs[r]
		for _, prm := range fn.Params {
			if prm.Name == root {
				u.root = ""
				if prm.Annotation != nil {
					ar, ap := pyDotted(prm.Annotation, fn.Calls, false)
					u.object = p.object(p.library(p.names[file], ar, ap))
				}
				return u
			}
		}
		for _, bd := range fn.Bindings {
			if len(bd.Names) == 1 && bd.Names[0] == root && bd.Value != nil {
				u.root = ""
				ar, ap := pyDotted(bd.Value, fn.Calls, true)
				u.object = p.object(p.library(p.names[file], ar, ap))
				return u
			}
		}
		if fn.Parent <= 0 || fn.Parent-1 >= r {
			break
		}
		r = fn.Parent - 1
	}
	return u
}

func pyRegLibrary(object string) (transport, library string) {
	switch object {
	case pyRegMCP, pyRegLowLevel:
		return regTool, libMCPPython
	case pyRegFlask, pyRegFlaskGroup:
		return regCommand, "Flask"
	case pyRegFastMCP:
		return regTool, libFastMCP
	case pyRegTyper:
		return regCommand, "typer"
	}
	return regCommand, "click"
}

// resolve follows a name through at most four modules.
func (p *pyRegistrar) resolve(file, name string) pyRegName {
	for i := 0; i < 4; i++ {
		n, ok := p.names[file][name]
		if !ok || n.module == "" {
			return n
		}
		_, next := p.external(file, n.module)
		if next == "" || p.names[next] == nil {
			return pyRegName{}
		}
		file, name = next, n.name
	}
	return pyRegName{}
}

// set decides every collected use. loaded holds the files some program
// ran.
func (p *pyRegistrar) set(loaded map[string]bool) registrationSet {
	out := registrationSet{made: p.made}
	for _, u := range p.uses {
		object, path := u.object, u.path
		lib := ""
		if u.root != "" {
			n := p.resolve(u.file, u.root)
			object = n.object
			if n.path != "" {
				lib = strings.Join(append([]string{n.path}, path...), ".")
			}
		}
		last := ""
		if len(path) > 0 {
			last = path[len(path)-1]
		}
		transport, library := "", ""
		switch {
		case !u.call && pyClickDecos[lib]:
			transport, library = regCommand, "click"
		case !u.call && object == pyRegFlask && len(path) == 2 && path[0] == "cli" && (last == "command" || last == "group"):
			transport, library = pyRegLibrary(object)
		case object == "" || len(path) != 1:
		case !u.call && object == pyRegLowLevel && last == "list_tools":
			out.regs = append(out.regs, registration{file: u.file, transport: regTool, library: libMCPPython, uncounted: true, why: handlerWhy})
			continue
		case !u.call && (object == pyRegClick || object == pyRegFlaskGroup) && (last == "command" || last == "group"), !u.call && object == pyRegTyper && last == "command",
			(object == pyRegMCP || object == pyRegFastMCP) && (last == "tool" && !u.call || last == "add_tool" && u.call):
			transport, library = pyRegLibrary(object)
		}
		if transport == "" {
			continue
		}
		why := ""
		switch {
		case p.ownClass[u.file] != "" && transport == regCommand:
			why = fmt.Sprintf("a command group in it uses a class of its own (%s), which Graphvein does not read", p.ownClass[u.file])
		case !loaded[u.file]:
			why = "Graphvein found no program that loads this file"
		}
		out.regs = append(out.regs, registration{file: u.file, transport: transport, library: library, span: u.span.Contract(), why: why})
	}
	return out
}
