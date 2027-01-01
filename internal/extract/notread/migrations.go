package notread

import (
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/javabuild"
)

// Labels of SQL files that create tables and that no reader reads.
const (
	SQLMigrations = "SQL migrations"
	SQLScripts    = "SQL scripts"
)

// MigrationRows are the rows of the table "Found in SQL files", in order.
var MigrationRows = []string{"FN-Q1", "FN-Q2", "FN-Q3", "FN-Q4", "FN-QU"}

// sqlTool is a migration tool whose SQL files are known by a comment each of
// them needs, or by names that say so once a manifest declares the tool.
type sqlTool struct {
	label string
	// comment is in every migration of the tool and of no other (FN-Q1).
	comment *regexp.Regexp
	// name are the file names of a tool that the manifest must declare
	// (FN-Q2): ecosystem and package.
	name               *regexp.Regexp
	ecosystem, declare string
}

var (
	pairName     = regexp.MustCompile(`(?i)^\d+_.*\.(up|down)\.sql$`)
	flywayName   = regexp.MustCompile(`^([VU]\d+([._]\d+)*__|R__).+\.sql$`)
	numberName   = regexp.MustCompile(`(?i)^\d+([._-].*)?\.sql$`)
	sqlxName     = regexp.MustCompile(`^\d+_.*\.sql$`)
	refineName   = regexp.MustCompile(`^[VU]\d+__.+\.sql$`)
	migrateDir   = regexp.MustCompile(`(?i)(^|[-_.])migrat(ion|ions|e)$`)
	tableDDL     = regexp.MustCompile(`(?im)^[ \t]*create[ \t]+(?:unlogged[ \t]+)?table\b`)
	migrateDDL   = regexp.MustCompile(`(?im)^[ \t]*(?:create|alter|drop)[ \t]+(?:or[ \t]+replace[ \t]+)?(?:unlogged[ \t]+|unique[ \t]+|materialized[ \t]+)?(?:table|index|view|type|schema|extension|function|trigger|sequence|policy|database)\b`)
	notProduct   = regexp.MustCompile(`(?i)^(seeds?|seeders?|seeding|fixtures?|examples?|samples?|demos?|tests?|__tests__|testdata|testing|specs?|e2e|vendor|vendored|third_party|node_modules|docs?)$`)
	seedName     = regexp.MustCompile(`(?i)(^|[-_.])(seeds?|fixtures?|testdata|test[-_]data)([-_.]|$)`)
	sqlFileTools = []sqlTool{
		{label: "goose", comment: regexp.MustCompile(`(?im)^[ \t]*--[ \t]*\+goose[ \t]+(up|down)\b`)},
		{label: "sql-migrate", comment: regexp.MustCompile(`(?im)^[ \t]*--[ \t]*\+migrate[ \t]+(up|down)\b`)},
		{label: "dbmate", comment: regexp.MustCompile(`(?im)^[ \t]*--[ \t]*migrate:up\b`)},
		{label: "golang-migrate", name: pairName, ecosystem: ecosystemGo, declare: "github.com/golang-migrate/migrate"},
		{label: "Flyway", name: flywayName, ecosystem: ecosystemMaven, declare: "org.flywaydb:flyway-core"},
		{label: "node-pg-migrate", name: numberName, ecosystem: ecosystemNPM, declare: "node-pg-migrate"},
		{label: "Refinery", name: refineName, ecosystem: ecosystemCargo, declare: "refinery"},
		{label: "sqlx", name: sqlxName, ecosystem: ecosystemCargo, declare: "sqlx"},
	}
)

