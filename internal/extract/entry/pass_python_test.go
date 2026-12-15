package entry

import (
	"strings"
	"testing"
)

// TestPyVersionSelection checks the version rows (GPY-24, GPY-25) on
// specifiers and locked releases.
func TestPyVersionSelection(t *testing.T) {
	p := &pyPass{}
	for _, c := range []struct {
		lib, req string
		status   int
		line     string
	}{
		{"click", "==8.5.1", pyVerLine, "CK-L5"},
		{"click", ">=8.1.0,<8.2", pyVerUnknown, ""},
		{"click", ">=8.2.0,<=8.5.1", pyVerUnknown, ""},
		{"click", ">=8.4", pyVerUnknown, ""},
		{"click", ">=8.4,<8.6", pyVerLine, "CK-L5"},
		{"click", ">=8.4,<9", pyVerUnknown, ""},
		{"click", "~=8.1.4", pyVerLine, "CK-L2"},
		{"click", ">=8.0,<8.1.3", pyVerUnknown, ""},
		{"mcp", ">=1.28.0,<1.31", pyVerLine, "MC-L4"},
		{"mcp", ">=1.28.0,<1.40", pyVerUnknown, ""},
		{"mcp", ">=1.2", pyVerUnknown, ""},
		{"fastmcp", ">=3.4.12,<3.5", pyVerUnknown, ""},
		{"fastmcp", ">=4.2.6,<5", pyVerUnknown, ""},
		{"fastmcp", "==4.2.5", pyVerLine, "MF-L9"},
		{"typer", "==0.29.2", pyVerLine, "TY-L5"},
		{"typer", "===0.29.2", pyVerUnknown, ""},
	} {
		v := p.fromRange(c.lib, c.req)
		if v.status != c.status || v.line != c.line {
			t.Errorf("%s%s: %+v, want status %d line %s", c.lib, c.req, v, c.status, c.line)
		}
	}
	for _, c := range []struct {
		lib, release string
		status       int
		read         string
	}{
		{"typer", "0.29.2", pyVerFact, "0.29.2"},
		{"typer", "0.29.3", pyVerLine, "0.29.2"},
		{"fastmcp", "4.2.6", pyVerLine, "4.2.5"},
		{"fastmcp", "3.4.12", pyVerLine, "3.4.11"},
		{"click", "8.2.2", pyVerLine, "8.2.1"},
		{"click", "8.1.9", pyVerLine, "8.1.8"},
		{"mcp", "1.16.0", pyVerUnknown, ""},
	} {
		v := pyReleaseLine(c.lib, c.release)
		if v.status != c.status || v.read != c.read {
			t.Errorf("%s %s: %+v, want status %d read %s", c.lib, c.release, v, c.status, c.read)
		}
	}
}

// TestPyVersionLocks checks the lock rows on sources: a virtual workspace
// root whose dev group declares typer (recorded under
// [manifest.dependency-groups]), click under typer proven by the same
// lock, and a stale record (the range decides).
func TestPyVersionLocks(t *testing.T) {
	project := "[dependency-groups]\ndev = [\"typer>=0.27.1,<1.0.0\"]\n"
	lock := `version = 1
revision = 3

[manifest]
members = ["app"]

[manifest.dependency-groups]
dev = [{ name = "typer", specifier = "SPEC" }]

[[package]]
name = "typer"
version = "0.27.1"
source = { registry = "https://pypi.org/simple" }

[[package]]
name = "click"
version = "8.4.2"
source = { registry = "https://pypi.org/simple" }
`
	for _, c := range []struct {
		spec   string
		status int
		basis  string
	}{
		{">=0.27.1,<1.0.0", pyVerFact, BasisLockfile},
		{">=0.27.0,<1.0.0", pyVerUnknown, ""},
	} {
		p := &pyPass{in: Input{Sources: map[string][]byte{"pyproject.toml": []byte(project),
			"uv.lock": []byte(strings.Replace(lock, "SPEC", c.spec, 1))}},
			projects: map[string]*pyProject{}, locks: map[string]*pyLock{}, versions: map[string]pyVer{}}
		v := p.version("scripts/release.py", "typer")
		if v.status != c.status || v.basis != c.basis {
			t.Errorf("recorded %s: %+v, want status %d basis %q", c.spec, v, c.status, c.basis)
		}
	}
}
