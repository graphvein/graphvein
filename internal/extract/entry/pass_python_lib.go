package entry

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// What the read library members do (the API audit's read rows; claim file
// section "Claim contract"). A library member the rows do not read that
// is handed a library object makes the object unread; one that is not
// changes nothing the rows claim.

// pyLibOf returns the admitted library of a dotted library path.
func pyLibOf(path string) string {
	top, _, _ := strings.Cut(path, ".")
	return top
}

// Library paths of the constructors and decorators the rows read.
var (
	pyClickDecos = map[string]bool{"click.command": true, "click.group": true, "click.decorators.command": true, "click.decorators.group": true}
	// pyClickParams are click's parameter decorators (startup checks,
	// ECK-E3); pyClickPass the decorators that keep the function.
	pyClickParams = map[string]bool{"click.option": true, "click.argument": true, "click.version_option": true, "click.help_option": true,
		"click.confirmation_option": true, "click.password_option": true}
	pyClickPass  = map[string]bool{"click.pass_context": true, "click.pass_obj": true}
	pyMCPServers = map[string]string{
		"mcp.server.fastmcp.FastMCP": "MC", "mcp.server.fastmcp.server.FastMCP": "MC",
		"mcp.server.mcpserver.MCPServer": "MV", "mcp.server.MCPServer": "MV", "mcp.server.mcpserver.server.MCPServer": "MV",
	}
	pyFastMCPServers = map[string]bool{"fastmcp.FastMCP": true, "fastmcp.server.FastMCP": true, "fastmcp.server.server.FastMCP": true}
)

// libCall calls a library module member.
func (r *pyRun) libCall(fr *pyFrame, path string, a *pyArgs, site pySite, cond bool) pyVal {
	lib := pyLibOf(path)
	switch {
	case pyClickDecos[path]:
		kind := "click.command"
		if strings.HasSuffix(path, "group") {
			kind = "click.group"
		}
		return pyVal{k: pvDeco, deco: &pyDeco{kind: kind, args: a, site: site}}
	case pyClickParams[path]:
		return pyVal{k: pvDeco, deco: &pyDeco{kind: "click.param:" + strings.TrimPrefix(path, "click."), args: a, site: site}}
	case pyClickPass[path]:
		return pyVal{k: pvDeco, deco: &pyDeco{kind: "click.pass", args: a, site: site}}
	case path == "typer.Typer" || path == "typer.main.Typer":
		o := r.newObj(pyKTyper, "typer", site, cond)
		r.typerOptions(o, a)
		return pyVal{k: pvObj, obj: o}
	case path == "typer.run" || path == "typer.main.run":
		if len(a.pos) == 1 && len(a.kw) == 0 && a.pos[0].k == pvFunc {
			app := r.newObj(pyKTyper, "typer", site, cond)
			c := r.newObj(pyKTyperC, "typer", site, cond)
			c.fn = a.pos[0]
			c.name = r.funcName(a.pos[0])
			c.nameKnown = c.name != ""
			r.typerChecks(c, a.pos[0])
			app.regs = append(app.regs, &pyReg{child: c, name: c.name, nameKnown: c.nameKnown, site: site, order: r.next()})
			r.rootEvent(app, &pyArgs{kw: map[string]pyVal{}}, site, cond, r.ea5, "")
			app.root.single = c
			return pyVal{}
		}
	case path == "typer.Option" || path == "typer.Argument" || path == "typer.params.Option" || path == "typer.params.Argument":
		return pyVal{k: pvParam, s: strings.TrimPrefix(strings.TrimPrefix(path, "typer.params."), "typer."), args: a}
	case pyMCPServers[path] != "":
		o := r.newObj(pyKMCP, "mcp", site, cond)
		o.name = pyMCPServers[path]
		r.serverOptions(o, a)
		return pyVal{k: pvObj, obj: o}
	case pyFastMCPServers[path]:
		o := r.newObj(pyKFastMCP, "fastmcp", site, cond)
		r.serverOptions(o, a)
		return pyVal{k: pvObj, obj: o}
	case path == "mcp.types.ToolAnnotations" && !a.splat && len(a.pos) == 0:
		return pyVal{k: pvAnnot, attrs: a.kw}
	}
	// A member the rows do not read: an object handed to it is unread; a
	// library's own classes written to (tainted) make every object of it
	// unread.
	for _, v := range a.all() {
		if v.k == pvObj || v.k == pvBound {
			r.opaque(v.obj, "handed to "+path)
		}
	}
	_ = lib
	return pyVal{}
}

// next numbers registrations of a program in evaluation order.
func (r *pyRun) next() int {
	r.order++
	return r.order
}

// newObj makes a library object of the program.
func (r *pyRun) newObj(kind, lib string, site pySite, cond bool) *pyObj {
	o := &pyObj{kind: kind, lib: lib, site: r.siteHash(site), cond: cond, callbacks: map[int]pyVal{}}
	if r.ea5 {
		o.ea5c()
	}
	r.objs = append(r.objs, o)
	return o
}

// ea5c marks an object created after a call the pass cannot follow.
func (o *pyObj) ea5c() { o.createdAfterUnknown = true }

// funcName is the `__name__` of a function value ("" when a decorator
// may have replaced it).
func (r *pyRun) funcName(v pyVal) string {
	if v.k != pvFunc || v.fn != nil && v.fn.wrapped {
		return ""
	}
	f := r.p.file(v.file)
	if f == nil || v.rec <= 0 || v.rec >= len(f.e.Funcs) || f.e.Funcs[v.rec].Kind != facts.PyFuncFunction {
		return ""
	}
	return f.e.Funcs[v.rec].Name
}

// pyTriOf reads a literal flag argument.
func pyTriOf(a *pyArgs, key string) pyTri {
	v, ok := a.kw[key]
	if !ok {
		return pyTri{}
	}
	switch v.k {
	case pvBool:
		return pyTri{set: true, val: v.b}
	case pvStr:
		// A nonempty literal string is true (click's deprecated message).
		return pyTri{set: true, val: v.s != ""}
	case pvNone:
		return pyTri{set: true, val: false}
	}
	return pyTri{unknown: true}
}

// Keywords the rows read, per call; any other keyword is a value the rows
// do not model (or a TypeError the rows do not decide): the object is
// unread.
var (
	pyClickCmdKeys = map[string]bool{"name": true, "help": true, "short_help": true, "epilog": true, "hidden": true, "deprecated": true,
		"no_args_is_help": true, "add_help_option": true, "options_metavar": true, "context_settings": true}
	pyClickGroupKeys = map[string]bool{"invoke_without_command": true, "chain": true, "subcommand_metavar": true}
	pyTyperKeys      = map[string]bool{"name": true, "help": true, "epilog": true, "short_help": true, "hidden": true, "deprecated": true,
		"no_args_is_help": true, "invoke_without_command": true, "add_completion": true, "rich_markup_mode": true, "rich_help_panel": true,
		"pretty_exceptions_enable": true, "pretty_exceptions_show_locals": true, "pretty_exceptions_short": true, "add_help_option": true,
		"options_metavar": true, "callback": true}
	pyTyperCmdKeys = map[string]bool{"name": true, "help": true, "epilog": true, "short_help": true, "hidden": true, "deprecated": true,
		"no_args_is_help": true, "rich_help_panel": true, "add_help_option": true, "options_metavar": true}
	pyMCPToolKeys = map[string]bool{"name": true, "title": true, "description": true, "annotations": true, "structured_output": true,
		"meta": true, "icons": true}
	pyFastToolKeys = map[string]bool{"name": true, "title": true, "description": true, "annotations": true, "tags": true, "meta": true,
		"icons": true}
	pyServerKeys = map[string]bool{"name": true, "instructions": true, "version": true, "website_url": true, "icons": true, "host": true,
		"port": true, "log_level": true, "debug": true, "json_response": true, "stateless_http": true, "mount_path": true, "sse_path": true,
		"message_path": true, "streamable_http_path": true, "dependencies": true}
)

