package sqlalchemy

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

const auditDir = "../../../lang/python/testdata/sqlalchemy-audit"

type audit struct {
	SQLAlchemy   string            `json:"sqlalchemy"`
	CamelToSnake map[string]string `json:"camel_to_snake_case"`
	Constructors map[string][]struct {
		Name string `json:"name"`
		Kind string `json:"kind"`
	} `json:"constructors"`
	DBNames      map[string]string `json:"db_names"`
	TypeMap      map[string]string `json:"type_map"`
	GenericTypes []string          `json:"generic_types"`
}

func readAudits(t *testing.T) []audit {
	t.Helper()
	var out []audit
	for _, v := range oracleVersions {
		data, err := os.ReadFile(auditDir + "/sqlalchemy-" + v + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var a audit
		if err := json.Unmarshal(data, &a); err != nil {
			t.Fatal(err)
		}
		out = append(out, a)
	}
	return out
}

// TestSQLAlchemyAudit checks the front end's tables against the audited
// packages of both majors (scripts/oracle/sqlalchemy_audit.py): the
// annotation type map (SA-C1), the db.<Name> modules (SA-K3), the keyword
// classification of mapped_column and Column (SA-C5), the T1 and other
// type classes, and camel_to_snake_case (SA-N3).
func TestSQLAlchemyAudit(t *testing.T) {
	for _, a := range readAudits(t) {
		major := a.SQLAlchemy[:strings.LastIndex(a.SQLAlchemy, ".")]
		for key, cls := range a.TypeMap {
			switch key {
			case "builtins.NoneType", "enum.Enum", "typing.Literal":
				// None is never a column type alone; enum classes are
				// SA-C4, Literal[...] is refused (SA-C1).
				continue
			}
			got := annotationTypes[key]
			if got == "float" {
				got = map[string]string{"2.0": "Float", "2.1": "Double"}[major]
			}
			if got != cls {
				t.Errorf("%s: type map %s is %s, front end %q", a.SQLAlchemy, key, cls, got)
			}
		}
		for key := range annotationTypes {
			if _, ok := a.TypeMap[key]; !ok {
				t.Errorf("%s: front end maps %s, which the audited type map lacks", a.SQLAlchemy, key)
			}
		}
		for name, module := range dbNames {
			if a.DBNames[name] != module {
				t.Errorf("%s: db.%s resolves to %q, front end %s", a.SQLAlchemy, name, a.DBNames[name], module)
			}
		}
		for _, ctor := range []string{"mapped_column", "Column"} {
			for _, p := range a.Constructors[ctor] {
				if p.Kind != "keyword" {
					continue
				}
				if _, ok := columnKeywords[p.Name]; !ok {
					t.Errorf("%s: %s keyword %s is not classified", a.SQLAlchemy, ctor, p.Name)
				}
			}
		}
		generic := map[string]bool{}
		for _, g := range a.GenericTypes {
			generic["sqlalchemy."+g] = true
		}
		for name := range t1Classes {
			if strings.HasPrefix(name, "sqlalchemy.dialects.") {
				// postgresql dialect types: the oracle case t1b_postgresql
				// imports them from the audited release.
				continue
			}
			if !generic[name] {
				t.Errorf("%s: T1 class %s is not an audited generic type", a.SQLAlchemy, name)
			}
		}
		for name := range otherTypes {
			if strings.HasPrefix(name, "sqlalchemy.dialects.") {
				continue
			}
			if !generic[name] {
				t.Errorf("%s: type class %s is not an audited generic type", a.SQLAlchemy, name)
			}
		}
		for in, want := range a.CamelToSnake {
			if got := camelToSnake(in); got != want {
				t.Errorf("camel_to_snake_case(%q) = %q, front end %q", in, want, got)
			}
		}
	}
}

// extrasAudit is scripts/oracle/sqlalchemy_extras_audit.py's output: the
// audited external mixins and class decorators of SA-K4 at their pinned
// releases, under one SQLAlchemy release.
type extrasAudit struct {
	SQLAlchemy string `json:"sqlalchemy"`
	Mixins     map[string]struct {
		Package           string   `json:"package"`
		Version           string   `json:"version"`
		ImportError       string   `json:"import_error"`
		Names             []string `json:"names"`
		SQLAlchemyMembers []string `json:"sqlalchemy_members"`
		MappingDunders    []string `json:"mapping_dunders"`
		Metaclass         string   `json:"metaclass"`
		Bases             []string `json:"bases"`
	} `json:"mixins"`
	Decorators map[string]struct {
		Package     string `json:"package"`
		Version     string `json:"version"`
		ImportError string `json:"import_error"`
		Applied     map[string]struct {
			ReturnsClass bool     `json:"returns_class"`
			Changed      []string `json:"changed"`
		} `json:"applied"`
	} `json:"decorators"`
}

// TestSQLAlchemyExtrasAudit checks SA-K4's allowlists against the audit of
// both majors: every listed mixin is audited at each listed version, with
// exactly the names the list states, no SQLAlchemy member, no attribute
// declarative mapping reads, a plain metaclass and object as its only
// base; every listed decorator, applied bare and with literal field names,
// returns the class itself and changes only __repr__; an import failure
// the audit found under a major is the decorator's SA-P1 under that major,
// and no other major has one.
func TestSQLAlchemyExtrasAudit(t *testing.T) {
	for _, v := range oracleVersions {
		data, err := os.ReadFile(auditDir + "/extras-" + v + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var a extrasAudit
		if err := json.Unmarshal(data, &a); err != nil {
			t.Fatal(err)
		}
		if a.SQLAlchemy != v {
			t.Fatalf("extras-%s.json audits SQLAlchemy %s", v, a.SQLAlchemy)
		}
		saMajor := v[:strings.LastIndex(v, ".")]
		if len(a.Mixins) != len(auditedMixins) || len(a.Decorators) != len(auditedDecorators) {
			t.Errorf("%s: audit lists %d mixins and %d decorators, the code %d and %d", v, len(a.Mixins), len(a.Decorators), len(auditedMixins), len(auditedDecorators))
		}
		for name, want := range auditedMixins {
			got, ok := a.Mixins[name]
			switch {
			case !ok:
				t.Errorf("%s: mixin %s not audited", v, name)
				continue
			case got.ImportError != "":
				t.Errorf("%s: mixin %s does not import (%s)", v, name, got.ImportError)
				continue
			}
			if want.pkg != got.Package || !slices.Contains(want.versions, got.Version) || len(want.versions) != 1 {
				t.Errorf("%s: mixin %s audited as %s %s, listed for %s %v", v, name, got.Package, got.Version, want.pkg, want.versions)
			}
			if strings.Join(want.names, ",") != strings.Join(got.Names, ",") {
				t.Errorf("%s: mixin %s names %v, audit %v", v, name, want.names, got.Names)
			}
			if len(got.SQLAlchemyMembers) > 0 || len(got.MappingDunders) > 0 || got.Metaclass != "builtins.type" || strings.Join(got.Bases, ",") != "builtins.object" {
				t.Errorf("%s: mixin %s is not mapping-neutral: %+v", v, name, got)
			}
		}
		for name, want := range auditedDecorators {
			got, ok := a.Decorators[name]
			if !ok {
				t.Errorf("%s: decorator %s not audited", v, name)
				continue
			}
			if want.pkg != got.Package || !slices.Contains(want.versions, got.Version) || len(want.versions) != 1 {
				t.Errorf("%s: decorator %s audited as %s %s, listed for %s %v", v, name, got.Package, got.Version, want.pkg, want.versions)
			}
			if got.ImportError != "" {
				if want.failsOn[saMajor] == "" {
					t.Errorf("%s: decorator %s does not import (%s), but no SA-P1 is listed for %s", v, name, got.ImportError, saMajor)
				}
				continue
			}
			if want.failsOn[saMajor] != "" {
				t.Errorf("%s: decorator %s imports, but SA-P1 is listed for %s", v, name, saMajor)
			}
			for _, form := range []string{"bare", "fields"} {
				r, ok := got.Applied[form]
				if !ok || !r.ReturnsClass || strings.Join(r.Changed, ",") != "__repr__" {
					t.Errorf("%s: decorator %s %s: %+v", v, name, form, r)
				}
			}
		}
	}
}
