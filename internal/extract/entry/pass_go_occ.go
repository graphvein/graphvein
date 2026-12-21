package entry

import (
	"fmt"
	"path"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/golang"
)

// The closed world of T104 EGO Revision 2 (P1', the T104 source audit (internal),
// "Occurrence kinds"): an object is proven only when every occurrence of
// the name holding it in the module's non-test files is an occurrence kind
// the source audit names. The payload keeps the method calls, selector
// stores, direct call arguments and returns as calls, stores and returns,
// and every other occurrence as a GoEntryUse; this file indexes them by
// the name they resolve to.

// goOcc is one occurrence of a name.
type goOcc struct {
	// kind is "call" (a method call on the name, path the receiver
	// chain after it), "store" (a selector store, path ending in the
	// stored field), "arg" (a direct argument of call, index arg), "elem"
	// (a keyed element value of a composite that is a direct argument of
	// call), "return" (a direct return value) or "use" (any other).
	kind   string
	path   []string
	method string
	call   *facts.GoEntryCall
	arg    int
	key    string
	use    *facts.GoEntryUse
	at     goAt
}

// cobraFields are the fields of cobra's Command (command.go:54-260); a
// store to any other name is no field (refused).
var cobraFields = map[string]bool{
	"Use": true, "Aliases": true, "SuggestFor": true, "Short": true, "GroupID": true, "Long": true, "Example": true, "ValidArgs": true,
	"ValidArgsFunction": true, "Args": true, "ArgAliases": true, "BashCompletionFunction": true, "Deprecated": true, "Annotations": true,
	"Version": true, "PersistentPreRun": true, "PersistentPreRunE": true, "PreRun": true, "PreRunE": true, "Run": true, "RunE": true,
	"PostRun": true, "PostRunE": true, "PersistentPostRun": true, "PersistentPostRunE": true, "FParseErrWhitelist": true,
	"CompletionOptions": true, "TraverseChildren": true, "Hidden": true, "SilenceErrors": true, "SilenceUsage": true,
	"DisableFlagParsing": true, "DisableAutoGenTag": true, "DisableFlagsInUseLine": true, "DisableSuggestions": true,
	"SuggestionsMinimumDistance": true,
}

// cobraRefFields are the Command fields the rows read whose value shares
// storage with the command (a slice): reading one, or writing through an
// index, may change what the rows read. The other slice and map fields
// (SuggestFor, ValidArgs, ArgAliases, Annotations) hold nothing the rows
// read.
var cobraRefFields = map[string]bool{"Aliases": true}

// cobraReadMethods are the Command methods the rows read; cobraOtherMethods
// the exported methods that change no field the rows read (the audit's
// "harmless" class), including the func-typed fields a program may call.
var cobraReadMethods = map[string]bool{
	"AddCommand": true, "RemoveCommand": true, "ResetCommands": true, "SetHelpCommand": true, "SetGlobalNormalizationFunc": true,
	"Execute": true, "ExecuteC": true, "ExecuteContext": true, "ExecuteContextC": true, "AddGroup": true,
	"SetHelpCommandGroupID": true, "SetCompletionCommandGroupID": true, "InitDefaultHelpCmd": true, "InitDefaultCompletionCmd": true,
	"SetArgs": true,
}

