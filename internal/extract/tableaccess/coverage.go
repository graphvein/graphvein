package tableaccess

import (
	"path"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
)

// This file is the one rule for what a missing link between code and a table
// means (docs/extract/table-access.md, "What is not read"): which tables the
// readers of this package cover, and which database libraries they do not
// read.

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

// unreadClients are libraries that send queries which no reader here follows,
// by the registry and name of their external node. driver marks one that
// Prisma, Drizzle or SQLAlchemy may use themselves: it counts only in a file
// that does not import one of these.
var unreadClients = map[string]struct {
	name   string
	driver bool
}{
	"npm:pg": {"pg", true}, "npm:postgres": {"postgres", true}, "npm:pg-promise": {"pg-promise", false}, "npm:mysql": {"mysql", true}, "npm:mysql2": {"mysql2", true},
	"npm:better-sqlite3": {"better-sqlite3", true}, "npm:sqlite3": {"sqlite3", true}, "npm:sqlite": {"sqlite", false}, "npm:node:sqlite": {"node:sqlite", true}, "npm:bun:sqlite": {"bun:sqlite", true},
	"npm:@libsql/client": {"@libsql/client", true}, "npm:@neondatabase/serverless": {"@neondatabase/serverless", true}, "npm:@vercel/postgres": {"@vercel/postgres", true}, "npm:@planetscale/database": {"@planetscale/database", true},
	"npm:tedious": {"tedious", false}, "npm:mssql": {"mssql", false}, "npm:oracledb": {"oracledb", false}, "npm:slonik": {"Slonik", false}, "npm:@clickhouse/client": {"ClickHouse", false},
	"npm:mongodb": {"MongoDB", false}, "npm:mongoose": {"Mongoose", false}, "npm:knex": {"Knex", false}, "npm:kysely": {"Kysely", false}, "npm:objection": {"Objection.js", false},
	"npm:typeorm": {"TypeORM", false}, "npm:@nestjs/typeorm": {"TypeORM", false}, "npm:sequelize": {"Sequelize", false}, "npm:sequelize-typescript": {"Sequelize", false}, "npm:@mikro-orm/core": {"MikroORM", false},
	"pypi:psycopg": {"psycopg", true}, "pypi:psycopg2": {"psycopg2", true}, "pypi:asyncpg": {"asyncpg", true}, "pypi:aiopg": {"aiopg", false}, "pypi:pymysql": {"PyMySQL", true}, "pypi:MySQLdb": {"mysqlclient", true},
	"pypi:aiomysql": {"aiomysql", true}, "pypi:asyncmy": {"asyncmy", true}, "pypi:mysql": {"MySQL Connector", true}, "pypi:aiosqlite": {"aiosqlite", true}, "python-stdlib:sqlite3": {"sqlite3", true},
	"pypi:pyodbc": {"pyodbc", true}, "pypi:oracledb": {"oracledb", true}, "pypi:databases": {"databases", false}, "pypi:pymongo": {"MongoDB", false}, "pypi:motor": {"MongoDB", false}, "pypi:beanie": {"Beanie", false},
	"pypi:mongoengine": {"MongoEngine", false}, "pypi:peewee": {"Peewee", false}, "pypi:tortoise": {"Tortoise ORM", false}, "pypi:pony": {"Pony ORM", false}, "pypi:django": {"Django", false},
	"pypi:clickhouse_connect": {"ClickHouse", false}, "pypi:clickhouse_driver": {"ClickHouse", false},
	"cargo:tokio_postgres": {"tokio-postgres", false}, "cargo:postgres": {"postgres", false}, "cargo:deadpool_postgres": {"deadpool-postgres", false}, "cargo:rusqlite": {"rusqlite", false}, "cargo:mysql": {"mysql", false},
	"cargo:mysql_async": {"mysql_async", false}, "cargo:mongodb": {"MongoDB", false}, "cargo:diesel": {"Diesel", false}, "cargo:diesel_async": {"Diesel", false}, "cargo:sea_orm": {"SeaORM", false},
}

// readClients are the libraries that take a driver of unreadClients and whose
// use is read, and @prisma's driver adapters.
func readClient(id string) bool {
	return id == "npm:drizzle-orm" || strings.HasPrefix(id, "npm:@prisma/") || id == "pypi:sqlalchemy" || id == "pypi:sqlmodel"
}

func externalID(name string) string {
	if registry, crate, ok := strings.Cut(name, ":"); ok && registry == "cargo" {
		return "cargo:" + strings.ReplaceAll(crate, "-", "_")
	}
	return name
}

// IsClient reports an external module, by the qualified name of its node, that
// sends queries no reader follows.
func IsClient(module string) bool {
	_, ok := unreadClients[externalID(module)]
	return ok
}

// UnreadClient is the name of the first library among a file's modules whose
// queries are not read, "" without one.
func UnreadClient(modules []string) string {
	read := false
	for _, m := range modules {
		read = read || readClient(externalID(m))
	}
	for _, m := range modules {
		if c, ok := unreadClients[externalID(m)]; ok && (!c.driver || !read) {
			return c.name
		}
	}
	return ""
}