// keysOK reports keyword arguments inside a read set and no splat.
func keysOK(a *pyArgs, sets ...map[string]bool) bool {
	if a.splat {
		return false
	}
	for k := range a.kw {
		ok := false
		for _, s := range sets {
			ok = ok || s[k]
		}
		if !ok {
			return false
		}
	}
	return true
}

// typerOptions reads `typer.Typer(...)` (ETY-K1, ETY-R2, ETY-R5).
func (r *pyRun) typerOptions(o *pyObj, a *pyArgs) {
	if len(a.pos) > 0 || !keysOK(a, pyTyperKeys) {
		r.opaque(o, "a Typer argument the rows do not read")
		return
	}
	if v, ok := a.kw["name"]; ok {
		o.nameGiven = true
		switch v.k {
		case pvStr:
			o.name, o.nameKnown = v.s, true
		case pvNone:
			o.nameNone = true
		default:
			o.nameKnown = false
			o.nameUnknown = true
		}
	}
	if v, ok := a.kw["callback"]; ok {
		o.callbacks[1] = v
	}
	o.hidden, o.deprec, o.invokeWO = pyTriOf(a, "hidden"), pyTriOf(a, "deprecated"), pyTriOf(a, "invoke_without_command")
}

// serverOptions reads a server constructor (EMC-K1, EMF-K1).
func (r *pyRun) serverOptions(o *pyObj, a *pyArgs) {
	if len(a.pos) > 1 || !keysOK(a, pyServerKeys, map[string]bool{"lifespan": true}) {
		r.opaque(o, "a server argument the rows do not read (tools=, middleware=, auth=, ...)")
		return
	}
	if v, ok := a.kw["lifespan"]; ok && v.k != pvNone {
		// EMC-K1, EMF-K1: a repository lifespan function runs while the
		// server starts; it is read as code that runs while serving (the
		// closed world), and a use of the server it is handed may change
		// the tools at run time.
		if v.k != pvFunc || v.replaced() {
			r.opaque(o, "a lifespan the rows do not read")
			return
		}
		o.lifespan = v
		if f := r.p.file(v.file); f != nil && v.rec > 0 && v.rec < len(f.e.Funcs) {
			rec := f.e.Funcs[v.rec]
			if len(rec.Params) == 0 {
				r.opaque(o, "a lifespan without the server parameter")
				return
			}
			server := rec.Params[0].Name
			for i, x := range f.e.Funcs {
				if !f.inRecord(i, v.rec) {
					continue
				}
				for _, u := range x.Uses {
					if u.Name == server && u.Ctx != facts.PyCtxTarget {
						o.runtime = true
					}
				}
			}
		}
	}
}

// method calls a member of a library object.
func (r *pyRun) method(fr *pyFrame, o *pyObj, m string, a *pyArgs, site pySite, cond bool) pyVal {
	switch o.kind {
	case pyKClick:
		switch m {
		case "command", "group":
			if !o.group {
				r.crash(cond)
				return pyVal{}
			}
			return pyVal{k: pvDeco, deco: &pyDeco{kind: "grp." + m, obj: o, args: a, site: site}}
		case "add_command":
			if !o.group {
				r.crash(cond)
				return pyVal{}
			}
			r.addCommand(o, a, site, cond)
			return pyVal{k: pvNone}
		case "main":
			if _, ok := a.kw["standalone_mode"]; ok {
				r.rootEvent(o, &pyArgs{kw: map[string]pyVal{"args": {}}}, site, cond, r.ea5, "")
				return pyVal{}
			}
			r.rootEvent(o, a, site, cond, r.ea5, "")
			return pyVal{}
		}
	case pyKTyper:
		switch m {
		case "command":
			return pyVal{k: pvDeco, deco: &pyDeco{kind: "typer.command", obj: o, args: a, site: site}}
		case "callback":
			return pyVal{k: pvDeco, deco: &pyDeco{kind: "typer.callback", obj: o, args: a, site: site}}
		case "add_typer":
			r.addTyper(o, a, site, cond)
			return pyVal{k: pvNone}
		}
	case pyKMCP, pyKFastMCP:
		switch m {
		case "tool":
			if o.kind == pyKFastMCP && len(a.pos) == 1 && a.pos[0].k == pvFunc {
				// `mcp.tool(fn, name=...)` registers fn now.
				d := &pyDeco{kind: "fastmcp.tool", obj: o, args: &pyArgs{kw: a.kw, kwX: a.kwX, order: a.order}, site: site}
				return r.applyDeco(fr, d, a.pos[0], cond, site)
			}
			kind := "mcp.tool"
			if o.kind == pyKFastMCP {
				kind = "fastmcp.tool"
			}
			return pyVal{k: pvDeco, deco: &pyDeco{kind: kind, obj: o, args: a, site: site}}
		case "add_tool":
			if o.kind == pyKMCP && len(a.pos) >= 1 && a.pos[0].k == pvFunc {
				d := &pyDeco{kind: "mcp.tool", obj: o, args: &pyArgs{pos: a.pos[1:], kw: a.kw, kwX: a.kwX, order: a.order}, site: site}
				r.applyDeco(fr, d, a.pos[0], cond, site)
				return pyVal{k: pvNone}
			}
		case "resource", "prompt", "custom_route", "completion":
			// Resources, prompts and routes: no tool (API audit no-effect).
			return pyVal{k: pvDeco, deco: &pyDeco{kind: "noop", obj: o, args: a, site: site}}
		case "run":
			r.rootEvent(o, a, site, cond, r.ea5, "")
			return pyVal{}
		}
	}
	if o.kind == pyKClick && o.group && m == "result_callback" {
		// A decorator returning the function: the callback runs after the
		// command (API audit no-effect).
		return pyVal{k: pvDeco, deco: &pyDeco{kind: "noop", obj: o, args: a, site: site}}
	}
	if rows, ok := pyNoEffect(o, m); ok {
		// A method the API audit classes no-effect (its rows' source
		// lines): it registers, renames and removes nothing. Its arguments
		// are not checked, so the call may raise: what follows is
		// conditional. The rows must cover the program's line (emit).
		o.noEffect = append(o.noEffect, rows)
		r.maybe = true
		for _, v := range a.all() {
			if v.k == pvObj || v.k == pvBound {
				r.opaque(v.obj, "handed to "+m)
			}
		}
		return pyVal{}
	}
	r.opaque(o, "a member the rows do not read: "+m)
	for _, v := range a.all() {
		if v.k == pvObj || v.k == pvBound {
			r.opaque(v.obj, "handed to "+m)
		}
	}
	return pyVal{}
}

// crash records a call that raises at import (an AttributeError or
// TypeError the rows decide): the program ends there.
func (r *pyRun) crash(cond bool) {
	if cond {
		r.maybe = true
	} else {
		r.crashed = true
	}
}

// callObj calls a library object: the parse of a click command or a typer
// app (ECK-K2, ETY-K2).
func (r *pyRun) callObj(o *pyObj, a *pyArgs, site pySite, cond bool) pyVal {
	if o.kind == pyKClick || o.kind == pyKTyper {
		r.rootEvent(o, a, site, cond, r.ea5, "")
		return pyVal{}
	}
	r.opaque(o, "called")
	return pyVal{}
}

// rootEvent records the program's parse of o (or a server's run): the
// first one counts; a parse that certainly runs ends the program (click
// and typer exit through SystemExit; a server serves until it stops).
func (r *pyRun) rootEvent(o *pyObj, a *pyArgs, site pySite, cond, ea5 bool, program string) {
	if o.root != nil || r.ended {
		return
	}
	bad := a.splat || len(a.pos) > 0
	for k, v := range a.kw {
		switch {
		case k == "prog_name" && v.k == pvStr:
		case k == "transport" || k == "show_banner" || k == "host" || k == "port" || k == "log_level":
			if o.kind != pyKMCP && o.kind != pyKFastMCP {
				bad = true
			}
		default:
			bad = true
		}
	}
	if o.kind == pyKMCP || o.kind == pyKFastMCP {
		bad = bad && len(a.pos) > 1
	}
	o.root = &pyRoot{cond: cond, ea5c: ea5, argsBad: bad || r.argv, site: r.siteHash(site), program: program}
	if cond {
		r.maybe = true
	} else {
		r.ended = true
	}
}