var cobraOtherMethods = func() map[string]bool {
	m := map[string]bool{}
	for _, n := range strings.Fields(`AllChildCommandsHaveGroup ArgsLenAtDash CalledAs CommandPath CommandPathPadding Commands ContainsGroup
		Context DebugFlags DisplayName ErrOrStderr ErrPrefix Find Flag FlagErrorFunc Flags GenBashCompletion GenBashCompletionFile
		GenBashCompletionFileV2 GenBashCompletionV2 GenFishCompletion GenFishCompletionFile GenPowerShellCompletion
		GenPowerShellCompletionFile GenPowerShellCompletionFileWithDesc GenPowerShellCompletionWithDesc GenZshCompletion
		GenZshCompletionFile GenZshCompletionFileNoDesc GenZshCompletionNoDesc GetFlagCompletionFunc GlobalNormalizationFunc Groups
		HasAlias HasAvailableFlags HasAvailableInheritedFlags HasAvailableLocalFlags HasAvailablePersistentFlags HasAvailableSubCommands
		HasExample HasFlags HasHelpSubCommands HasInheritedFlags HasLocalFlags HasParent HasPersistentFlags HasSubCommands Help HelpFunc
		HelpTemplate InOrStdin InheritedFlags InitDefaultHelpFlag InitDefaultVersionFlag IsAdditionalHelpTopicCommand IsAvailableCommand
		LocalFlags LocalNonPersistentFlags MarkFlagCustom MarkFlagDirname MarkFlagFilename MarkFlagRequired MarkFlagsMutuallyExclusive
		MarkFlagsOneRequired MarkFlagsRequiredTogether MarkPersistentFlagDirname MarkPersistentFlagFilename MarkPersistentFlagRequired
		MarkZshCompPositionalArgumentFile MarkZshCompPositionalArgumentWords Name NameAndAliases NamePadding NonInheritedFlags
		OutOrStderr OutOrStdout Parent ParseFlags PersistentFlags Print PrintErr PrintErrf PrintErrln Printf Println
		RegisterFlagCompletionFunc ResetFlags Root Runnable SetContext SetErr SetErrPrefix SetFlagErrorFunc SetHelpFunc
		SetHelpTemplate SetIn SetOut SetOutput SetUsageFunc SetUsageTemplate SetVersionTemplate SuggestionsFor Traverse Usage
		UsageFunc UsagePadding UsageString UsageTemplate UseLine ValidateArgs ValidateFlagGroups ValidateRequiredFlags VersionTemplate
		VisitParents PersistentPreRun PersistentPreRunE PreRun PreRunE Run RunE PostRun PostRunE PersistentPostRun PersistentPostRunE
		ValidArgsFunction Args`) {
		m[n] = true
	}
	return m
}()

// goSDKMethods and goM3Methods are the server methods whose call on a
// server name is an audited occurrence (read, harmless, root event or
// middleware; the effects are decided by the MCP rows).
var goSDKMethods = map[string]bool{
	"AddTool": true, "RemoveTools": true, "Run": true, "Connect": true, "AddReceivingMiddleware": true, "AddSendingMiddleware": true,
	"AddPrompt": true, "RemovePrompts": true, "AddResource": true, "RemoveResources": true, "AddResourceTemplate": true,
	"RemoveResourceTemplates": true, "ResourceUpdated": true, "Sessions": true,
}

var goM3Methods = func() map[string]bool {
	m := map[string]bool{}
	for _, n := range strings.Fields(`AddTool AddTools AddTaskTool AddTaskTools SetTools DeleteTools AddSessionTool AddSessionTools
		DeleteSessionTools RegisterSession Use GetHooks GetTool ListTools HandleMessage SendNotificationToAllClients SendNotificationToClient
		SendNotificationToSpecificClient SendProgressNotificationToClient SendLogMessageToClient SendLogMessageToSpecificClient
		RequestElicitation RequestRoots RequestSampling RequestURLElicitation SendElicitationComplete EnableSampling
		GenerateInProcessSessionID UnregisterSession AddPrompt AddPrompts SetPrompts DeletePrompts ListPrompts AddResource AddResources
		SetResources DeleteResources RemoveResource ListResources AddResourceTemplate AddResourceTemplates SetResourceTemplates
		AddSessionResource AddSessionResources AddSessionResourceTemplate AddSessionResourceTemplates DeleteSessionResources
		DeleteSessionResourceTemplates AddNotificationHandler WithContext`) {
		m[n] = true
	}
	return m
}()

// goM3Serving are the mark3labs functions that take a server to serve
// (argument 0).
var goM3Serving = map[string]bool{"ServeStdio": true, "NewStdioServer": true, "NewSSEServer": true, "NewStreamableHTTPServer": true,
	"NewTestServer": true, "NewTestStreamableHTTPServer": true}

// goRoot returns the name and selector path of an expression rooted at a
// name (x, x.F, x.F.G); ok is false for any other expression.
func goRoot(e *facts.GoExpr) (string, []string, bool) {
	var path []string
	for e != nil && e.Kind == facts.GoSelector {
		path = append([]string{e.Name}, path...)
		e = e.Object
	}
	if e == nil || e.Kind != facts.GoIdentifier {
		return "", nil, false
	}
	return e.Name, path, true
}

