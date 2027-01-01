package openapi

import (
	"reflect"
	"testing"
)

// TestPackagesOf reads the packages that a server's manifest names (row OA-R2),
// each ecosystem in the form its tools write.
func TestPackagesOf(t *testing.T) {
	sources := map[string][]byte{}
	for file, text := range map[string]string{
		"npm/api/package.json":    `{"name":"api","devDependencies":{"@x/a":"workspace:*","left-pad":"1"}}`,
		"npm/a/package.json":      `{"name":"@x/a","peerDependencies":{"@x/b":"*"}}`,
		"npm/b/package.json":      `{"name":"@x/b","dependencies":{"api":"*","twice":"*"}}`,
		"npm/t1/package.json":     `{"name":"twice"}`,
		"npm/t2/package.json":     `{"name":"twice"}`,
		"go/api/go.mod":           "module x.test/api\n\nrequire (\n\tx.test/users v1.0.0 // indirect\n\t// x.test/no v1.0.0\n)\n",
		"go/users/go.mod":         "module x.test/users\n",
		"go/no/go.mod":            "module x.test/no\n",
		"rust/api/Cargo.toml":     "[package]\nname = \"api\"\n[dependencies]\ncore = { path = \"../core\" }\nshared.workspace = true\nserde = { workspace = true }\n",
		"rust/core/Cargo.toml":    "[package]\nname = \"core\"\n",
		"rust/share/Cargo.toml":   "[package]\nname = \"shared\"\n",
		"py/api/pyproject.toml":   "[project]\nname = \"api\"\n[tool.uv.sources]\nmodels = { workspace = true }\n",
		"py/m/pyproject.toml":     "[project]\nname = \"models\"\n",
		"gradle/settings.gradle":  `include("api", "web")`,
		"gradle/api/build.gradle": "dependencies {\n  implementation project(':web')\n}\n",
		"gradle/web/build.gradle": "dependencies {\n}\n",
	} {
		sources[file] = []byte(text)
	}
	p := &pass{sources: sources}
	for dir, want := range map[string][]string{
		"npm/api":    {"npm/a", "npm/b"},
		"go/api":     {"go/users"},
		"rust/api":   {"rust/core", "rust/share"},
		"py/api":     {"py/m"},
		"gradle/api": {"gradle/web"},
		"npm/t1":     {},
	} {
		names := map[string]bool{}
		for _, w := range want {
			names[w] = true
		}
		if got := p.packagesOf(dir); !reflect.DeepEqual(got, names) {
			t.Errorf("%s: %v, want %v", dir, got, want)
		}
	}
}
