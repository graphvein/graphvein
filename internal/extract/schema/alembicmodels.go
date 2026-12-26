package schema

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/cargotoml"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// codeModelInRevision names the models of an Alembic revision (row SA-R1).
const codeModelInRevision = "schema_model_in_revision"

// alembicLocations are the directories that hold revisions as the
// repository's Alembic settings name them: script_location and
// version_locations of an alembic.ini's [alembic] section or of a
// pyproject.toml's [tool.alembic] table (Alembic 1.16). packaged holds the
// package:path form as the path below any directory that ends in the
// package's.
func alembicLocations(sources map[string][]byte) (dirs, packaged []string) {
	add := func(value, here string) {
		value, ok := iniValue(strings.TrimSpace(value), "/"+here)
		if !ok || value == "" {
			return
		}
		if pkg, below, ok := strings.Cut(value, ":"); ok {
			if pkg != "" && below != "" && !strings.ContainsAny(pkg, "/\\") {
				packaged = append(packaged, path.Join(strings.ReplaceAll(pkg, ".", "/"), below))
			}
			return
		}
		if strings.HasPrefix(value, "/") {
			value = strings.TrimPrefix(path.Clean(value), "/")
		} else {
			value = path.Join(here, value)
		}
		if value != ".." && !strings.HasPrefix(value, "../") {
			dirs = append(dirs, value)
		}
	}
	for p, src := range sources {
		here := path.Dir(p)
		switch path.Base(p) {
		case "alembic.ini":
			if set := alembicFromIni(p, src); set == nil {
				continue
			} else if set.flaskMigrate {
				dirs = append(dirs, here)
				continue
			}
			options, _ := iniSection(src, "alembic")
			add(options["script_location"], here)
			// The separator may be the system's path separator.
			versions := strings.ReplaceAll(options["version_locations"], ":%(here)s", " %(here)s")
			for _, v := range strings.FieldsFunc(versions, func(r rune) bool { return strings.ContainsRune(" \n\t,;", r) }) {
				add(v, here)
			}
		case "pyproject.toml":
			doc, err := cargotoml.Parse(string(src))
			if err != nil {
				continue
			}
			tool, _ := doc["tool"].(cargotoml.Table)
			settings, _ := tool["alembic"].(cargotoml.Table)
			if v, ok := settings["script_location"].(string); ok {
				add(v, here)
			}
			list, _ := settings["version_locations"].([]any)
			for _, v := range list {
				if v, ok := v.(string); ok {
					add(v, here)
				}
			}
		}
	}
	return dirs, packaged
}

// alembicRevisionFiles are the revision files of every script directory the
// repository's settings name, whether or not the set is read: the Python
// files below the directory that import alembic and assign `revision` at
// module level.
func alembicRevisionFiles(sources map[string][]byte, python map[string]facts.Facts) []string {
	dirs, packaged := alembicLocations(sources)
	if len(dirs) == 0 && len(packaged) == 0 {
		return nil
	}
	var out []string
	for file, f := range python {
		if f.Python == nil || f.Python.Alembic == nil || !alembicRevisionFile(path.Base(file)) {
			continue
		}
		named := false
		for _, b := range f.Python.Alembic.Bindings {
			named = named || b.Name == "revision"
		}
		if !named {
			continue
		}
		below := func(dir string) bool { return dir == "." || strings.HasPrefix(file, dir+"/") }
		inPackage := func(dir string) bool { return strings.Contains("/"+file, "/"+dir+"/") }
		if slices.ContainsFunc(dirs, below) || slices.ContainsFunc(packaged, inPackage) {
			out = append(out, file)
		}
	}
	sort.Strings(out)
	return out
}

// WithoutRevisionModels is row SA-R1: the Python facts without the model
// syntax of Alembic revision files. A revision that needs a model defines
// its own copy, as the table was at that revision: it is no table of
// today's schema and its queries run once, with the migration. One
// diagnostic per file names what was left out.
func WithoutRevisionModels(sources map[string][]byte, python map[string]facts.Facts) (map[string]facts.Facts, []contract.Diagnostic) {
	out, cloned := python, false
	var diags []contract.Diagnostic
	for _, file := range alembicRevisionFiles(sources, python) {
		f := python[file]
		if f.Python.Models == nil {
			continue
		}
		if names := revisionModels(f.Python.Models); len(names) > 0 {
			shown, more := names, ""
			if len(shown) > 5 {
				shown, more = names[:5], fmt.Sprintf(" and %d more", len(names)-5)
			}
			diags = append(diags, contract.Diagnostic{Type: "diagnostic", File: file, Severity: "info", Code: codeModelInRevision,
				Message: "This Alembic revision defines models for its own use, which are not shown as part of today's schema: " + strings.Join(shown, ", ") + more})
		}
		if !cloned {
			out, cloned = maps.Clone(python), true
		}
		p := *f.Python
		p.Models = nil
		f.Python = &p
		out[file] = f
	}
	return out, diags
}

// revisionModels names the classes with a table name and the Table calls
// of a revision.
func revisionModels(m *facts.PythonModels) []string {
	var names []string
	for _, c := range m.Classes {
		for _, member := range c.Members {
			if member.Name == "__tablename__" {
				names = append(names, c.Name)
				break
			}
		}
	}
	for _, t := range m.Tables {
		name := t.Binding
		if len(t.Call.Args) > 0 && t.Call.Args[0].LitKind == "str" {
			name = t.Call.Args[0].Literal
		}
		if name != "" {
			names = append(names, name)
		}
	}
	return names
}