// addCommand reads `grp.add_command(cmd, name)` (ECK-C2).
func (r *pyRun) addCommand(g *pyObj, a *pyArgs, site pySite, cond bool) {
	if len(a.pos) < 1 || len(a.pos) > 2 || a.splat || !keysOK(a, map[string]bool{"name": true, "cmd": true}) {
		r.opaque(g, "add_command arguments the rows do not read")
		return
	}
	child := a.pos[0]
	if child.k != pvObj || child.obj.kind != pyKClick {
		r.opaque(g, "add_command of a value that is no proven command")
		return
	}
	reg := &pyReg{child: child.obj, cond: cond, ea5c: r.ea5, site: r.siteHash(site), order: r.next(), platform: r.platform}
	nameV, given := a.kw["name"]
	if len(a.pos) == 2 {
		nameV, given = a.pos[1], true
	}
	switch {
	case !given || nameV.k == pvNone || nameV.k == pvStr && nameV.s == "":
		// `commands[name or cmd.name]`: the child's own name.
		reg.name, reg.nameKnown = "", true
		reg.own = true
	case nameV.k == pvStr:
		reg.name, reg.nameKnown = nameV.s, true
	default:
		reg.nameKnown = false
	}
	g.regs = append(g.regs, reg)
}

// addTyper reads `app.add_typer(sub, name=..., callback=...)` (ETY-R3).
func (r *pyRun) addTyper(app *pyObj, a *pyArgs, site pySite, cond bool) {
	if len(a.pos) != 1 || !keysOK(a, pyTyperKeys) {
		r.opaque(app, "add_typer arguments the rows do not read")
		return
	}
	sub := a.pos[0]
	if sub.k != pvObj || sub.obj.kind != pyKTyper {
		r.opaque(app, "add_typer of a value that is no proven app")
		return
	}
	reg := &pyReg{child: sub.obj, cond: cond, ea5c: r.ea5, site: r.siteHash(site), typer: true, order: r.next(), platform: r.platform}
	if v, ok := a.kw["name"]; ok {
		// A name given as None counts as given: no name (ETY-R3).
		reg.nameGiven = true
		switch v.k {
		case pvStr:
			reg.name, reg.nameKnown = v.s, true
		case pvNone:
			reg.nameNone = true
		}
	}
	reg.addArgs = a
	app.regs = append(app.regs, reg)
}

// decorate applies a definition's decorators bottom-up (PYG-262).
func (r *pyRun) decorate(fr *pyFrame, decos []facts.PyEntryDecorator, v pyVal, cond bool) pyVal {
	for i := len(decos) - 1; i >= 0; i-- {
		d := decos[i]
		dv := r.eval(fr, &d.Expr)
		r.consumeIn(fr, d.Span, "")
		site := pySite{f: fr.f, span: d.Span}
		if d.Expr.Kind == facts.PyRef {
			rec := fr.f.e.Funcs[fr.rec]
			if c := d.Expr.Ref - 1; c >= 0 && c < len(rec.Calls) {
				site = pySite{f: fr.f, span: rec.Calls[c].Span, hash: rec.Calls[c].Hash}
			}
		}
		v = r.applyDecorator(fr, dv, v, cond, site)
	}
	return v
}

// applyDecorator applies one evaluated decorator.
func (r *pyRun) applyDecorator(fr *pyFrame, d, v pyVal, cond bool, site pySite) pyVal {
	switch d.k {
	case pvDeco:
		return r.applyDeco(fr, d.deco, v, cond, site)
	case pvLib:
		switch {
		case pyClickDecos[d.s]:
			kind := "click.command"
			if strings.HasSuffix(d.s, "group") {
				kind = "click.group"
			}
			return r.applyDeco(fr, &pyDeco{kind: kind, args: &pyArgs{kw: map[string]pyVal{}}, site: site}, v, cond, site)
		case pyClickPass[d.s]:
			return v
		}
	case pvStd:
		if (d.s == "contextlib.asynccontextmanager" || d.s == "contextlib.contextmanager") && v.k == pvFunc {
			// The runtime audit's `held` class: the function runs when the
			// context is entered; name and identity kept (functools.wraps).
			return v
		}
	case pvBound:
		o := d.obj
		switch {
		case o.kind == pyKClick && (d.s == "command" || d.s == "group") && o.group:
			return r.applyDeco(fr, &pyDeco{kind: "grp." + d.s, obj: o, args: &pyArgs{kw: map[string]pyVal{}}, site: site}, v, cond, site)
		case o.kind == pyKFastMCP && d.s == "tool":
			return r.applyDeco(fr, &pyDeco{kind: "fastmcp.tool", obj: o, args: &pyArgs{kw: map[string]pyVal{}}, site: site}, v, cond, site)
		case o.kind == pyKFastMCP && (d.s == "prompt" || d.s == "resource"):
			return v
		case o.kind == pyKMCP && d.s == "tool":
			// A bare `@mcp.tool` raises TypeError at import (MC-L*).
			r.crash(cond)
			return pyVal{}
		}
		r.opaque(o, "a decorator the rows do not read: "+d.s)
		return pyVal{}
	}
	// A decorator outside the read list receives the value and may replace
	// it.
	if v.toolOf != nil {
		r.opaque(v.toolOf, "the value its tool decorator returned is used")
	}
	switch v.k {
	case pvObj:
		r.opaque(v.obj, "a decorator above its registration")
		return pyVal{}
	case pvFunc:
		if info := r.wrapsDecorator(d, v); info != nil {
			// The inlined-helper row (EPY-W1): name, parameters and
			// identity kept; the wrapper runs the function.
			w := v
			w.fn = info
			if pyTrace != nil {
				pyTrace(fmt.Sprintf("  wraps %s %s around %s (%s)", info.through, r.funcName(d), r.funcName(v), info.runs))
			}
			return w
		}
		w := v
		w.fn = &pyFnInfo{wrapped: true}
		if v.fn != nil {
			w.fn.checkUnknown = v.fn.checkUnknown
		}
		return w
	}
	return pyVal{}
}

