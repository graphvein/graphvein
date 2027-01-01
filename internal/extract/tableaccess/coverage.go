package tableaccess

import (
	"path"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/notread"
)

// This file is the one rule for what a missing link between code and a table
// means (docs/extract/table-access.md, "What is not read"): which tables the
// readers of this package cover. Which database libraries they do not read
// stands in the one table of internal/extract/notread.

// modelTools are the tools of model tables whose use in code is read: SQLModel
// and SQLAlchemy (Python), Prisma and Drizzle (TypeScript), and tables only the
// generated Supabase types prove (row SB-T1).
var modelTools = map[string]bool{"sqlmodel": true, "sqlalchemy": true, "prisma": true, "drizzle": true, "supabase_types": true}

// Covered reports whether the use of a table is read, so that a missing edge
// means that no use was found, not that uses are not read. Rows CT-S1 and CT-S2
// resolve against Postgres migrations only, so tables of SQLite and MySQL
// migrations are not covered. A model table is covered when its tool is.
func Covered(table *contract.Node) bool {
	if table == nil || table.Kind != "table" {
		return false
	}
	if IsModel(table) {
		tool, _ := table.Attributes["tool"].(string)
		return modelTools[tool]
	}
	return table.Attributes["dialect"] == "postgres"
}

// IsModel reports a table a model of the code defines.
func IsModel(table *contract.Node) bool { return table.Attributes["source"] == "model" }

// languages are the languages whose code is read for table access, by file
// extension.
var languages = map[string]string{
	".ts": "TypeScript", ".tsx": "TypeScript", ".mts": "TypeScript", ".cts": "TypeScript", ".js": "TypeScript", ".jsx": "TypeScript", ".mjs": "TypeScript", ".cjs": "TypeScript",
	".py": "Python", ".rs": "Rust",
}

// Language is the language of a file whose code is read for table access; ""
// for every other file. JavaScript counts as TypeScript: one reader reads both.
func Language(file string) string { return languages[strings.ToLower(path.Ext(file))] }

func externalID(name string) string {
	if registry, crate, ok := strings.Cut(name, ":"); ok && registry == "cargo" {
		return "cargo:" + strings.ReplaceAll(crate, "-", "_")
	}
	return name
}

// IsClient reports an external module, by the qualified name of its node, that
// sends queries no reader follows.
func IsClient(module string) bool {
	_, ok := notread.DatabaseClients[externalID(module)]
	return ok
}

// UnreadClient is the name of the first library among a file's modules whose
// queries are not read, "" without one.
func UnreadClient(modules []string) string {
	read := false
	for _, m := range modules {
		read = read || notread.ReadClient(externalID(m))
	}
	for _, m := range modules {
		if c, ok := notread.DatabaseClients[externalID(m)]; ok && (!c.Driver || !read) {
			return c.Name
		}
	}
	return ""
}
