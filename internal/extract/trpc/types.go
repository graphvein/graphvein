package trpc

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
)

// typeRef is where a router type is written, for the texts.
type typeRef struct {
	router *router
	name   string
	file   string
	// output is the missing declaration file the type was imported from
	// (row TR-C10), "" for a type found in the repository.
	output string
}

// typedClient is a client whose router its type argument names (row TR-C1).
func (l *linker) typedClient(file string, t facts.TRPCType) *clientValue {
	ref := l.routerType(file, t)
	if ref.router == nil {
		return &clientValue{}
	}
	tag("TR-K8")
	out := &clientValue{router: ref.router}
	if ref.output != "" {
		tag("TR-C10")
		out.inferred = true
		out.assumes = append(out.assumes, assumption{AssumeDeclarations, fmt.Sprintf("%s is imported from %s, which is not in the repository. The link assumes that a build writes it from %s.", ref.name, ref.output, ref.file)})
	}
	out.assumes = append(out.assumes, assumption{AssumeTypeRouter, fmt.Sprintf("The client is typed with %s from %s. The link assumes that the server it calls serves this router.", ref.name, ref.file)})
	return out
}

// routerType finds the router a type names.
func (l *linker) routerType(file string, t facts.TRPCType) typeRef {
	if t.Typeof != "" {
		return typeRef{router: l.typeof(file, 0, t.Typeof), name: "typeof " + t.Typeof, file: file}
	}
	if chain := t.ReturnOf(); chain != "" {
		ref := typeRef{router: l.returnedRouter(file, t), name: "the return type of " + chain, file: file}
		if ref.router != nil {
			ref.file = ref.router.file
		}
		return ref
	}
	if s := l.in.TypeScript[file].TRPC; s != nil && slices.Contains(s.Inner, strings.SplitN(t.Name, ".", 2)[0]) {
		return typeRef{}
	}
	return l.namedType(file, t.Name, map[string]bool{})
}

func (l *linker) typeof(file string, scope int, chain string) *router {
	e, ok := parseChain(chain)
	if !ok {
		return nil
	}
	if v := l.evalType(file, scope, e); v.kind == routerValue {
		return v.router
	}
	return nil
}

// returnedRouter is the router that the function in ReturnType<typeof f>
// returns. Its arguments are not known here: an entry that depends on one is
// not read. A promise is a router only under Awaited.
func (l *linker) returnedRouter(file string, t facts.TRPCType) *router {
	v := l.typeResult(file, 0, t)
	if v.kind != routerValue || v.promise {
		return nil
	}
	return v.router
}

// typeResult is what a call of the function in ReturnType<typeof f> gives.
func (l *linker) typeResult(file string, scope int, t facts.TRPCType) value {
	e, ok := parseChain(t.ReturnOf())
	if !ok {
		return value{}
	}
	v := l.result(l.evalType(file, scope, e), file, scope, facts.RouteExpr{Kind: "call_expression", Offset: -1})
	if t.Name == "Awaited" {
		v.promise = false
	}
	return v
}

// evalType reads the expression of a typeof type, where a name imported only
// as a type names its value too.
func (l *linker) evalType(file string, scope int, e facts.RouteExpr) value {
	if e.Kind == "member_expression" && e.Object != nil {
		return l.member(l.evalType(file, scope, *e.Object), e.Name)
	}
	if e.Kind == "identifier" {
		if b, _, ok := clients.Binding(l.in.TypeScript, file, scope, e.Name); ok && b.Module != "" {
			return l.imported(file, b.Module, b.Export)
		}
	}
	return l.eval(file, scope, e)
}

func (l *linker) namedType(file, name string, seen map[string]bool) typeRef {
	key := file + " " + name
	if name == "" || seen[key] {
		return typeRef{}
	}
	seen[key] = true
	f := l.in.TypeScript[file]
	head, rest, nested := strings.Cut(name, ".")
	if f.TRPC != nil && !nested {
		if chain := f.TRPC.Types[name]; chain != "" {
			return typeRef{router: l.typeof(file, 0, chain), name: name, file: file}
		}
		if t, ok := f.TRPC.Results[name]; ok {
			return typeRef{router: l.returnedRouter(file, t), name: name, file: file}
		}
		if other := f.TRPC.Aliases[name]; other != "" {
			return l.namedType(file, other, seen)
		}
	}
	for _, imp := range f.Imports {
		exported, ok := imp.Bindings[head]
		if !ok {
			continue
		}
		if exported == "*" {
			if !nested {
				return typeRef{}
			}
			return l.importedType(file, imp.Module, rest, seen)
		}
		if nested {
			return typeRef{}
		}
		return l.importedType(file, imp.Module, exported, seen)
	}
	return typeRef{}
}

func (l *linker) importedType(file, module, name string, seen map[string]bool) typeRef {
	if v := l.in.Modules.Resolve(file, module); v.File != "" {
		return l.exportedType(v.File, name, seen)
	}
	source, output := l.in.Modules.DeclarationSource(file, module)
	if source == "" {
		return typeRef{}
	}
	ref := l.exportedType(source, name, seen)
	ref.output = output
	return ref
}