// applyDeco applies a library decorator to the value below it.
func (r *pyRun) applyDeco(fr *pyFrame, d *pyDeco, v pyVal, cond bool, site pySite) pyVal {
	switch {
	case d.kind == "click.command" || d.kind == "click.group" || d.kind == "grp.command" || d.kind == "grp.group":
		if v.k != pvFunc {
			if v.k == pvObj {
				// A decorator on a function that is already a command:
				// click raises (ECK-E1), conservatively a crash.
				r.crash(cond)
			}
			return pyVal{}
		}
		o := r.newObj(pyKClick, "click", d.site, cond)
		o.group = strings.HasSuffix(d.kind, "group")
		o.fn = v
		o.fnName = r.funcName(v)
		r.clickOptions(o, d.args)
		if v.fn != nil && v.fn.checkUnknown {
			o.checkUnk = true
		}
		if d.obj != nil {
			reg := &pyReg{child: o, cond: cond, ea5c: r.ea5, site: r.siteHash(d.site), order: r.next(), own: true, nameKnown: true,
				platform: r.platform}
			d.obj.regs = append(d.obj.regs, reg)
		}
		return pyVal{k: pvObj, obj: o}
	case strings.HasPrefix(d.kind, "click.param:"):
		ok := pyClickParamOK(strings.TrimPrefix(d.kind, "click.param:"), d.args, r, fr)
		switch v.k {
		case pvFunc:
			w := v
			w.fn = &pyFnInfo{}
			if v.fn != nil {
				*w.fn = *v.fn
			}
			w.fn.checkUnknown = w.fn.checkUnknown || !ok
			r.checkUnk = r.checkUnk || !ok
			return w
		case pvObj:
			if v.obj.kind == pyKClick {
				v.obj.checkUnk = v.obj.checkUnk || !ok
				r.checkUnk = r.checkUnk || !ok
				return v
			}
		}
		return pyVal{}
	case d.kind == "click.pass":
		return v
	case d.kind == "typer.command":
		if v.k != pvFunc || len(d.args.pos) > 1 || !keysOK(d.args, pyTyperCmdKeys) {
			r.opaque(d.obj, "a typer command the rows do not read")
			return v
		}
		c := r.newObj(pyKTyperC, "typer", d.site, cond)
		c.fn = v
		nameV, given := d.args.kw["name"]
		if len(d.args.pos) == 1 {
			if given {
				r.crash(cond)
				return v
			}
			nameV, given = d.args.pos[0], true
		}
		switch {
		case !given || nameV.k == pvNone || nameV.k == pvStr && nameV.s == "":
			c.name = pyTyperName(r.funcName(v))
			c.nameKnown = c.name != ""
		case nameV.k == pvStr:
			c.name, c.nameKnown = nameV.s, true
		}
		c.hidden, c.deprec = pyTriOf(d.args, "hidden"), pyTriOf(d.args, "deprecated")
		r.typerChecks(c, v)
		d.obj.regs = append(d.obj.regs, &pyReg{child: c, name: c.name, nameKnown: c.nameKnown, cond: cond, ea5c: r.ea5, site: r.siteHash(d.site),
			order: r.next(), platform: r.platform, branch: r.branch})
		return v
	case d.kind == "typer.callback":
		if v.k != pvFunc || len(d.args.pos) > 0 || !keysOK(d.args, pyTyperKeys) {
			r.opaque(d.obj, "a typer callback the rows do not read")
			return v
		}
		if _, ok := d.args.kw["name"]; ok {
			r.opaque(d.obj, "callback(name=) differs by line")
			return v
		}
		if cond {
			r.opaque(d.obj, "a conditional callback")
		}
		d.obj.callbacks[2] = v
		d.obj.cbHidden, d.obj.cbDeprec, d.obj.cbInvoke = pyTriOf(d.args, "hidden"), pyTriOf(d.args, "deprecated"), pyTriOf(d.args, "invoke_without_command")
		d.obj.cbSet = true
		probe := r.newObj(pyKTyperC, "typer", d.site, cond)
		r.typerChecks(probe, v)
		d.obj.checkUnk = d.obj.checkUnk || probe.checkUnk
		r.dropObj(probe)
		return v
	case d.kind == "mcp.tool" || d.kind == "fastmcp.tool":
		keys := pyMCPToolKeys
		if d.kind == "fastmcp.tool" {
			keys = pyFastToolKeys
		}
		if v.k != pvFunc || len(d.args.pos) > 1 || !keysOK(d.args, keys) {
			r.opaque(d.obj, "a tool registration the rows do not read")
			return v
		}
		t := &pyToolReg{fn: v, cond: cond, ea5c: r.ea5, site: r.siteHash(d.site), order: r.next(), platform: r.platform}
		nameV, given := d.args.kw["name"]
		if len(d.args.pos) == 1 {
			if _, twice := d.args.kw["name"]; twice {
				r.crash(cond)
				return v
			}
			nameV, given = d.args.pos[0], true
		}
		switch {
		case !given || nameV.k == pvNone:
			t.name = r.funcName(v)
			t.nameKnown = t.name != ""
		case nameV.k == pvStr && nameV.s != "":
			t.name, t.nameKnown = nameV.s, true
		}
		if tv, ok := d.args.kw["title"]; ok {
			if tv.k == pvStr {
				t.title = tv.s
			} else if tv.k != pvNone {
				t.titleUnknown = true
			}
		}
		if av, ok := d.args.kw["annotations"]; ok {
			switch av.k {
			case pvAnnot:
				t.readOnly, t.destructive = pyAnnotBool(av, "readOnlyHint"), pyAnnotBool(av, "destructiveHint")
				if tv, ok := av.attrs["title"]; ok && t.title == "" && !t.titleUnknown {
					if tv.k == pvStr {
						t.annotTitle = tv.s
					}
				}
			case pvNone:
			default:
				t.annotUnknown = true
			}
		}
		switch r.toolSignature(v, d.kind == "fastmcp.tool") {
		case pyCheckFails:
			r.crash(cond)
			return v
		case pyCheckUnknown:
			t.checkUnk = true
			r.checkUnk = true
		}
		d.obj.tools = append(d.obj.tools, t)
		if d.kind == "fastmcp.tool" && v.k == pvFunc {
			t.fnName = r.funcName(v)
			w := v
			w.toolOf = d.obj
			return w
		}
		return v
	case d.kind == "noop":
		return v
	}
	return pyVal{}
}

// dropObj removes a helper object from the program's list.
func (r *pyRun) dropObj(o *pyObj) {
	for i, x := range r.objs {
		if x == o {
			r.objs = append(r.objs[:i], r.objs[i+1:]...)
			return
		}
	}
}

func pyAnnotBool(v pyVal, key string) *bool {
	x, ok := v.attrs[key]
	if !ok || x.k != pvBool {
		return nil
	}
	b := x.b
	return &b
}

// clickOptions reads a click command or group decorator's arguments
// (ECK-K1, ECK-R1).
func (r *pyRun) clickOptions(o *pyObj, a *pyArgs) {
	sets := []map[string]bool{pyClickCmdKeys}
	if o.group {
		sets = append(sets, pyClickGroupKeys)
	}
	if len(a.pos) > 1 || !keysOK(a, sets...) {
		r.opaque(o, "a command argument the rows do not read (cls=, a callback, a keyword it does not take)")
		return
	}
	if cs, ok := a.kw["context_settings"]; ok && cs.k != pvNone && !(cs.k == pvAnnot && pyContextSettingsOK(cs)) {
		r.opaque(o, "context_settings the rows do not read")
	}
	if ch, ok := a.kw["chain"]; ok && !(ch.k == pvBool && !ch.b) {
		r.opaque(o, "a chain group")
	}
	nameV, given := a.kw["name"]
	if len(a.pos) == 1 {
		if given {
			// The name given twice: a TypeError at import (ECK-E1).
			r.crash(o.cond)
			return
		}
		nameV, given = a.pos[0], true
	}
	switch {
	case !given || nameV.k == pvNone:
		o.nameLit = pyNameDerived
	case nameV.k == pvStr && nameV.s == "":
		o.nameLit = pyNameEmpty
	case nameV.k == pvStr:
		o.nameLit, o.name, o.nameKnown = pyNameLiteral, nameV.s, true
	default:
		o.nameLit = pyNameUnknown
	}
	o.hidden, o.deprec, o.invokeWO = pyTriOf(a, "hidden"), pyTriOf(a, "deprecated"), pyTriOf(a, "invoke_without_command")
}

// pyContextSettingsOK reads context_settings keys that change no name,
// tree or dispatch (help options, terminal width, show_default ...).
func pyContextSettingsOK(v pyVal) bool {
	for k := range v.attrs {
		switch k {
		case "help_option_names", "max_content_width", "terminal_width", "show_default", "auto_envvar_prefix", "allow_extra_args",
			"ignore_unknown_options", "allow_interspersed_args":
		default:
			return false
		}
	}
	return true
}

// Name sources of a click command (ECK-K1).
const (
	pyNameDerived = iota + 1
	pyNameEmpty
	pyNameLiteral
	pyNameUnknown
)

// clickName is a click command's name at a line (CK-L1..CK-L5): a literal,
// else the function name lower-cased with `_` -> `-` and, from 8.2, one
// trailing `-command`, `-cmd`, `-group`, `-grp` removed; an empty literal
// is the derived name before 8.2 and empty from 8.2.
func pyClickName(o *pyObj, line string) (string, bool) {
	modern := line != "CK-L1" && line != "CK-L2"
	switch o.nameLit {
	case pyNameLiteral:
		return o.name, true
	case pyNameEmpty:
		if modern {
			return "", false
		}
	case pyNameUnknown:
		return "", false
	}
	if o.fnName == "" {
		return "", false
	}
	n := strings.ReplaceAll(strings.ToLower(o.fnName), "_", "-")
	if modern {
		if left, suffix, ok := pyCutLast(n, "-"); ok {
			switch suffix {
			case "command", "cmd", "group", "grp":
				n = left
			}
		}
	}
	return n, n != ""
}

