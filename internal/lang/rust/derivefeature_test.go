package rust

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/cargotoml"
)

// deriveFeatureRowID matches a row of the derive feature table of
// docs/lang/rust-method-calls.md (T113 Revision 1).
var deriveFeatureRowID = regexp.MustCompile("^\\| (DF-[0-9D]+) \\|")

// TestRustDeriveFeatureRows checks the derive feature rows of T113
// Revision 1 (review finding F2) on small packages: a bare clap derive
// name claims only when the package's own manifest enables clap's `derive`
// feature in every build. Each case names the row it reaches, and the
// cases reach every row of the document's table.
func TestRustDeriveFeatureRows(t *testing.T) {
	const lock = `version = 4

[[package]]
name = "a"
version = "0.1.0"
dependencies = [
 "clap",
 "clap_derive",
]

[[package]]
name = "clap"
version = "CLAPV"
source = "registry+https://github.com/rust-lang/crates.io-index"
dependencies = [
 "clap_derive",
]

[[package]]
name = "clap_derive"
version = "4.6.9"
source = "registry+https://github.com/rust-lang/crates.io-index"
`
	const body = `
#[derive(DERIVE)]
#[command(name = "x")]
pub struct Cli {}

impl Cli {
    pub fn c1(&self) -> u8 {
        1
    }
}

pub fn call(c: &Cli) -> u8 {
    c.c1()
}
`
	src := func(use, derive string) string {
		return use + strings.ReplaceAll(body, "DERIVE", derive)
	}
	cases := []struct {
		name, row, deps, clapv, file, source string
		claimed                              bool
	}{
		{"defining crate", "DF-1", `clap = "4"` + "\n" + `clap_derive = "4"`, "4.6.9", "src/lib.rs", src("use clap_derive::Parser;\n", "Parser"), true},
		{"path form", "DF-2", `clap = "4"`, "4.6.9", "src/lib.rs", src("", "clap::Parser"), true},
		{"clap version not read", "DF-3", `clap = { version = "4", features = ["derive"] }`, "4.6.8", "src/lib.rs", src("use clap::Parser;\n", "Parser"), false},
		{"path form, clap version not read", "DF-3", `clap = "4"`, "4.6.8", "src/lib.rs", src("", "clap::Parser"), false},
		{"features", "DF-4", `clap = { version = "4", features = ["derive"] }`, "4.6.9", "src/lib.rs", src("use clap::Parser;\n", "Parser"), true},
		{"features, renamed", "DF-4", `cli = { package = "clap", version = "4", features = ["derive"] }`, "4.6.9", "src/lib.rs", src("use cli::Parser;\n", "Parser"), true},
		{"workspace entry", "DF-5", "clap = { workspace = true }\n\n[workspace]\n\n[workspace.dependencies]\nclap = { version = \"4\", features = [\"derive\"] }", "4.6.9", "src/lib.rs", src("use clap::Parser;\n", "Parser"), true},
		{"member features", "DF-5", "clap = { workspace = true, features = [\"derive\"] }\n\n[workspace]\n\n[workspace.dependencies]\nclap = \"4\"", "4.6.9", "src/lib.rs", src("use clap::Parser;\n", "Parser"), true},
		{"member default-features", "DF-8", "clap = { workspace = true, default-features = false, public = true }\n\n[workspace]\n\n[workspace.dependencies]\nclap = { version = \"4\", features = [\"derive\"] }", "4.6.9", "src/lib.rs", src("use clap::Parser;\n", "Parser"), true},
		{"member key cargo ignores", "DF-9", "clap = { workspace = true, version = \"4\" }\n\n[workspace]\n\n[workspace.dependencies]\nclap = { version = \"4\", features = [\"derive\"] }", "4.6.9", "src/lib.rs", src("use clap::Parser;\n", "Parser"), false},
		{"member package ignored", "DF-D", "x = { workspace = true, package = \"clap\", features = [\"derive\"] }\nclap = \"4\"\n\n[workspace]\n\n[workspace.dependencies]\nx = { version = \"1\", package = \"other\" }", "4.6.9", "src/lib.rs", src("use clap::Parser;\n", "Parser"), false},
		{"self path, features", "DF-4", `clap = { version = "4", features = ["derive"] }`, "4.6.9", "src/lib.rs", src("use clap::Parser;\n", "self::Parser"), true},
		{"self path", "DF-D", `clap = "4"`, "4.6.9", "src/lib.rs", src("use clap::Parser;\n", "self::Parser"), false},
		{"module re-export", "DF-D", `clap = "4"`, "4.6.9", "src/lib.rs", src("mod cli {\n    pub use clap::Parser;\n}\n", "cli::Parser"), false},
		{"module re-export, features", "DF-4", `clap = { version = "4", features = ["derive"] }`, "4.6.9", "src/lib.rs", src("mod cli {\n    pub use clap::Parser;\n}\n", "cli::Parser"), true},
		{"absolute path form", "DF-2", `clap = "4"`, "4.6.9", "src/lib.rs", src("", "::clap::Parser"), true},
		{"path form, local module named clap", "DF-D", `clap = "4"`, "4.6.9", "src/lib.rs", src("mod clap {\n    pub use ::clap::Parser;\n}\n", "clap::Parser"), false},
		{"optional", "DF-6", `clap = { version = "4", features = ["derive"], optional = true }`, "4.6.9", "src/lib.rs", src("use clap::Parser;\n", "Parser"), false},
		{"build script", "DF-7", `clap = { version = "4", features = ["derive"] }` + "\n\n[build-dependencies]\n" + `clap = { version = "4", features = ["derive"] }`, "4.6.9", "build.rs", src("use clap::Parser;\nfn main() {}\n", "Parser"), false},
		{"build script, defining crate", "DF-1", `clap_derive = "4"` + "\n\n[build-dependencies]\n" + `clap_derive = "4"`, "4.6.9", "build.rs", src("use clap_derive::Parser;\nfn main() {}\n", "Parser"), true},
		{"version string", "DF-D", `clap = "4"`, "4.6.9", "src/lib.rs", src("use clap::Parser;\n", "Parser"), false},
		{"other features", "DF-D", `clap = { version = "4", features = ["env"] }`, "4.6.9", "src/lib.rs", src("use clap::Parser;\n", "Parser"), false},
		{"package feature", "DF-D", "clap = \"4\"\n\n[features]\ndefault = [\"clap/derive\"]", "4.6.9", "src/lib.rs", src("use clap::Parser;\n", "Parser"), false},
		{"default feature through an own feature (the method-call rules refuse; the entry pass reads it under EA-7)", "DF-10", "clap = \"4\"\n\n[features]\ndefault = [\"cli\"]\ncli = [\"clap/derive\"]", "4.6.9", "src/lib.rs", src("use clap::Parser;\n", "Parser"), false},
		{"target table", "DF-D", "clap = \"4\"\n\n[target.'cfg(unix)'.dependencies]\nclap = { version = \"4\", features = [\"derive\"] }", "4.6.9", "src/lib.rs", src("use clap::Parser;\n", "Parser"), false},
		{"dev table", "DF-D", "clap = \"4\"\n\n[dev-dependencies]\nclap = { version = \"4\", features = [\"derive\"] }", "4.6.9", "src/lib.rs", src("use clap::Parser;\n", "Parser"), false},
	}
	reached := map[string]bool{}
	for _, c := range cases {
		reached[c.row] = true
		root := t.TempDir()
		files := map[string]string{
			"Cargo.toml": "[package]\nname = \"a\"\nversion = \"0.1.0\"\nedition = \"2021\"\n\n[dependencies]\n" + c.deps + "\n",
			"Cargo.lock": strings.ReplaceAll(lock, "CLAPV", c.clapv),
			c.file:       c.source,
		}
		if c.file == "build.rs" {
			files["src/lib.rs"] = "pub fn f() {}\n"
		}
		for name, content := range files {
			p := filepath.Join(root, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		claimed := false
		for _, e := range runStructure(t, root).edges {
			claimed = claimed || e.Kind == "calls" && strings.HasSuffix(e.Target, "#Cli.c1")
		}
		if claimed != c.claimed {
			t.Errorf("%s (%s): claimed %v, want %v", c.name, c.row, claimed, c.claimed)
		}
	}
	data, err := os.ReadFile(methodDoc)
	if err != nil {
		t.Fatal(err)
	}
	var doc, code []string
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		if m := deriveFeatureRowID.FindStringSubmatch(line); m != nil {
			doc = append(doc, m[1])
		}
	}
	for r := range reached {
		code = append(code, r)
	}
	sort.Strings(doc)
	sort.Strings(code)
	if strings.Join(doc, " ") != strings.Join(code, " ") {
		t.Errorf("document rows %v, rows the cases reach %v", doc, code)
	}
}

// TestDeriveFeature checks the manifest reading of rows DF-4 to DF-6,
// DF-8, DF-9 and DF-D (T113 Revisions 1 and 2) and the row each form
// reaches.
func TestDeriveFeature(t *testing.T) {
	ws := `[workspace.dependencies]
clap = { version = "4", features = ["derive"] }
plain = "4"
renamed = { package = "clap", version = "4", features = ["derive"] }
`
	wsTable, err := cargotoml.Parse(ws)
	if err != nil {
		t.Fatal(err)
	}
	wsDeps := wsTable["workspace"].(cargotoml.Table)["dependencies"].(cargotoml.Table)
	cases := []struct {
		deps, row string
	}{
		{`clap = { version = "4", features = ["derive"] }`, "DF-4"},
		{`clap = { version = "4", features = ["derive"], optional = false }`, "DF-4"},
		{`c = { package = "clap", version = "4", features = ["derive"] }`, "DF-4"},
		{"[dependencies.clap]\nversion = \"4\"\nfeatures = [\"derive\"]", "DF-4"},
		{`clap = { workspace = true }`, "DF-5"},
		{`renamed = { workspace = true }`, "DF-5"},
		{`clap = { workspace = true, optional = false }`, "DF-5"},
		{`clap = { workspace = true, default-features = true }`, "DF-8"},
		{`clap = { workspace = true, default_features = false }`, "DF-8"},
		{`clap = { workspace = true, public = false }`, "DF-8"},
		{`clap = { workspace = true, default-features = "no" }`, "DF-9"},
		{`clap = { workspace = true, features = "derive" }`, "DF-9"},
		{`clap = { workspace = true, version = "4" }`, "DF-9"},
		{`clap = { workspace = true, package = "clap" }`, "DF-9"},
		{`clap = { workspace = true, path = "vendor/clap" }`, "DF-9"},
		{`clap = { workspace = true, git = "https://example.invalid/clap" }`, "DF-9"},
		{`clap = { workspace = true, registry = "other" }`, "DF-9"},
		{`plain = { workspace = true, package = "clap", features = ["derive"] }`, "DF-D"},
		{`clap = { workspace = "true", features = ["derive"] }`, "DF-D"},
		{`plain = { workspace = true, features = ["derive"] }`, "DF-D"},
		{`clap = { version = "4", features = ["derive"], optional = true }`, "DF-6"},
		{`clap = { workspace = true, optional = true }`, "DF-6"},
		{`clap = "4"`, "DF-D"},
		{`clap = { version = "4" }`, "DF-D"},
		{`clap = { version = "4", features = "derive" }`, "DF-D"},
		{`clap = { version = "4", features = [1] }`, "DF-D"},
		{`clap = { version = "4", features = ["derive"] }` + "\n" + `c = { package = "clap", version = "3" }`, "DF-D"},
		{`clap = { version = "4", package = 1 }`, "DF-D"},
		{`clap = { workspace = false, features = ["derive"] }`, "DF-D"},
		{`missing = { workspace = true }`, "DF-D"},
		{`other = { version = "1", features = ["derive"] }`, "DF-D"},
	}
	for _, c := range cases {
		deps := c.deps
		if !strings.HasPrefix(deps, "[") {
			deps = "[dependencies]\n" + deps
		}
		pkg, err := cargotoml.Parse(deps + "\n")
		if err != nil {
			t.Fatalf("%s: %v", c.deps, err)
		}
		row, on := deriveFeature(pkg, wsDeps, "clap", []string{"derive"})
		if row != c.row || on != (c.row == "DF-4" || c.row == "DF-5" || c.row == "DF-8") {
			t.Errorf("%q: row %s on %v, want %s", c.deps, row, on, c.row)
		}
	}
}

// TestDependencyRequirementInherited checks row CA-7's reading of a
// `workspace = true` entry (T113 Revision 2, review finding G2): the
// requirement and the package come from the workspace entry alone, and a
// member key cargo ignores or rejects there refuses.
func TestDependencyRequirementInherited(t *testing.T) {
	ws, err := cargotoml.Parse("[workspace.dependencies]\nx = { version = \"=4.6.9\", package = \"fakeclap\" }\nclap = \"4\"\n")
	if err != nil {
		t.Fatal(err)
	}
	wsDeps := ws["workspace"].(cargotoml.Table)["dependencies"].(cargotoml.Table)
	cases := []struct {
		entry, req, name string
		ok               bool
	}{
		{`x = { workspace = true }`, "=4.6.9", "fakeclap", true},
		{`x = { workspace = true, features = ["derive"], optional = true, default-features = false, public = true }`, "=4.6.9", "fakeclap", true},
		{`x = { workspace = true, package = "clap" }`, "=4.6.9", "fakeclap", false},
		{`x = { workspace = true, version = "4" }`, "=4.6.9", "fakeclap", false},
		{`x = { workspace = true, git = "https://example.invalid/x" }`, "=4.6.9", "fakeclap", false},
		{`clap = { workspace = true }`, "4", "clap", true},
		{`y = { workspace = true }`, "", "", false},
		{`x = { workspace = false, package = "clap" }`, "", "clap", false},
		{`x = { version = "4", package = "clap" }`, "4", "clap", true},
	}
	for _, c := range cases {
		pkg, err := cargotoml.Parse("[dependencies]\n" + c.entry + "\n")
		if err != nil {
			t.Fatalf("%s: %v", c.entry, err)
		}
		for key, v := range pkg["dependencies"].(cargotoml.Table) {
			req, name, ok := dependencyRequirement(key, v, wsDeps)
			if req != c.req && c.ok || name != c.name || ok != c.ok {
				t.Errorf("%s: %q %q %v, want %q %q %v", c.entry, req, name, ok, c.req, c.name, c.ok)
			}
		}
	}
}

// TestRustDeriveThroughOtherPackage checks T113 Revision 2's rule that a
// derive name reached through another package's re-export of clap's
// `Parser` is refused even when the importing package proves the feature:
// the other package's `use` names its own clap dependency, which may be
// another version built with other features. The same name imported from
// clap directly is kept.
func TestRustDeriveThroughOtherPackage(t *testing.T) {
	const lock = `version = 4

[[package]]
name = "a"
version = "0.1.0"
dependencies = [
 "b",
 "clap",
]

[[package]]
name = "b"
version = "0.1.0"
dependencies = [
 "clap",
]

[[package]]
name = "clap"
version = "4.6.9"
source = "registry+https://github.com/rust-lang/crates.io-index"
dependencies = [
 "clap_derive",
]

[[package]]
name = "clap_derive"
version = "4.6.9"
source = "registry+https://github.com/rust-lang/crates.io-index"
`
	const body = `
#[derive(Parser)]
#[command(name = "x")]
pub struct Cli {}

impl Cli {
    pub fn c1(&self) -> u8 {
        1
    }
}

pub fn call(c: &Cli) -> u8 {
    c.c1()
}
`
	for _, c := range []struct {
		use     string
		claimed bool
	}{
		{"use b::Parser;\n", false},
		{"use clap::Parser;\n", true},
	} {
		root := t.TempDir()
		files := map[string]string{
			"Cargo.toml":   "[workspace]\nmembers = [\"a\", \"b\"]\nresolver = \"2\"\n",
			"Cargo.lock":   lock,
			"a/Cargo.toml": "[package]\nname = \"a\"\nversion = \"0.1.0\"\nedition = \"2021\"\n\n[dependencies]\nb = { path = \"../b\" }\nclap = { version = \"4\", features = [\"derive\"] }\n",
			"a/src/lib.rs": c.use + body,
			"b/Cargo.toml": "[package]\nname = \"b\"\nversion = \"0.1.0\"\nedition = \"2021\"\n\n[dependencies]\nclap = \"4\"\n",
			"b/src/lib.rs": "pub use clap::Parser;\n",
		}
		for name, content := range files {
			p := filepath.Join(root, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		claimed := false
		for _, e := range runStructure(t, root).edges {
			claimed = claimed || e.Kind == "calls" && strings.HasSuffix(e.Target, "#Cli.c1")
		}
		if claimed != c.claimed {
			t.Errorf("%q: claimed %v, want %v", c.use, claimed, c.claimed)
		}
	}
}

// TestDeriveFeatureDefault checks row DF-10's manifest forms: the feature
// reached from `default` through the package's own features, with clap a
// normal, non-optional dependency named by its key.
func TestDeriveFeatureDefault(t *testing.T) {
	parse := func(text string) cargotoml.Table {
		doc, err := cargotoml.Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}
	for _, c := range []struct {
		name, manifest string
		want           bool
	}{
		{"default through cli", "[dependencies]\nclap = \"4\"\n[features]\ndefault = [\"cli\"]\ncli = [\"clap/derive\"]\n", true},
		{"default directly", "[dependencies]\nclap = \"4\"\n[features]\ndefault = [\"clap/derive\"]\n", true},
		{"weak form", "[dependencies]\nclap = { version = \"4\" }\n[features]\ndefault = [\"cli\"]\ncli = [\"clap?/derive\"]\n", true},
		{"not from default", "[dependencies]\nclap = \"4\"\n[features]\ndefault = []\ncli = [\"clap/derive\"]\n", false},
		{"optional dependency", "[dependencies]\nclap = { version = \"4\", optional = true }\n[features]\ndefault = [\"clap/derive\"]\n", false},
		{"renamed dependency", "[dependencies]\ncli = { version = \"4\", package = \"clap\" }\n[features]\ndefault = [\"cli/derive\"]\n", false},
		{"other feature", "[dependencies]\nclap = \"4\"\n[features]\ndefault = [\"clap/env\"]\n", false},
		{"cycle", "[dependencies]\nclap = \"4\"\n[features]\ndefault = [\"a\"]\na = [\"b\"]\nb = [\"a\"]\n", false},
		{"no features table", "[dependencies]\nclap = \"4\"\n", false},
	} {
		if got := deriveFeatureDefault(parse(c.manifest), "clap", []string{"derive"}); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
