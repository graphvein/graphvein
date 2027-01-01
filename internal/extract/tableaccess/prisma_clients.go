package tableaccess

import (
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file is row CT-R4: the Prisma client of another package of the
// repository. A package without a schema of its own imports the client from the
// package that makes it, or gets it handed on as `ctx.prisma` or `tx`. In the
// package that owns the schema any receiver is taken for a client; here the
// receiver must lead to an imported one, because other objects have methods
// of the same names (`caller.project.create()`).

// prismaClients finds the group behind a receiver.
type prismaClients struct {
	in     Input
	groups []*prismaGroup
	// packages are the clients that the files of each package import.
	packages map[string]*importedClients
	// values reads the files that export clients; close ends it.
	values *prismaValues
	// unread are the packages that call an operation of a model on a value they
	// import from the package with the schema, and that is not read as a client.
	unread map[string]bool
	// from is the group of the package that the last asked value is imported from.
	from *prismaGroup
}

// importedClients are the local names under which a package imports clients, and
// the one group they belong to (nil when there are several).
type importedClients struct {
	names map[string]bool
	group *prismaGroup
	mixed bool
}

// PrismaHandedConfidence is the confidence of a claim on assumption TA-V6: 73 of
// 74 judged places were right (47 different parameters, members and contexts), all
// from three repositories.
const PrismaHandedConfidence = 0.6

// transactionNames are what a transaction's client is called when it is handed
// on.
var transactionNames = map[string]bool{"tx": true, "trx": true}

func prismaClientsOf(in Input, groups []*prismaGroup) *prismaClients {
	p := &prismaClients{in: in, groups: groups, packages: map[string]*importedClients{}, values: newPrismaValues(in), unread: map[string]bool{}}
	if in.Modules == nil {
		return p
	}
	for _, file := range facts.Paths(in.TypeScript) {
		data := in.TypeScript[file].Routes
		dir, ok := npmPackage(file, in.Sources)
		if data == nil || !ok || len(data.Scopes) == 0 || p.owner(dir) != nil {
			continue
		}
		for name, b := range data.Scopes[0].Bindings {
			g, _ := p.imported(file, b, "")
			if g == nil {
				continue
			}
			c := p.packages[dir]
			if c == nil {
				c = &importedClients{names: map[string]bool{}, group: g}
				p.packages[dir] = c
			}
			c.names[name] = true
			c.mixed = c.mixed || c.group != g
		}
	}
	return p
}

// owner is the group of a package that has exactly one.
func (p *prismaClients) owner(dir string) *prismaGroup {
	var found *prismaGroup
	for _, g := range p.groups {
		if hasString(g.packages, dir) {
			if found != nil {
				return nil
			}
			found = g
		}
	}
	return found
}

// imported is the group of the client that an import binding, or a member of a
// namespace import, gives: a value of the package that owns the group which is
// itself a client (prismaValues). from is the group of that package, also when
// the value is none.
func (p *prismaClients) imported(file string, b facts.RouteBinding, member string) (client, from *prismaGroup) {
	target, ok := p.in.place(file, b, member)
	if !ok {
		return nil, nil
	}
	dir, ok := npmPackage(target.file, p.in.Sources)
	if !ok {
		return nil, nil
	}
	from = p.owner(dir)
	if from == nil || !p.values.exported(target.file, target.name) {
		return nil, from
	}
	return from, from
}

// clientOfPackage is the group of the client a call is made on, in a package
// without a group of its own; handed marks a client that is not followed to
// its import (TA-V6).
func (p *prismaClients) clientOfPackage(file, dir string, c facts.ClientCall, callee facts.RouteExpr, method string) (group *prismaGroup, handed bool) {
	known := p.packages[dir]
	if known == nil || callee.Object == nil {
		return nil, false
	}
	_, read := prismaReadOps[method]
	_, write := prismaWriteOps[method]
	client, delegate := *callee.Object, ""
	if !strings.HasPrefix(method, "$") {
		// <client>.<delegate>.<op>(), and a relation called on its result.
		for step := 0; client.Kind == "call_expression" && step < 8; step++ {
			if client.Object == nil || client.Object.Object == nil {
				return nil, false
			}
			client, read = *client.Object.Object, true
		}
		if !read && !write || client.Kind != "member_expression" && client.Kind != "subscript_expression" || client.Object == nil {
			return nil, false
		}
		delegate = client.Name
		client = *client.Object
	}
	p.from = nil
	group, handed = p.client(file, c.Scope, c.Span, client, known, 0)
	if group == nil && p.from != nil && p.from.delegates[delegate] != "" {
		p.unread[dir] = true
	}
	return group, handed
}

func (p *prismaClients) client(file string, scope int, at contract.Span, e facts.RouteExpr, known *importedClients, depth int) (*prismaGroup, bool) {
	if depth > 4 {
		return nil, false
	}
	on := func(form string) (*prismaGroup, bool) {
		if known.mixed {
			return nil, false
		}
		p.in.tag("CT-R4/" + form)
		return known.group, true
	}
	switch e.Kind {
	case "identifier":
		b, in, ok := p.binding(file, scope, e.Name)
		if !ok {
			return nil, false
		}
		if b.Module != "" {
			g, from := p.imported(file, b, "")
			if p.from = from; g != nil {
				p.in.tag("CT-R4/a name that is imported")
			}
			return g, false
		}
		switch b.Value.Kind {
		case "identifier", "member_expression":
			return p.client(file, in, at, b.Value, known, depth+1)
		case "parameter":
			if g, passed, ok := p.transaction(file, in, at, e.Name, known, depth); ok {
				p.in.tag("CT-R4/$transaction(async (tx)")
				return g, passed
			}
		case "":
			if p.values.ownVariable(file, e.Offset, e.Name) {
				// let prisma; beforeAll(() => { prisma = own.db })
				p.in.tag("CT-R4/a variable of the file")
				return nil, false
			}
		default:
			return nil, false
		}
		if transactionNames[e.Name] {
			return on("`tx` or `trx`")
		}
		if known.names[e.Name] {
			return on("a parameter or an unpacked name")
		}
	case "member_expression":
		if e.Object == nil {
			return nil, false
		}
		if e.Object.Kind == "identifier" {
			if b, _, ok := p.binding(file, scope, e.Object.Name); ok && b.Module != "" {
				g, from := p.imported(file, b, e.Name)
				p.from = from
				return g, false
			}
		}
		if transactionNames[e.Name] {
			return on("`tx` or `trx`")
		}
		if known.names[e.Name] {
			return on("ctx.prisma")
		}
	}
	return nil, false
}

// transaction reads the parameter name of a callback that a client's
// $transaction runs: it is that client's.
func (p *prismaClients) transaction(file string, scope int, at contract.Span, name string, known *importedClients, depth int) (*prismaGroup, bool, bool) {
	data := p.in.TypeScript[file].Routes
	s := data.Scopes[scope]
	if !s.Function || len(s.Params) == 0 || s.Params[0].Name != name {
		return nil, false, false
	}
	for _, c := range data.Clients {
		e := c.Expression
		if e.Kind != "call_expression" || e.Object == nil || e.Object.Kind != "member_expression" || e.Object.Name != "$transaction" || e.Object.Object == nil || len(e.Args) == 0 || e.Args[0].Offset != s.Start || !contains(c.Span, at) {
			continue
		}
		g, handed := p.client(file, c.Scope, c.Span, *e.Object.Object, known, depth+1)
		return g, handed, g != nil
	}
	return nil, false, false
}

func (p *prismaClients) binding(file string, scope int, name string) (facts.RouteBinding, int, bool) {
	data := p.in.TypeScript[file].Routes
	for at := scope; at >= 0 && at < len(data.Scopes); at = data.Scopes[at].Parent {
		if b, ok := data.Scopes[at].Bindings[name]; ok {
			return b, at, true
		}
	}
	return facts.RouteBinding{}, 0, false
}