func pyCutLast(s, sep string) (string, string, bool) {
	i := strings.LastIndex(s, sep)
	if i < 0 {
		return s, "", false
	}
	return s[:i], s[i+len(sep):], true
}

// pyTyperName is typer's command name for a function name.
func pyTyperName(fn string) string {
	return strings.ReplaceAll(strings.ToLower(fn), "_", "-")
}

// The accepted shapes of the startup checks (claim file section
// "Accepted shapes"): a closed list of forms whose checks pass at every
// admitted line; any other form leaves the check undecided (EA-3).

// pyClickParamOK reads a click parameter decorator (ECK-E3).
func pyClickParamOK(kind string, a *pyArgs, r *pyRun, fr *pyFrame) bool {
	if a.splat {
		return false
	}
	switch kind {
	case "help_option", "version_option", "confirmation_option", "password_option":
		for _, v := range a.all() {
			if v.k != pvStr && v.k != pvBool && v.k != pvNone {
				return false
			}
		}
		return kind != "version_option" || len(a.pos) > 0 || a.kw["version"].k == pvStr || a.kw["package_name"].k == pvStr
	case "option", "argument":
	default:
		return false
	}
	flag, secondary := false, false
	for _, d := range a.pos {
		if d.k != pvStr || d.s == "" {
			return false
		}
		if strings.HasPrefix(d.s, "-") {
			flag = true
			if !pyOptionDecl(d.s, kind == "option") {
				return false
			}
			secondary = secondary || strings.Contains(d.s, "/")
		} else if !pyIdentLike(d.s) {
			return false
		}
	}
	if kind == "option" && !flag || kind == "argument" && (len(a.pos) != 1 || flag) {
		return false
	}
	allowed := map[string]bool{"help": true, "default": true, "required": true, "show_default": true, "envvar": true, "metavar": true,
		"hidden": true, "is_flag": true, "type": true}
	if kind == "argument" {
		allowed = map[string]bool{"required": true, "default": true, "type": true, "metavar": true, "envvar": true}
	}
	isFlag := false
	for k, v := range a.kw {
		if !allowed[k] {
			return false
		}
		switch k {
		case "type":
			x := a.kwX[k]
			if x.Kind != facts.PyIdent || !pyBuiltinType(x.Name) || r.lookup(fr, x.Name).k != pvStd {
				return false
			}
		case "default":
			if v.k != pvStr && v.k != pvNum && v.k != pvBool && v.k != pvNone {
				return false
			}
		case "is_flag":
			if v.k != pvBool {
				return false
			}
			isFlag = v.b
		case "help", "envvar", "metavar":
			if v.k != pvStr {
				return false
			}
		default:
			if v.k != pvBool {
				return false
			}
		}
	}
	if secondary {
		r.p.b.Tag("EPY-P4")
		// `--x/--no-x` (EPY-P4): a boolean flag; is_flag absent or true,
		// no type, a boolean default or none.
		if v, ok := a.kw["is_flag"]; ok && !v.b {
			return false
		}
		isFlag = true
	}
	if isFlag {
		if d, ok := a.kw["default"]; ok && d.k != pvBool {
			return false
		}
		if _, ok := a.kw["type"]; ok {
			return false
		}
	}
	return true
}

func pyIdentLike(s string) bool {
	for i, c := range s {
		if !(c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9') {
			return false
		}
	}
	return s != ""
}

func pyBuiltinType(name string) bool {
	return name == "str" || name == "int" || name == "float" || name == "bool"
}

// typerChecks decides typer's parameter building at get_command for a
// command or callback function (ETY-E2): every parameter in the accepted
// shapes, else undecided (EA-3).
func (r *pyRun) typerChecks(c *pyObj, fn pyVal) {
	if !r.paramsOK(fn, "typer") {
		c.checkUnk = true
		r.checkUnk = true
		if pyTrace != nil {
			pyTrace("  undecided typer check: " + fn.file + " " + r.funcName(fn))
		}
	}
}

// Check verdicts of the accepted shapes.
const (
	pyCheckPasses = iota
	pyCheckFails
	pyCheckUnknown
)

// toolSignature decides the SDKs' schema checks at registration
// (EMC-P3, EMF-P3): a parameter whose name starts with `_` fails in every
// mcp line (InvalidSignature); the accepted shapes pass; anything else is
// undecided.
func (r *pyRun) toolSignature(fn pyVal, fast bool) int {
	if !fast && fn.k == pvFunc && (fn.fn == nil || !fn.fn.wrapped) {
		if f := r.p.file(fn.file); f != nil && fn.rec > 0 && fn.rec < len(f.e.Funcs) {
			for _, prm := range f.e.Funcs[fn.rec].Params {
				if strings.HasPrefix(prm.Name, "_") && prm.Kind != facts.PyParamVarPositional && prm.Kind != facts.PyParamVarKeyword {
					return pyCheckFails
				}
			}
		}
	}
	lib := "mcp"
	if fast {
		lib = "fastmcp"
	}
	if r.paramsOK(fn, lib) {
		return pyCheckPasses
	}
	return pyCheckUnknown
}

// paramsOK checks a function's parameters against the accepted shapes of
// a library.
func (r *pyRun) paramsOK(fn pyVal, lib string) bool {
	if fn.k != pvFunc || fn.fn != nil && fn.fn.wrapped {
		return false
	}
	f := r.p.file(fn.file)
	if f == nil || fn.rec <= 0 || fn.rec >= len(f.e.Funcs) {
		return false
	}
	rec := f.e.Funcs[fn.rec]
	if rec.Kind != facts.PyFuncFunction {
		return false
	}
	m := r.mods[fn.mkey]
	shadowed := func(name string) bool {
		if m == nil {
			return true
		}
		_, ok := m.env[name]
		return ok
	}
	simple := func(x *facts.PyExpr) (string, bool) {
		if x == nil {
			return "", true
		}
		if x.Kind == facts.PyIdent && pyBuiltinType(x.Name) && !shadowed(x.Name) {
			return x.Name, true
		}
		return "", false
	}
	for i, prm := range rec.Params {
		if prm.Kind != facts.PyParamPositional && prm.Kind != facts.PyParamKeywordOnly {
			return false
		}
		if lib != "typer" && (strings.HasPrefix(prm.Name, "_") || i == 0 && (prm.Name == "self" || prm.Name == "cls")) {
			return false
		}
		if lib == "typer" && r.reboundAfter(f, fn.rec, pyAnnotationNames(f, rec, prm.Annotation, nil)) {
			// typer evaluates the annotation when it builds the command
			// (PEP 649/749 under 3.14, typing.get_type_hints under
			// `from __future__ import annotations`), with the module's
			// bindings after the whole module ran: a name the module
			// binds again after the def may change it (review findings
			// PV-A1, PV-A2; grammar row PYG-264).
			r.p.b.Tag("EPY-P1")
			return false
		}
		typ, ok := simple(prm.Annotation)
		annotated, optional := false, false
		if !ok && lib == "typer" && prm.Annotation != nil {
			// Path, an Enum class and Literal[...] (EPY-P1..EPY-P3).
			typ, ok = r.typerType(prm.Annotation, m, shadowed)
		}
		if !ok && lib == "typer" {
			// `T | None`, `None | T` or `Optional[T]` (the optional row of
			// ETY-E2): T an accepted builtin; the default may be None.
			typ, ok = r.typerOptional(prm.Annotation, m, shadowed)
			optional = ok
		}
		if !ok && lib == "typer" {
			// `Annotated[T, typer.Option(...)]` (ETY-E2): T an accepted
			// builtin, the metadata one typer.Option or typer.Argument call
			// of the accepted forms without a default of its own.
			typ, ok = r.typerAnnotated(f, rec, prm.Annotation, m, shadowed)
			annotated = true
		}
		if !ok {
			return false
		}
		if annotated && prm.Default != nil && prm.Default.Kind == facts.PyRef {
			// typer.Option/Argument both in Annotated and as the default
			// (MixedAnnotatedAndDefaultStyleError), or a default the forms
			// do not read.
			return false
		}
		if prm.Default != nil {
			d := prm.Default
			if d.Kind == facts.PyRef && lib == "typer" {
				// `typer.Option(...)` / `typer.Argument(...)` as the
				// default: its default and declarations.
				d, ok = r.typerParamDefault(f, rec, d, m, typ)
				if !ok {
					return false
				}
				if d == nil {
					continue
				}
			}
			if d.Kind == facts.PyNone && optional {
				continue
			}
			if !pyLiteralFits(d, typ, lib) && !(lib == "typer" && r.typerDefaultFits(d, typ, m)) {
				return false
			}
		}
	}
	if rec.ReturnType != nil && lib != "typer" {
		if rt := rec.ReturnType; !(rt.Kind == facts.PyNone || rt.Kind == facts.PyIdent && pyBuiltinType(rt.Name) && !shadowed(rt.Name)) {
			return false
		}
	}
	return true
}