// nameKey resolves a name written at at (with its selector path) to the
// key of the variable it denotes: the declaring record's name, a
// package-level name of the file's directory, or pkg.X of a module
// package (X taken from the path). ok is false for a library import.
func (p *goPass) nameKey(at goAt, name string, rest []string) (string, []string, bool) {
	if at.declared(name) {
		return p.declaringKey(at, name), rest, true
	}
	if imp, ok := p.importsOf(at.file)[name]; ok {
		if imp.files == nil || len(rest) == 0 {
			return "", nil, false
		}
		return path.Dir(imp.files[0]) + "." + rest[0], rest[1:], true
	}
	return path.Dir(at.file) + "." + name, rest, true
}

// occurrences indexes every occurrence of a name in the module's non-test
// captured files, by variable key and, for a selector path, by
// "field:"+each field name with the path after it.
func (p *goPass) occurrences() map[string][]goOcc {
	if p.occ != nil {
		return p.occ
	}
	p.occ = map[string][]goOcc{}
	add := func(at goAt, name string, rest []string, o goOcc) {
		key, rest, ok := p.nameKey(at, name, rest)
		if !ok {
			return
		}
		o.at = at
		full := rest
		o.path = rest
		p.occ[key] = append(p.occ[key], o)
		for i, f := range full {
			c := o
			c.path = full[i+1:]
			p.occ["field:"+f] = append(p.occ["field:"+f], c)
		}
	}
	for _, file := range p.order {
		if goTest(file) {
			continue
		}
		for _, r := range p.records[file] {
			for i := range r.f.Calls {
				c := &r.f.Calls[i]
				at := r.atPos(c.Block, c.Span)
				if cl := callee(c.Call); cl != nil && cl.Kind == facts.GoSelector {
					if name, rest, ok := goRoot(cl.Object); ok {
						add(at, name, rest, goOcc{kind: "call", method: cl.Name, call: c})
					}
				}
				for j := range c.Call.Args {
					a := &c.Call.Args[j]
					if name, rest, ok := goRoot(a); ok {
						add(at, name, rest, goOcc{kind: "arg", call: c, arg: j})
						continue
					}
					if lit := composite(a); lit != nil {
						for _, el := range lit.Elements {
							if el.Key != nil && el.Key.Kind == facts.GoIdentifier && el.Value.Kind == facts.GoIdentifier {
								add(at, el.Value.Name, nil, goOcc{kind: "elem", call: c, arg: j, key: el.Key.Name})
							}
						}
					}
				}
			}
			for i := range r.f.Stores {
				s := &r.f.Stores[i]
				if name, rest, ok := goRoot(&s.Target); ok && len(rest) > 0 {
					add(r.atPos(s.Block, s.Span), name, rest, goOcc{kind: "store"})
				}
			}
			for _, ret := range r.f.Returns {
				for j := range ret.Values {
					if name, rest, ok := goRoot(&ret.Values[j]); ok {
						add(r.atPos(ret.Block, ret.Span), name, rest, goOcc{kind: "return", arg: j})
					}
				}
			}
			for i := range r.f.Uses {
				u := &r.f.Uses[i]
				add(r.atPos(0, u.Span), u.Name, u.Path, goOcc{kind: "use", use: u})
			}
		}
		for i := range p.files[file].Go.Entry.Uses {
			u := &p.files[file].Go.Entry.Uses[i]
			add(goAt{file: file, pos: u.Span}, u.Name, u.Path, goOcc{kind: "use", use: u})
		}
	}
	return p.occ
}

// mentionedUncaptured reports a package-level name that an uncaptured
// non-test Go file of the module may use (GoFacts.Names, every Go file):
// its occurrences there are not read, so it is not closed.
func (p *goPass) mentionedUncaptured(key string) bool {
	i := strings.LastIndex(key, ".")
	if i < 0 || strings.Contains(key, "#") {
		return false
	}
	dir, name := key[:i], key[i+1:]
	var probe string
	if goExported(name) {
		if base, module := golang.ModuleAt(dir+"/x.go", p.modules); module != "" {
			rel := strings.TrimPrefix(strings.TrimPrefix(dir, base), "/")
			probe = "imp:" + module
			if rel != "" && dir != "." {
				probe += "/" + rel
			}
			probe += "." + name
		}
	}
	for file, f := range p.files {
		if f.Go == nil || f.Go.Entry != nil && !f.Go.Entry.Lite || goTest(file) || !strings.HasSuffix(file, ".go") || !goBuilt(file, f) {
			continue
		}
		if path.Dir(file) == dir {
			if u, ok := f.Go.Names[name]; ok && u.Calls+u.Values > 0 {
				return true
			}
			continue
		}
		if probe != "" {
			if u, ok := f.Go.Names[probe]; ok && u.Calls+u.Values > 0 {
				return true
			}
		}
	}
	return false
}

