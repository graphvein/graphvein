package notread

import "strings"

// This file gives the framework table to the readers that ask about one
// library: which database libraries send queries nobody reads, and which HTTP
// clients are not read. One table answers both (ADR 0147).

// Client is a database library whose queries are not read. A driver counts
// only in a file that imports no library of ReadClient.
type Client struct {
	Name   string
	Driver bool
}

// DatabaseClients are the rows of the areas orm and queries by the name of
// their external node ("npm:knex", "pypi:peewee", "cargo:sea_orm").
var DatabaseClients = databaseClients()

func databaseClients() map[string]Client {
	out := map[string]Client{}
	for _, f := range Frameworks {
		if f.Area != AreaORM && f.Area != AreaQueries || strings.HasSuffix(f.Package, "*") || strings.Contains(f.Modules, "#") || isRead(f.Ecosystem, f.Package+"#queries") {
			continue
		}
		for _, m := range f.modules() {
			id := ""
			switch f.Ecosystem {
			case ecosystemNPM:
				id = "npm:" + m
			case ecosystemPython:
				top, _, _ := strings.Cut(m, ".")
				if id = "pypi:" + top; top == "sqlite3" {
					id = "python-stdlib:" + top
				}
			case ecosystemCargo:
				id = "cargo:" + strings.ReplaceAll(m, "-", "_")
			default:
				continue
			}
			out[id] = Client{f.Label, f.Driver}
		}
	}
	return out
}

// ReadClient reports a library, by the name of its external node, that takes a
// driver of the table and whose use of tables is read, and Prisma's driver
// adapters.
func ReadClient(id string) bool {
	return id == "npm:drizzle-orm" || strings.HasPrefix(id, "npm:@prisma/") || id == "pypi:sqlalchemy" || id == "pypi:sqlmodel"
}

// RequestLibraries are the npm HTTP clients of the table.
func RequestLibraries() []string {
	var out []string
	for _, f := range Frameworks {
		if f.Ecosystem == ecosystemNPM && f.Area == AreaRequests && f.Modules == "" {
			out = append(out, f.Package)
		}
	}
	return out
}