// pyAnnotationNames returns the names an annotation reads: identifiers,
// the bases of attribute chains and subscripts, and the names of the calls
// it holds (recorded in the parent record, where annotations are
// evaluated).
func pyAnnotationNames(f *pyFile, rec facts.PyEntryFunc, x *facts.PyExpr, out []string) []string {
	if x == nil || len(out) > 256 {
		return out
	}
	switch x.Kind {
	case facts.PyIdent:
		return append(out, x.Name)
	case facts.PyRef:
		parent := rec.Parent - 1
		if parent >= 0 && parent < len(f.e.Funcs) && x.Ref >= 1 && x.Ref <= len(f.e.Funcs[parent].Calls) {
			c := f.e.Funcs[parent].Calls[x.Ref-1].Call
			return pyAnnotationNames(f, rec, &c, out)
		}
		return out
	}
	out = pyAnnotationNames(f, rec, x.Object, out)
	out = pyAnnotationNames(f, rec, x.Index, out)
	for i := range x.Args {
		out = pyAnnotationNames(f, rec, &x.Args[i], out)
	}
	return out
}

// reboundAfter reports a name the module binds again after a def (record
// def): a binding of the module body or of the def's enclosing record that
// starts after the def ends (any statement, branch or loop), a `from m
// import *` there, or a `global` declaration of the name in any record of
// the file (a function that may run before the command is built). typer
// reads such a name with the module's final bindings, not the def's.
func (r *pyRun) reboundAfter(f *pyFile, def int, names []string) bool {
	if len(names) == 0 || def <= 0 || def >= len(f.e.Funcs) {
		return false
	}
	end := f.e.Funcs[def].Span
	parent := f.e.Funcs[def].Parent - 1
	for j := range f.e.Funcs {
		rec := &f.e.Funcs[j]
		scope := rec.Kind == facts.PyFuncModule || j == parent
		for _, b := range rec.Bindings {
			hit := false
			for _, n := range b.Names {
				if slices.Contains(names, n) {
					hit = true
				}
			}
			switch {
			case b.Kind == facts.PyBindGlobal && hit:
				return true
			case !scope:
			case b.Kind == facts.PyBindStar || hit:
				if !pyPosLE(b.Span[0], b.Span[1], end[2], end[3]) {
					return true
				}
			}
		}
	}
	return false
}

// pyLiteralFits reports a default literal that fits an accepted
// annotation (none, str, int, float, bool).
func pyLiteralFits(d *facts.PyExpr, typ, lib string) bool {
	switch d.Kind {
	case facts.PyString:
		return typ == "" || typ == "str"
	case facts.PyNumber:
		return typ == "int" && !strings.ContainsAny(d.Value, ".eEjJ") || typ == "float"
	case facts.PyBool:
		return typ == "bool" || typ == "" && lib != "typer"
	}
	return false
}

// typerParamDefault reads a parameter default that calls typer.Option or
// typer.Argument (ETY-E2): string declarations starting with `-` after an
// optional first default (a literal or `...`), keywords `help`,
// `show_default`, `hidden`, `envvar`, `metavar`, `rich_help_panel`,
// `is_eager` with literal values, `callback` naming an exit callback
// (pyExitCallback), or `default=`. It returns the default literal (nil for
// `...` or none) and whether the call is in the accepted shape.
func (r *pyRun) typerParamDefault(f *pyFile, rec facts.PyEntryFunc, d *facts.PyExpr, m *pyMod, typ string) (*facts.PyExpr, bool) {
	call, path, ok := r.typerParamCall(f, rec, d, m)
	if !ok {
		return nil, false
	}
	var def *facts.PyExpr
	for i := range call.Args {
		a := &call.Args[i]
		switch {
		case a.Kind == facts.PyKeyword:
			if a.Name == "default" {
				def = a.Object
			} else if !r.typerParamKeyword(a, m) {
				return nil, false
			}
		case i == 0 && a.Kind != facts.PyString || i == 0 && !strings.HasPrefix(a.Value, "-"):
			def = a
		case a.Kind == facts.PyString && path == "typer.Option" && pyOptionDecl(a.Value, typ == "bool"):
			if strings.Contains(a.Value, "/") {
				r.p.b.Tag("EPY-P4")
			}
		default:
			return nil, false
		}
	}
	if def != nil && def.Kind == facts.PyEllipsis {
		def = nil
	}
	if def != nil && def.Kind != facts.PyString && def.Kind != facts.PyNumber && def.Kind != facts.PyBool && def.Kind != facts.PyNone &&
		!(def.Kind == facts.PyAttr && strings.HasPrefix(typ, "enum:")) {
		return nil, false
	}
	return def, true
}

// pyOptionDecl reports an option declaration of the accepted shapes: it
// starts with `-` and holds no space or `=`; a boolean flag may name its
// off switch after one `/` (`--force/--no-force`, row EPY-P4: click makes
// it a boolean flag with secondary options; a non-boolean option with one
// raises at the parameter's definition).
func pyOptionDecl(d string, boolean bool) bool {
	if !strings.HasPrefix(d, "-") || strings.ContainsAny(d, " =") {
		return false
	}
	on, off, secondary := strings.Cut(d, "/")
	if !secondary {
		return true
	}
	return boolean && on != "-" && strings.HasPrefix(off, "-") && off != "-" && !strings.Contains(off, "/") && on != off
}

// typerOptional reads an optional parameter annotation of typer (ETY-E2):
// `T | None`, `None | T` or `typing.Optional[T]` with T an accepted
// builtin the module does not rebind. It returns T.
func (r *pyRun) typerOptional(x *facts.PyExpr, m *pyMod, shadowed func(string) bool) (string, bool) {
	if x == nil || m == nil {
		return "", false
	}
	builtin := func(t *facts.PyExpr) (string, bool) {
		if t != nil && t.Kind == facts.PyIdent && pyBuiltinType(t.Name) && !shadowed(t.Name) {
			return t.Name, true
		}
		if t != nil {
			return r.typerType(t, m, shadowed)
		}
		return "", false
	}
	switch x.Kind {
	case facts.PyBinary:
		if x.Name != "|" || len(x.Args) != 2 {
			return "", false
		}
		a, b := &x.Args[0], &x.Args[1]
		if a.Kind == facts.PyNone {
			a, b = b, a
		}
		if b.Kind != facts.PyNone {
			return "", false
		}
		return builtin(a)
	case facts.PyIndex:
		var base pyVal
		switch o := x.Object; {
		case o == nil:
		case o.Kind == facts.PyIdent:
			base = m.env[o.Name]
		case o.Kind == facts.PyAttr && o.Object != nil && o.Object.Kind == facts.PyIdent:
			if v := m.env[o.Object.Name]; v.k == pvStd && v.s == "typing" {
				base = pyVal{k: pvStd, s: "typing." + o.Name}
			}
		}
		if base.k != pvStd || base.s != "typing.Optional" {
			return "", false
		}
		return builtin(x.Index)
	}
	return "", false
}