// closed reports a variable key whose every occurrence passes ok (P1');
// cycles through parameters count as closed while they are checked.
func (p *goPass) closed(class, key string, ok func(goOcc) bool) bool {
	memo := class + "\x00" + key
	if v, done := p.closedMemo[memo]; done {
		return v
	}
	if p.closing[memo] {
		return true
	}
	p.closing[memo] = true
	v := !p.mentionedUncaptured(key)
	if i := strings.LastIndex(key, "."); i >= 0 && goConstNames[key[i+1:]] {
		// A declaration named true, false, nil or iota: the capture reads
		// its uses as the literals (GoBoolean, GoNil) and keeps no
		// occurrence of them, so the world is never closed (GF9).
		v = false
	}
	for _, o := range p.occurrences()[key] {
		if !v {
			break
		}
		v = ok(o)
	}
	delete(p.closing, memo)
	if len(p.closing) == 0 || !v {
		p.closedMemo[memo] = v
	}
	return v
}

// paramKey is the variable key of a declaration's parameter j ("" when
// the call cannot bind it: a variadic or missing parameter).
func paramKey(d *goRec, j int) (string, bool) {
	if j >= len(d.f.Params) || d.f.Params[j].Variadic {
		return "", false
	}
	name := d.f.Params[j].Name
	if name == "" || name == "_" {
		return "", true
	}
	return fmt.Sprintf("%s#%d.%s", d.file, d.index, name), true
}

// cobraOcc classifies an occurrence of a name holding a command object.
func (p *goPass) cobraOcc(o goOcc) bool {
	switch o.kind {
	case "call":
		if len(o.path) == 0 {
			return cobraReadMethods[o.method] && o.method != "SetHelpCommand" || cobraOtherMethods[o.method]
		}
		// A method of a field value (x.CompletionOptions.M(), x.Flags...):
		// a value field.
		return cobraFields[o.path[0]] && !cobraRefFields[o.path[0]]
	case "store":
		return len(o.path) > 0 && cobraFields[o.path[0]]
	case "arg", "return":
		if len(o.path) > 0 {
			// A field's value passed or returned: a read.
			return cobraFields[o.path[0]] && !cobraRefFields[o.path[0]]
		}
		if o.kind == "return" {
			return o.at.rec != nil && o.at.rec == o.at.rec.decl && p.factory(o.at.rec, 0) != nil
		}
		cl := callee(o.call.Call)
		if cl != nil && cl.Kind == facts.GoSelector && (cl.Name == "AddCommand" || cl.Name == "RemoveCommand") {
			return true
		}
		if d := p.funcDecl(o.at, cl); d != nil {
			key, ok := paramKey(d, o.arg)
			return ok && (key == "" || p.closed("cobra", key, p.cobraOcc))
		}
		return false
	case "use":
		u := o.use
		if u.Tag && len(o.path) == 0 {
			// switch x { case a, b: }: compared with each case value; read
			// when every case value is a proven command (T126).
			return p.switchOcc(o)
		}
		if u.Cmp && len(o.path) == 0 {
			// x == y, x != nil: no field is read or written.
			return true
		}
		if u.Range && len(o.path) == 0 {
			// An element of a range table: copied to the value variable,
			// whose occurrences must be closed (T126).
			return p.rangeElemOcc(o)
		}
		if u.Addr || len(o.path) == 0 {
			return false
		}
		if u.Call {
			return len(o.path) == 1 && cobraOtherMethods[o.path[0]]
		}
		return cobraFields[o.path[0]] && !cobraRefFields[o.path[0]]
	}
	return false
}

