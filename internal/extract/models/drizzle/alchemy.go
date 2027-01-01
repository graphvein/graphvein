package drizzle

import (
	"path"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Alchemy, a tool that deploys infrastructure, runs drizzle-kit itself: the
// resource Drizzle.Schema("<name>", { schema, out, dialect }) says what a
// drizzle.config.ts would (row DR-K1). The paths are relative to the folder it
// runs in, the package's (DR-V5); without a dialect it is Postgres.

// alchemyModules are the modules that export the resource.
var alchemyModules = map[string]bool{"@alchemy.run/drizzle": true, "@alchemy.run/drizzle/Schema": true, "alchemy/Drizzle": true, "alchemy/Drizzle/Schema": true}

var alchemyDialects = map[string]string{"postgres": "postgresql", "mysql": "mysql", "sqlite": "sqlite"}

// alchemyConfigs lists the schema resources of the files that belong to a
// package.
func alchemyConfigs(in Input, p *Package, manifests []string) []*Config {
	var files []string
	for f, t := range in.TypeScript {
		if t.Routes == nil || testscope.Classify(f, testscope.Rules{}) == testscope.Test || underNodeModules(f) {
			continue
		}
		for _, imp := range t.Imports {
			if alchemyModules[imp.Module] {
				files = append(files, f)
				break
			}
		}
	}
	sort.Strings(files)
	var out []*Config
	for _, f := range files {
		if owner(manifests, f) != p.Dir {
			continue
		}
		t := in.TypeScript[f]
		for _, c := range t.Routes.Clients {
			e := c.Expression
			if e.Kind != "call_expression" || e.Object == nil || len(e.Args) == 0 || !alchemySchema(t.Imports, *e.Object) {
				continue
			}
			name := e.Args[0]
			if name.Kind != "literal" || name.Name == "" {
				continue
			}
			obj := configObject{Keys: map[string]configValue{}}
			if len(e.Args) != 2 || e.Args[1].Kind != "object" || e.Args[1].Spread() {
				obj.Unread = "the options of Drizzle.Schema are not an object literal"
			} else {
				for k, v := range e.Args[1].Properties() {
					if v.Kind == "literal" {
						obj.Keys[k] = configValue{Strings: []string{v.Name}, Literal: true}
					} else {
						obj.Keys[k] = configValue{}
					}
				}
			}
			if d, ok := obj.Keys["dialect"]; !ok {
				obj.Keys["dialect"] = configValue{Strings: []string{"postgresql"}, Literal: true}
			} else if d.Literal {
				if known := alchemyDialects[d.Strings[0]]; known != "" {
					obj.Keys["dialect"] = configValue{Strings: []string{known}, Literal: true}
				}
			}
			if _, ok := obj.Keys["out"]; !ok {
				obj.Keys["out"] = configValue{Strings: []string{"migrations"}, Literal: true}
			}
			in.tag("DR-K1/`Drizzle.Schema`")
			out = append(out, &Config{Path: f, Root: f + "#" + name.Name, Package: p, Named: "alchemy", object: &obj})
		}
	}
	return out
}

// otherPreview reports a preview of 1.0 that is not the one that was read.
func (c *Config) otherPreview() bool {
	return c.Package.Preview && (c.Package.Versions[pkgORM] != previewRead || c.Package.Versions[pkgKit] != previewRead)
}

// alchemySchema reports Drizzle.Schema of an import of the module, or Schema
// itself.
func alchemySchema(imports []facts.Import, e facts.RouteExpr) bool {
	for _, imp := range imports {
		if !alchemyModules[imp.Module] {
			continue
		}
		switch {
		case e.Kind == "identifier" && imp.Bindings[e.Name] == "Schema":
			return true
		case e.Kind == "member_expression" && e.Name == "Schema" && e.Object != nil && e.Object.Kind == "identifier" && imp.Bindings[e.Object.Name] == "*":
			return true
		}
	}
	return false
}

// clientCasing reports a drizzle client that converts names, in the files of a
// package: `drizzle({ casing: "snake_case" })`. A preview of 1.0 is read
// without its rule.
func clientCasing(in Input, p *Package, manifests []string) string {
	var files []string
	for f, t := range in.TypeScript {
		if t.Routes != nil && !underNodeModules(f) && (owner(manifests, f) == p.Dir || strings.HasPrefix(f, path.Clean(p.Dir)+"/")) {
			files = append(files, f)
		}
	}
	sort.Strings(files)
	for _, f := range files {
		t := in.TypeScript[f]
		orm := false
		for _, imp := range t.Imports {
			orm = orm || strings.HasPrefix(imp.Module, pkgORM+"/")
		}
		if !orm {
			continue
		}
		for _, c := range t.Routes.Clients {
			for _, a := range c.Expression.Args {
				if _, ok := a.Properties()["casing"]; ok && c.Expression.Kind == "call_expression" {
					return f
				}
			}
		}
	}
	return ""
}