// typerParamCall returns the typer.Option or typer.Argument call a
// reference of a parameter's default or annotation names (a call of the
// record's parent, where defaults and annotations are evaluated).
func (r *pyRun) typerParamCall(f *pyFile, rec facts.PyEntryFunc, d *facts.PyExpr, m *pyMod) (facts.PyExpr, string, bool) {
	parent := rec.Parent - 1
	if d == nil || d.Kind != facts.PyRef || parent < 0 || parent >= len(f.e.Funcs) || m == nil {
		return facts.PyExpr{}, "", false
	}
	calls := f.e.Funcs[parent].Calls
	if d.Ref < 1 || d.Ref > len(calls) {
		return facts.PyExpr{}, "", false
	}
	call := calls[d.Ref-1].Call
	callee := call.Object
	path := ""
	switch {
	case callee != nil && callee.Kind == facts.PyAttr && callee.Object != nil && callee.Object.Kind == facts.PyIdent:
		if v := m.env[callee.Object.Name]; v.k == pvLib && v.s == "typer" {
			path = "typer." + callee.Name
		}
	case callee != nil && callee.Kind == facts.PyIdent:
		if v := m.env[callee.Name]; v.k == pvLib {
			path = v.s
		}
	}
	if path != "typer.Option" && path != "typer.Argument" {
		return facts.PyExpr{}, "", false
	}
	return call, path, true
}

// typerParamKeyword reads one keyword of typer.Option or typer.Argument
// in the accepted forms.
func (r *pyRun) typerParamKeyword(a *facts.PyExpr, m *pyMod) bool {
	if a.Object == nil {
		return false
	}
	switch a.Name {
	case "help", "envvar", "metavar", "rich_help_panel":
		return a.Object.Kind == facts.PyString
	case "show_default", "hidden", "is_eager":
		return a.Object.Kind == facts.PyBool
	case "callback":
		// An exit callback (a --version option): it runs at the parse
		// with the option's value and either does nothing or prints and
		// ends the program; it registers, renames and replaces nothing.
		if a.Object.Kind != facts.PyIdent {
			return false
		}
		return r.pyExitCallback(m.env[a.Object.Name])
	}
	return false
}

// typerAnnotated reads `Annotated[T, typer.Option(...)]` or
// `Annotated[T, typer.Argument(...)]` (typing.Annotated; ETY-E2): T an
// accepted builtin, exactly one metadata item, a typer.Option whose
// positional arguments are declarations starting with `-` or a
// typer.Argument without positional arguments, keywords of the accepted
// forms and no `default=` (typer raises AnnotatedParamWithDefaultValueError
// for a default inside Annotated). It returns T.
func (r *pyRun) typerAnnotated(f *pyFile, rec facts.PyEntryFunc, x *facts.PyExpr, m *pyMod, shadowed func(string) bool) (string, bool) {
	if x == nil || x.Kind != facts.PyIndex || x.Object == nil || x.Index == nil || m == nil {
		return "", false
	}
	var base pyVal
	switch o := x.Object; {
	case o.Kind == facts.PyIdent:
		base = m.env[o.Name]
	case o.Kind == facts.PyAttr && o.Object != nil && o.Object.Kind == facts.PyIdent:
		if v := m.env[o.Object.Name]; v.k == pvStd && v.s == "typing" {
			base = pyVal{k: pvStd, s: "typing." + o.Name}
		}
	}
	if base.k != pvStd || base.s != "typing.Annotated" {
		return "", false
	}
	if x.Index.Kind != facts.PyTuple || len(x.Index.Args) != 2 {
		return "", false
	}
	t := &x.Index.Args[0]
	typ := ""
	switch {
	case t.Kind == facts.PyIdent && pyBuiltinType(t.Name) && !shadowed(t.Name):
		typ = t.Name
	default:
		var ok bool
		if typ, ok = r.typerType(t, m, shadowed); !ok {
			return "", false
		}
	}
	call, path, ok := r.typerParamCall(f, rec, &x.Index.Args[1], m)
	if !ok {
		return "", false
	}
	for i := range call.Args {
		a := &call.Args[i]
		switch {
		case a.Kind == facts.PyKeyword:
			if a.Name == "default" || !r.typerParamKeyword(a, m) {
				return "", false
			}
		case path == "typer.Option" && a.Kind == facts.PyString && pyOptionDecl(a.Value, typ == "bool"):
			if strings.Contains(a.Value, "/") {
				r.p.b.Tag("EPY-P4")
			}
		default:
			return "", false
		}
	}
	return typ, true
}

// pyExitCallback reports a repository function an option's `callback=`
// names that cannot change the commands (ETY-E2, the shape of a --version
// option): a plain function of one parameter whose body is one `if
// <parameter>:` whose branch calls only print, typer.echo or
// standard-library functions the runtime audit classes returns or
// may-raise, and ends by raising typer.Exit, typer.Abort or SystemExit
// or calling sys.exit; nothing else (no store, binding, return, other
// call or raise outside the branch).
func (r *pyRun) pyExitCallback(v pyVal) bool {
	if v.k != pvFunc || v.replaced() {
		return false
	}
	f := r.p.file(v.file)
	if f == nil || v.rec <= 0 || v.rec >= len(f.e.Funcs) {
		return false
	}
	rec := f.e.Funcs[v.rec]
	if rec.Kind != facts.PyFuncFunction || rec.Async || rec.Generator || len(rec.Decorators) > 0 || len(rec.Params) != 1 ||
		rec.Params[0].Kind != facts.PyParamPositional || rec.Params[0].Default != nil {
		return false
	}
	for i := range f.e.Funcs {
		if i != v.rec && f.inRecord(i, v.rec) {
			return false
		}
	}
	param := rec.Params[0].Name
	// The branch: block `then` of the one `if` testing the parameter.
	branch := -1
	for i, b := range rec.Blocks {
		switch b.Kind {
		case facts.PyBlockBody, facts.PyBlockAnnotation:
		case facts.PyBlockIf:
			if b.Parent != 0 || b.Cond == nil || b.Cond.Kind != facts.PyIdent || b.Cond.Name != param || branch >= 0 {
				return false
			}
		case facts.PyBlockThen:
			if b.Parent < 1 || rec.Blocks[b.Parent].Kind != facts.PyBlockIf || branch >= 0 {
				return false
			}
			branch = i
		default:
			return false
		}
	}
	if branch < 0 || len(rec.Stores) > 0 || len(rec.Returns) > 0 || len(rec.Suspends) > 0 {
		return false
	}
	for _, bd := range rec.Bindings {
		if bd.Kind != facts.PyBindAnnotation {
			return false
		}
	}
	m := r.mods[v.mkey]
	if m == nil {
		return false
	}
	ends := false
	for _, x := range rec.Raises {
		if x.Block != branch || x.Kind != facts.PyRaise || x.Value == nil || x.Value.Kind != facts.PyRef || x.Value.Ref < 1 || x.Value.Ref > len(rec.Calls) {
			return false
		}
		switch r.pyCallPath(rec.Calls[x.Value.Ref-1].Call.Object, m) {
		case "typer.Exit", "typer.Abort", "builtins.SystemExit":
			ends = true
		default:
			return false
		}
	}
	for _, c := range rec.Calls {
		if c.Block != branch {
			return false
		}
		path := r.pyCallPath(c.Call.Object, m)
		switch {
		case path == "typer.echo", path == "typer.Exit", path == "typer.Abort", path == "builtins.print", path == "builtins.SystemExit":
		case path == "sys.exit":
			ends = ends || c.Statement
		case strings.HasPrefix(path, "std:"):
			module, member := pyRuntimeSplit(strings.TrimPrefix(path, "std:"))
			if class, _ := pyRuntimeClass(module, member); class != "returns" && class != "may-raise" {
				return false
			}
		default:
			return false
		}
		for _, a := range c.Call.Args {
			if a.Kind == facts.PyLambda || a.Kind == facts.PyIdent && m.env[a.Name].k == pvObj {
				return false
			}
		}
	}
	return ends
}