// toolOcc classifies an occurrence of a name holding a tool definition:
// only its registration position.
func (p *goPass) toolOcc(o goOcc) bool {
	if len(o.path) > 0 {
		return false
	}
	cl := callee(o.call.Call)
	switch o.kind {
	case "arg":
		switch {
		case p.isLib(o.at, cl, goSDK, "AddTool"):
			return o.arg == 1
		case cl != nil && cl.Kind == facts.GoSelector && (cl.Name == "AddTool" || cl.Name == "AddTaskTool"):
			return o.arg == 0
		case cl != nil && cl.Kind == facts.GoSelector && cl.Name == "AddSessionTool":
			return o.arg == 1
		}
	case "elem":
		if cl != nil && cl.Kind == facts.GoSelector && (cl.Name == "AddTools" || cl.Name == "AddTaskTools" || cl.Name == "SetTools" || cl.Name == "AddSessionTools") {
			return o.key == "Tool"
		}
	}
	return false
}

// toolClosed reports a local holding a tool definition whose every
// occurrence is its registration (A1: a copy, a store or any other use
// leaves the definition unread).
func (p *goPass) toolClosed(at goAt, name string) bool {
	if goTest(at.file) {
		return true
	}
	return p.closed("tool", p.declaringKey(at, name), func(o goOcc) bool { return o.call != nil && p.toolOcc(o) })
}

// serverOcc classifies an occurrence of a name or field holding a server
// of lib.
func (p *goPass) serverOcc(lib string, o goOcc) bool {
	methods := goSDKMethods
	if lib == goLibM3 {
		methods = goM3Methods
	}
	switch o.kind {
	case "call":
		return len(o.path) == 0 && methods[o.method]
	case "store":
		// A store to a field holding a server (a new server for it).
		return len(o.path) == 0
	case "arg":
		if len(o.path) > 0 {
			return false
		}
		cl := callee(o.call.Call)
		if p.isLib(o.at, cl, goSDK, "AddTool") && lib == goLibGo {
			return o.arg == 0
		}
		if cl != nil && cl.Kind == facts.GoSelector && lib == goLibM3 && goM3Serving[cl.Name] {
			if imp, ok := p.pkg(o.at, cl.Object); ok && imp.path == goM3Server {
				return o.arg == 0
			}
		}
		if d := p.funcDecl(o.at, cl); d != nil {
			key, ok := paramKey(d, o.arg)
			if !ok || key == "" {
				return ok
			}
			if p.serverType(d.at(0), &d.f.Params[o.arg].Type) != lib {
				return false
			}
			return p.closed("server:"+lib, key, func(x goOcc) bool { return p.serverOcc(lib, x) })
		}
		return false
	case "elem":
		// &T{F: s}: a module struct field of the server's type.
		if lit := composite(&o.call.Call.Args[o.arg]); lit != nil {
			if t, ok := p.namedType(o.at, lit.Type); ok && t.lib == "" {
				ft, ok := p.fieldType(t, o.key)
				return ok && goServerLib(ft) == lib
			}
		}
		return false
	case "return":
		r := o.at.rec
		if r == nil || len(o.path) > 0 {
			return false
		}
		if r == r.decl {
			return o.arg < len(r.f.Results) && p.serverType(r.at(0), &r.f.Results[o.arg].Type) == lib
		}
		// The getServer function of go-sdk's HTTP handlers.
		if lib != goLibGo || r.parent == nil {
			return false
		}
		for i := range r.parent.f.Calls {
			c := &r.parent.f.Calls[i]
			cl := callee(c.Call)
			at := r.parent.atPos(c.Block, c.Span)
			if (p.isLib(at, cl, goSDK, "NewStreamableHTTPHandler") || p.isLib(at, cl, goSDK, "NewSSEHandler")) && len(c.Call.Args) > 0 &&
				c.Call.Args[0].Kind == facts.GoFuncLit && c.Call.Args[0].Func == r.index+1 {
				return true
			}
		}
		return false
	case "use":
		u := o.use
		if u.Cmp && len(o.path) == 0 {
			return true
		}
		if u.Key != "" && len(o.path) == 0 && u.Type != nil {
			if t, ok := p.namedType(o.at, u.Type); ok && t.lib == "" {
				ft, ok := p.fieldType(t, u.Key)
				return ok && goServerLib(ft) == lib
			}
		}
		return false
	}
	return false
}