// LinkMigrations returns the SQL files that create or change tables and that
// no reader read, with one info diagnostic per file (rows FN-Q1 to FN-Q4). It
// claims no table. read are the folders whose files a reader read or already
// names.
func LinkMigrations(sources map[string][]byte, read map[string]bool) ([]contract.Diagnostic, map[string][]Entry) {
	folders := map[string][]string{}
	for file := range sources {
		dir, base := path.Split(file)
		dir = path.Clean(dir)
		if !strings.EqualFold(path.Ext(base), ".sql") {
			continue
		}
		if !productSQL(file) {
			tag("FN-QU")
			continue
		}
		if read[dir] || base == "migration.sql" || base == "up.sql" || base == "down.sql" ||
			sources[path.Join(dir, "meta/_journal.json")] != nil {
			// The last ones are of Prisma, Diesel and Drizzle: the Schema page
			// names them with their models.
			continue
		}
		folders[dir] = append(folders[dir], base)
	}
	if len(folders) == 0 {
		return nil, map[string][]Entry{}
	}
	declares := declaredTools(sources)
	entries := map[string][]Entry{}
	var diags []contract.Diagnostic
	for dir, names := range folders {
		sort.Strings(names)
		label, files := migrationFolder(dir, names, sources, declares)
		for _, name := range files {
			file := path.Join(dir, name)
			entries[file] = []Entry{{Package: ".sql", Framework: label, Area: AreaMigrations, Evidence: EvidenceCode}}
			what := "a migration (" + label + ")"
			switch label {
			case SQLMigrations:
				what = "an SQL migration"
			case SQLScripts:
				what = "an SQL script that creates tables"
			}
			diags = append(diags, contract.Diagnostic{Type: "diagnostic", File: file, Severity: "info", Code: Code,
				Message: file + " is " + what + ". Graphvein doesn't read it, so what it creates isn't shown."})
		}
	}
	sort.Slice(diags, func(i, j int) bool { return diags[i].File < diags[j].File })
	return diags, entries
}

// productSQL leaves out seeds, tests, examples, documentation and the code of
// others (row FN-QU).
func productSQL(file string) bool {
	parts := strings.Split(file, "/")
	return !slices.ContainsFunc(parts[:len(parts)-1], notProduct.MatchString) && !seedName.MatchString(strings.TrimSuffix(parts[len(parts)-1], path.Ext(file)))
}

// migrationFolder names the SQL files of one folder: every one of a folder of
// migrations, else those that create a table.
func migrationFolder(dir string, names []string, sources map[string][]byte, declares map[string]map[string]bool) (string, []string) {
	has := func(re *regexp.Regexp) bool {
		return slices.ContainsFunc(names, func(n string) bool { return re.Match(sources[path.Join(dir, n)]) })
	}
	named := func(re *regexp.Regexp) bool { return slices.ContainsFunc(names, re.MatchString) }
	for _, t := range sqlFileTools {
		if t.comment != nil && has(t.comment) {
			tag("FN-Q1")
			return t.label, names
		}
	}
	if has(migrateDDL) {
		var tools []string
		for _, t := range sqlFileTools {
			if t.name != nil && named(t.name) && declaredAbove(declares, t.label, dir) {
				tools = append(tools, t.label)
			}
		}
		if len(tools) == 1 {
			tag("FN-Q2")
			return tools[0], names
		}
		if named(pairName) || named(flywayName) || slices.ContainsFunc(strings.Split(dir, "/"), migrateDir.MatchString) {
			tag("FN-Q3")
			return SQLMigrations, names
		}
	}
	var scripts []string
	for _, n := range names {
		if tableDDL.Match(sources[path.Join(dir, n)]) {
			tag("FN-Q4")
			scripts = append(scripts, n)
		}
	}
	if len(scripts) == 0 {
		tag("FN-QU")
	}
	return SQLScripts, scripts
}

// declaredTools are the folders of the manifests that declare each tool.
func declaredTools(sources map[string][]byte) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	builds := javabuild.Read(sources)
	for file, source := range sources {
		ecosystem, names, _, ok := declared(file, string(source), builds)
		if !ok {
			continue
		}
		for _, t := range sqlFileTools {
			if t.ecosystem != ecosystem || t.name == nil || !slices.ContainsFunc(names, func(n string) bool { return matches(ecosystem, t.declare, n) }) {
				continue
			}
			if out[t.label] == nil {
				out[t.label] = map[string]bool{}
			}
			out[t.label][path.Dir(file)] = true
		}
	}
	return out
}

func declaredAbove(declares map[string]map[string]bool, label, dir string) bool {
	for ; ; dir = path.Dir(dir) {
		if declares[label][dir] {
			return true
		}
		if dir == "." || dir == "/" {
			return false
		}
	}
}