// pyCallPath names the callee of a call in a module's scope: "typer.<m>"
// for typer's members, "builtins.<n>" for an unbound builtin name,
// "sys.exit", "std:<module.member>" for another standard-library member,
// "" for anything else.
func (r *pyRun) pyCallPath(x *facts.PyExpr, m *pyMod) string {
	if x == nil {
		return ""
	}
	var v pyVal
	switch {
	case x.Kind == facts.PyIdent:
		var bound bool
		v, bound = m.env[x.Name]
		if !bound {
			return "builtins." + x.Name
		}
	case x.Kind == facts.PyAttr && x.Object != nil && x.Object.Kind == facts.PyIdent:
		base, bound := m.env[x.Object.Name]
		if !bound {
			return ""
		}
		v = r.attr(nil, base, x.Name)
	default:
		return ""
	}
	switch v.k {
	case pvLib:
		if strings.HasPrefix(v.s, "typer.") && !strings.Contains(strings.TrimPrefix(v.s, "typer."), ".") {
			return v.s
		}
	case pvStd:
		if v.s == "sys.exit" {
			return v.s
		}
		if strings.HasPrefix(v.s, "builtins.") {
			return ""
		}
		return "std:" + v.s
	}
	return ""
}

// typerType reads a typer parameter annotation besides the builtins
// (claim file rows EPY-P1..EPY-P3): `pathlib.Path` ("path"), a repository
// Enum class of string members ("enum:" with the class's file and body
// record) and `typing.Literal` of strings ("literal:" with the values;
// typer reads Literal from 0.19.0, so only at the lines TY-L4 and TY-L5,
// whose every release does). Any other annotation is undecided.
func (r *pyRun) typerType(x *facts.PyExpr, m *pyMod, shadowed func(string) bool) (string, bool) {
	if x == nil || m == nil {
		return "", false
	}
	named := func(e *facts.PyExpr) pyVal {
		switch {
		case e == nil:
		case e.Kind == facts.PyIdent:
			return m.env[e.Name]
		case e.Kind == facts.PyAttr && e.Object != nil && e.Object.Kind == facts.PyIdent:
			if v := m.env[e.Object.Name]; v.k == pvStd {
				return pyVal{k: pvStd, s: v.s + "." + e.Name}
			}
		}
		return pyVal{}
	}
	switch x.Kind {
	case facts.PyIdent, facts.PyAttr:
		v := named(x)
		switch {
		case v.k == pvStd && v.s == "pathlib.Path":
			r.p.b.Tag("EPY-P1")
			return "path", true
		case v.k == pvFunc && x.Kind == facts.PyIdent:
			if plain, ok := r.pyStrEnum(v); ok && (!plain || r.typerLineFrom20()) {
				r.p.b.Tag("EPY-P2")
				return "enum:" + v.file + "\x00" + strconv.Itoa(v.rec), true
			}
		}
	case facts.PyIndex:
		if v := named(x.Object); v.k != pvStd || v.s != "typing.Literal" {
			return "", false
		}
		if !r.typerLineFrom20() {
			return "", false
		}
		values := []facts.PyExpr{*x.Index}
		if x.Index != nil && x.Index.Kind == facts.PyTuple {
			values = x.Index.Args
		}
		var out []string
		for _, a := range values {
			if a.Kind != facts.PyString {
				return "", false
			}
			out = append(out, a.Value)
		}
		r.p.b.Tag("EPY-P3")
		return "literal:" + strings.Join(out, "\x00"), len(out) > 0
	}
	return "", false
}

// typerLineFrom20 reports a program whose typer line is TY-L4 or TY-L5
// (typer 0.20.0 and later): Literal parameters and the members of a plain
// enum.Enum as defaults parse there (the oracle: before 0.20 a plain Enum
// member default is rejected at the parse, Literal raises at
// get_command).
func (r *pyRun) typerLineFrom20() bool {
	ver := r.p.version(r.prog.file, "typer")
	return ver.line == "TY-L4" || ver.line == "TY-L5"
}

// pyStrEnum reports a repository class that is an Enum of string
// members: its one base `enum.Enum`, `enum.StrEnum` or the pair `str,
// enum.Enum` (bound through the class's module to the standard library),
// no keywords or decorators, and a body of literal string assignments
// only (typer builds a Choice of the members' values); plain reports the
// base `enum.Enum` alone (no str mixin).
func (r *pyRun) pyStrEnum(v pyVal) (plain, ok bool) {
	f := r.p.file(v.file)
	if f == nil || v.rec <= 0 || v.rec >= len(f.e.Funcs) || f.e.Funcs[v.rec].Kind != facts.PyFuncClass {
		return false, false
	}
	var cls *facts.PyEntryClass
	for i := range f.e.Classes {
		if f.e.Classes[i].Body-1 == v.rec {
			cls = &f.e.Classes[i]
		}
	}
	env := r.modEnv(f.path)
	if cls == nil || env == nil || len(cls.Keywords) > 0 || len(cls.Decorators) > 0 {
		return false, false
	}
	base := func(e facts.PyExpr) string {
		switch {
		case e.Kind == facts.PyIdent:
			if x, ok := env[e.Name]; ok {
				if x.k == pvStd {
					return x.s
				}
				return ""
			}
			return "builtins." + e.Name
		case e.Kind == facts.PyAttr && e.Object != nil && e.Object.Kind == facts.PyIdent:
			if x := env[e.Object.Name]; x.k == pvStd && x.s == "enum" {
				return "enum." + e.Name
			}
		}
		return ""
	}
	var bases []string
	for _, b := range cls.Bases {
		bases = append(bases, base(b))
	}
	switch strings.Join(bases, ",") {
	case "enum.Enum":
		plain = true
	case "enum.StrEnum", "builtins.str,enum.Enum":
	default:
		return false, false
	}
	body := &f.e.Funcs[v.rec]
	if len(body.Calls) > 0 || len(body.Stores) > 0 || len(body.Raises) > 0 || len(body.Returns) > 0 || len(body.Blocks) > 1 {
		return false, false
	}
	members := 0
	for _, bd := range body.Bindings {
		if bd.Kind != facts.PyBindAssign || len(bd.Names) != 1 || bd.Op != "=" || bd.Pattern != nil || bd.Value == nil ||
			bd.Value.Kind != facts.PyString || strings.HasPrefix(bd.Names[0], "_") {
			return false, false
		}
		members++
	}
	for i := range f.e.Funcs {
		if i != v.rec && f.inRecord(i, v.rec) {
			return false, false
		}
	}
	return plain, members > 0
}

// modEnv is the module scope of a file the program ran (its first
// instance), or nil.
func (r *pyRun) modEnv(file string) map[string]pyVal {
	if m := r.mods[file]; m != nil {
		return m.env
	}
	for _, m := range r.mods {
		if m.f.path == file {
			return m.env
		}
	}
	return nil
}

// typerDefaultFits reports a default of an EPY-P1..EPY-P3 type: a string
// for a path, a member (`E.name`) or member value for an Enum class, one
// of the values for a Literal.
func (r *pyRun) typerDefaultFits(d *facts.PyExpr, typ string, m *pyMod) bool {
	switch {
	case typ == "path":
		return d.Kind == facts.PyString
	case strings.HasPrefix(typ, "literal:"):
		return d.Kind == facts.PyString && slices.Contains(strings.Split(strings.TrimPrefix(typ, "literal:"), "\x00"), d.Value)
	case strings.HasPrefix(typ, "enum:"):
		file, recS, _ := strings.Cut(strings.TrimPrefix(typ, "enum:"), "\x00")
		rec, _ := strconv.Atoi(recS)
		f := r.p.file(file)
		if f == nil || rec <= 0 || rec >= len(f.e.Funcs) {
			return false
		}
		for _, bd := range f.e.Funcs[rec].Bindings {
			switch {
			case d.Kind == facts.PyString && bd.Value != nil && bd.Value.Value == d.Value:
				return true
			case d.Kind == facts.PyAttr && d.Name == bd.Names[0] && d.Object != nil && d.Object.Kind == facts.PyIdent && m != nil:
				if v := m.env[d.Object.Name]; v.k == pvFunc && v.file == file && v.rec == rec {
					return true
				}
			}
		}
	}
	return false
}