// exportedType follows the type name of a module through its own aliases,
// export clauses and star exports.
func (l *linker) exportedType(file, name string, seen map[string]bool) typeRef {
	f := l.in.TypeScript[file]
	for _, c := range f.ExportClauses {
		if c.Star || c.Namespace || c.Alias != name {
			continue
		}
		if c.Module == "" {
			return l.namedType(file, c.Name, seen)
		}
		return l.importedType(file, c.Module, c.Name, seen)
	}
	if f.TRPC != nil && (f.TRPC.Types[name] != "" || f.TRPC.Aliases[name] != "" || f.TRPC.Results[name].Name != "") {
		return l.namedType(file, name, seen)
	}
	var found typeRef
	for _, c := range f.ExportClauses {
		if !c.Star || c.Namespace {
			continue
		}
		ref := l.importedType(file, c.Module, name, seen)
		if ref.router == nil {
			continue
		}
		if found.router != nil && found.router != ref.router {
			return typeRef{}
		}
		found = ref
	}
	return found
}

// declaredForms are the client types of the tRPC packages, with the form of
// a value that has them (row TR-C8).
var declaredForms = map[string]string{
	"TRPCClient": formVanilla, "CreateTRPCClient": formVanilla, "CreateTRPCProxyClient": formVanilla, "inferRouterProxyClient": formVanilla,
	"CreateTRPCReact": formHook, "CreateTRPCNext": formHook, "TRPCOptionsProxy": formOptions,
}

// declared reads a variable or parameter by its declared type.
func (l *linker) declared(file string, scope int, t facts.TRPCType) value {
	if t.Name == "ReturnType" && len(t.Args) == 1 {
		v := l.typeResult(file, scope, t)
		if v.kind != client || v.promise {
			return value{}
		}
		return v
	}
	form := declaredForms[t.Name]
	if form == "" || len(t.Args) == 0 || !l.packageType(file, t.Name) {
		return value{}
	}
	c := l.typedClient(file, t.Args[0])
	if c.router == nil {
		return value{}
	}
	return value{kind: client, form: form, client: c}
}

// packageType reports a type name imported from a tRPC package.
func (l *linker) packageType(file, name string) bool {
	for _, imp := range l.in.TypeScript[file].Imports {
		if imp.Bindings[name] == name && strings.HasPrefix(imp.Module, "@trpc/") {
			return true
		}
	}
	return false
}

// version is the @trpc/server version a router is read by (TR-V1). text is
// what the assumption says when the version is not a locked release.
type version struct {
	locked string
	major  int
	text   string
	// nestsLazy: a lazy router stays reachable below another router (since
	// @trpc/server 11.22).
	nestsLazy bool
	// read is false for a version whose rules are not modelled.
	read bool
}

// version reads the version for the package that holds file.
func (l *linker) version(file string) version {
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		manifest := path.Join(dir, "package.json")
		if v, ok := l.versions[manifest]; ok {
			return v
		}
		if data, ok := l.in.Sources[manifest]; ok {
			var m struct {
				Dependencies     map[string]string `json:"dependencies"`
				DevDependencies  map[string]string `json:"devDependencies"`
				PeerDependencies map[string]string `json:"peerDependencies"`
			}
			_ = json.Unmarshal(data, &m)
			for _, list := range []map[string]string{m.Dependencies, m.DevDependencies, m.PeerDependencies} {
				if spec, ok := list["@trpc/server"]; ok {
					locked := typescript.LockedPackage(l.in.Sources, dir, "@trpc/server", spec)
					v := readVersion(locked, spec)
					l.versions[manifest] = v
					return v
				}
			}
		}
		if dir == "." || dir == "/" {
			return readVersion("", "")
		}
	}
}

func readVersion(locked, spec string) version {
	number := locked
	if number == "" {
		number = strings.TrimLeft(spec, "^~>= v")
	}
	major := 0
	for i := 0; i < len(number) && number[i] >= '0' && number[i] <= '9'; i++ {
		major = major*10 + int(number[i]-'0')
	}
	v := version{locked: locked, major: major, read: true}
	if _, rest, ok := strings.Cut(number, "."); ok {
		minor, _ := strconv.Atoi(strings.SplitN(rest, ".", 2)[0])
		v.nestsLazy = major > 11 || major == 11 && minor >= 22
	}
	switch {
	case major == 0:
		v.major = 11
		v.text = "No package.json states the version of @trpc/server. Graphvein reads this router by the rules of tRPC 11."
	case major < 10:
		v.read = false
	case major > 11:
		v.major = 11
		v.text = fmt.Sprintf("This project uses @trpc/server %s. Graphvein reads this router by the rules of tRPC 11.", number)
	case strings.Contains(number, "-"):
		v.text = fmt.Sprintf("This project uses the prerelease @trpc/server %s. Graphvein reads this router by the rules of tRPC %d.", number, major)
	}
	return v
}
