package effectrpc

import (
	"fmt"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/rpc"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// evalType reads a value by its declared type (row ER-C6); scope is where the
// type is written, for the names behind typeof.
func (l *linker) evalType(file string, scope int, t facts.EffectType) value {
	key := fmt.Sprintf("%s type %d %s", file, scope, typeKey(t))
	if l.running[key] || len(l.running) > 200 {
		return value{}
	}
	l.running[key] = true
	defer delete(l.running, key)
	switch {
	case t.Typeof != "":
		if e, ok := rpc.ParseChain(t.Typeof); ok {
			return l.eval(file, scope, e)
		}
	case t.Props != nil:
		return value{kind: typed, file: file, scope: scope, typ: t}
	case len(t.Conditional) == 3:
		// F extends Effect.Effect<infer C, ...> ? C : never
		extends, then := t.Conditional[1], t.Conditional[2]
		if name, _ := l.typeName(file, extends.Name); name == "effect.Effect.Effect" && len(extends.Args) > 0 && extends.Args[0].Infer != "" && then.Name == extends.Args[0].Infer {
			return l.gives(l.evalType(file, scope, t.Conditional[0]))
		}
	case t.Name != "":
		return l.namedType(file, scope, t)
	}
	return value{}
}

func typeKey(t facts.EffectType) string {
	var b strings.Builder
	b.WriteString(t.Name + "|" + t.Typeof + "|" + t.Infer)
	for _, list := range [][]facts.EffectType{t.Args, t.Conditional, t.Params} {
		b.WriteString("(")
		for _, a := range list {
			b.WriteString(typeKey(a) + ",")
		}
		b.WriteString(")")
	}
	return b.String()
}

func (l *linker) namedType(file string, scope int, t facts.EffectType) value {
	if head, _, _ := strings.Cut(t.Name, "."); l.index(file).inner[head] {
		// A type of a function or a type parameter hides the module's.
		return value{}
	}
	name, nested := l.typeName(file, t.Name)
	arg := func(i int) facts.EffectType {
		if i < len(t.Args) {
			return t.Args[i]
		}
		return facts.EffectType{}
	}
	ofGroup := func(file string, scope int, g facts.EffectType, flat bool) value {
		if g.Typeof == "" {
			return value{}
		}
		if v := l.evalType(file, scope, g); v.kind == groupValue {
			return value{kind: client, client: &clientValue{group: v.group, nested: nested, flat: flat}}
		}
		return value{}
	}
	switch name {
	case "":
		return l.localType(file, t.Name)
	case "rpc.RpcClient.RpcClient", "rpc.RpcClient.RpcClient.Flat":
		at, from, rpcs := file, scope, arg(0)
		if path, _ := l.typeName(file, rpcs.Name); path == "" && len(rpcs.Args) == 0 && !l.index(file).inner[rpcs.Name] {
			// type AppRpcs = RpcGroup.Rpcs<typeof group>
			if at, rpcs = l.alias(file, rpcs.Name); at == "" {
				return value{}
			}
			from = 0
		}
		if path, _ := l.typeName(at, rpcs.Name); path == "rpc.RpcGroup.Rpcs" && len(rpcs.Args) == 1 {
			return ofGroup(at, from, rpcs.Args[0], strings.HasSuffix(name, ".Flat"))
		}
	case "rpc.RpcClient.FromGroup":
		return ofGroup(file, scope, arg(0), false)
	case "effect.Effect.Success", "effect.Effect.Effect.Success":
		return l.gives(l.evalType(file, scope, arg(0)))
	case "ReturnType":
		if v := l.evalType(file, scope, arg(0)); v.kind == function {
			return l.returned(v.fn)
		} else if v.kind == promise {
			return v
		}
	case "Awaited":
		if v := l.evalType(file, scope, arg(0)); v.kind == promise {
			return *v.inner
		}
	}
	return value{}
}

// typeName is the dotted path of a type of an Effect package, or a global
// type's name; "" for a type of the repository.
func (l *linker) typeName(file, name string) (path string, nested bool) {
	head, rest, _ := strings.Cut(name, ".")
	for _, imp := range l.in.TypeScript[file].Imports {
		exported, ok := imp.Bindings[head]
		if !ok {
			continue
		}
		if path, nested, ok = libraryName(imp.Module, exported); !ok {
			// A module of the repository may pass the library's name on.
			v := l.imported(file, imp.Module, exported)
			if v.kind == namespace && rest != "" {
				first, more, _ := strings.Cut(rest, ".")
				v, rest = l.member(v, first), more
			}
			if v.kind != external {
				return "", false
			}
			path, nested = v.name, v.nested
		}
		if rest != "" {
			path += "." + rest
		}
		return path, nested
	}
	if (name == "ReturnType" || name == "Awaited") && !l.index(file).effect.Types[name].Known() {
		return name, false
	}
	return "", false
}

// localType reads a type alias or interface of the repository.
func (l *linker) localType(file, name string) value {
	at, t := l.alias(file, name)
	if at == "" {
		return value{}
	}
	return l.evalType(at, 0, t)
}

// alias finds a type alias or interface of the repository that a file names,
// and the file it is written in, "" when there is none.
func (l *linker) alias(file, name string) (string, facts.EffectType) {
	if t, ok := l.index(file).effect.Types[name]; ok {
		return file, t
	}
	head, rest, nested := strings.Cut(name, ".")
	for _, imp := range l.in.TypeScript[file].Imports {
		exported, ok := imp.Bindings[head]
		if !ok || nested != (exported == "*") {
			continue
		}
		if nested {
			exported = rest
		}
		return l.exportedType(file, imp.Module, exported, 0)
	}
	return "", facts.EffectType{}
}

// exportedType follows the type name of a module through its aliases, export
// clauses and star exports.
func (l *linker) exportedType(from, module, name string, depth int) (string, facts.EffectType) {
	target := l.in.Modules.Resolve(from, module)
	if target.File == "" || depth > 8 {
		return "", facts.EffectType{}
	}
	file := target.File
	f := l.in.TypeScript[file]
	for _, c := range f.ExportClauses {
		if c.Star || c.Namespace || c.Alias != name {
			continue
		}
		if c.Module == "" {
			return l.alias(file, c.Name)
		}
		return l.exportedType(file, c.Module, c.Name, depth+1)
	}
	if t, ok := l.index(file).effect.Types[name]; ok {
		return file, t
	}
	for _, c := range f.ExportClauses {
		if c.Star && !c.Namespace {
			if at, t := l.exportedType(file, c.Module, name, depth+1); at != "" {
				return at, t
			}
		}
	}
	return "", facts.EffectType{}
}
