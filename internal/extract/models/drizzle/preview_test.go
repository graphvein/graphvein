package drizzle

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/models/modeltest"
)

const previewDir = "../../../../testdata/fixtures/drizzle-preview"

// TestPreview compares what is claimed for a preview of Drizzle 1.0 with the
// databases that the real drizzle-kit 1.0.0-rc.5 creates from the fixture
// (scripts/oracle/drizzle_preview.sh): tables, columns, types, nullability,
// defaults, keys. A name that drizzle-kit makes up is not claimed (row DR-K4).
func TestPreview(t *testing.T) {
	sources := map[string]string{}
	err := filepath.WalkDir(previewDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(previewDir, p)
		if rel = filepath.ToSlash(rel); strings.HasPrefix(rel, "oracle/") {
			return nil
		}
		data, err := os.ReadFile(p)
		sources[rel] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	in := input(t, sources)
	tags := modeltest.NewTags()
	in.Tag = tags.Tag
	nodes, _, diags := Link(in)
	if !tags.Rows["DR-K4"] || !tags.Forms["DR-K1/`Drizzle.Schema`"] {
		t.Error("the fixture does not reach DR-K4 and Drizzle.Schema")
	}
	type column struct {
		kind, value, state string
		nullable           bool
	}
	columns, tables := map[string]column{}, map[string]map[string]any{}
	missing := []string{}
	for _, n := range nodes {
		a := n.Attributes
		dir, _, _ := strings.Cut(n.File, "/")
		if n.Kind == "table" {
			tables[dir+" "+a["name"].(string)] = a
			continue
		}
		if n.Kind != "column" {
			continue
		}
		owner := strings.TrimPrefix(n.Identity, "column:")
		owner = owner[strings.Index(owner, "#")+1:]
		owner, _, _ = strings.Cut(owner, ".")
		name, _ := a["name"].(string)
		if a["state"] == "unknown" {
			missing = append(missing, dir+" "+owner+"."+name)
			continue
		}
		c := column{}
		c.kind, _ = a["type"].(string)
		c.nullable, _ = a["nullable"].(bool)
		c.state, _ = a["default"].(string)
		c.value, _ = a["default_expression"].(string)
		columns[dir+" "+owner+"."+name] = c
	}
	// A project that sets casing: the columns whose names it would change are not
	// known.
	slices.Sort(missing)
	if !slices.Equal(missing, []string{"cased people.firstName", "client guests.firstName"}) {
		t.Errorf("columns that are not known: %v", missing)
	}
	cast := regexp.MustCompile(`::[a-z ]+(\[\])?$`)
	seen := 0
	for _, part := range []string{"relay", "app"} {
		data, err := os.ReadFile(filepath.Join(previewDir, "oracle", part+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var oracle struct {
			Columns, Constraints, Indexes [][]any
		}
		if err := json.Unmarshal(data, &oracle); err != nil {
			t.Fatal(err)
		}
		real := map[string]bool{}
		for _, c := range oracle.Columns {
			key := part + " " + c[0].(string) + "." + c[1].(string)
			got, ok := columns[key]
			if !ok {
				t.Errorf("%s is not claimed", key)
				continue
			}
			seen++
			if got.kind != c[2].(string) || got.nullable == c[3].(bool) && !(part == "app" && c[5] == true) {
				t.Errorf("%s: claimed %+v, the database has %v", key, got, c)
			}
			value, _ := c[4].(string)
			if got.state != "" && (got.state == "absent") != (value == "") {
				t.Errorf("%s: claimed default %q, the database has %q", key, got.state, value)
			}
			if got.value != "" && !strings.HasPrefix(value, "nextval(") && cast.ReplaceAllString(got.value, "") != cast.ReplaceAllString(value, "") {
				t.Errorf("%s: claimed default %q, the database has %q", key, got.value, value)
			}
		}
		for _, list := range [][][]any{oracle.Constraints, oracle.Indexes} {
			for _, x := range list {
				name := x[1]
				if len(x) == 4 {
					name = x[2]
				}
				real[x[0].(string)+" "+name.(string)] = true
			}
		}
		for key, a := range tables {
			dir, name, _ := strings.Cut(key, " ")
			if dir != part {
				continue
			}
			for _, list := range []string{"indexes", "unique_constraints", "check_constraints"} {
				entries, _ := a[list].([]map[string]any)
				for _, e := range entries {
					if n, ok := e["name"].(string); ok && !real[name+" "+n] {
						t.Errorf("%s: %s %q is claimed; the database has no such name", key, list, n)
					}
				}
			}
			if n, ok := a["primary_key_name"].(string); ok {
				t.Errorf("%s: the made up name %q of the primary key is claimed", key, n)
			}
		}
	}
	if seen != len(columns)-4 { // id and last_name of the two projects with casing
		t.Errorf("%d columns compared, %d claimed", seen, len(columns))
	}
	if t.Failed() {
		for _, d := range diagLines(diags) {
			t.Log(d)
		}
		for k, a := range tables {
			data, _ := json.Marshal(a)
			t.Logf("%s %s", k, data)
		}
	}
}

// TestPreviewVersions covers which versions are read (row DR-K1).
func TestPreviewVersions(t *testing.T) {
	for _, tc := range []struct {
		orm, kit         string
		preview, refused bool
	}{
		{"0.45.1", "0.31.8", false, false},
		{"1.0.0-rc.5", "1.0.0-rc.5", true, false},
		{"1.0.0-beta.2", "1.0.0-beta.2", true, false},
		{"1.0.0-rc.5", "0.31.8", false, true},
		{"1.0.0", "1.0.0", false, true},
		{"1.1.0-rc.1", "1.1.0-rc.1", false, true},
		{"2.0.0", "1.0.0", false, true},
	} {
		lock := `{"lockfileVersion":3,"packages":{"":{},"node_modules/drizzle-orm":{"version":"` + tc.orm + `"},"node_modules/drizzle-kit":{"version":"` + tc.kit + `"}}}`
		pkgs, _ := Discover(input(t, map[string]string{"package.json": `{"dependencies":{"drizzle-orm":"` + tc.orm + `","drizzle-kit":"` + tc.kit + `"}}`, "package-lock.json": lock}))
		if len(pkgs) != 1 || pkgs[0].Preview != tc.preview || (pkgs[0].Refused != "") != tc.refused {
			t.Errorf("%s with %s: %+v", tc.orm, tc.kit, pkgs)
		}
	}
}

// TestPreviewCaseBuilders: a table of a builder that converts names is said, not
// left out in silence.
func TestPreviewCaseBuilders(t *testing.T) {
	nodes, _, diags := Link(input(t, map[string]string{
		"package.json":      `{"dependencies":{"drizzle-orm":"1.0.0-rc.5","drizzle-kit":"1.0.0-rc.5"}}`,
		"package-lock.json": `{"lockfileVersion":3,"packages":{"":{},"node_modules/drizzle-orm":{"version":"1.0.0-rc.5"},"node_modules/drizzle-kit":{"version":"1.0.0-rc.5"}}}`,
		"drizzle.config.ts": `export default { schema: "./s.ts", dialect: "postgresql" };`,
		"s.ts":              `import { snakeCase, text } from "drizzle-orm/pg-core"; export const users = snakeCase.table("users", { firstName: text() });`,
	}))
	if len(nodes) != 0 || !hasDiag(diags, codeUnread, "s.ts", "users: snakeCase.table is not read") {
		t.Errorf("%d records, %v", len(nodes), diagLines(diags))
	}
}
