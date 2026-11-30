package rust

import (
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/cargotoml"
)

// TestLockClosure checks the checked closure of T109 Revision 9 (row
// CA-29): every package reachable through the lockfile's dependency
// entries, matched by name and by version and source when written; an
// entry that matches no package or several refuses.
func TestLockClosure(t *testing.T) {
	const cio = "registry+https://github.com/rust-lang/crates.io-index"
	pkg := func(name, version, source string, deps ...string) cargotoml.LockedPackage {
		return cargotoml.LockedPackage{Name: name, Version: version, Source: source, DependencyEntries: deps}
	}
	cases := []struct {
		name  string
		lock  []cargotoml.LockedPackage
		want  string
		clean bool
	}{
		{"transitive", []cargotoml.LockedPackage{
			pkg("serde_derive", "1.0.229", cio, "proc-macro2", "quote", "syn"),
			pkg("proc-macro2", "1.0.107", cio, "unicode-ident"),
			pkg("quote", "1.0.47", cio, "proc-macro2"),
			pkg("syn", "3.0.10", cio, "proc-macro2", "quote", "unicode-ident"),
			pkg("unicode-ident", "1.0.27", cio),
			pkg("unrelated", "1.0.0", "git+https://example.invalid/u#0"),
		}, "serde_derive proc-macro2 quote syn unicode-ident", true},
		{"path package", []cargotoml.LockedPackage{
			pkg("serde_derive", "1.0.229", cio, "proc-macro2"),
			pkg("proc-macro2", "1.0.107", ""),
		}, "serde_derive proc-macro2", false},
		{"by version", []cargotoml.LockedPackage{
			pkg("serde_derive", "1.0.229", cio, "syn 2.0.1"),
			pkg("syn", "2.0.1", cio),
			pkg("syn", "1.0.9", "git+https://example.invalid/syn#0"),
		}, "serde_derive syn", true},
		{"by source", []cargotoml.LockedPackage{
			pkg("serde_derive", "1.0.229", cio, "syn 2.0.1 (git+https://example.invalid/syn#0)"),
			pkg("syn", "2.0.1", cio),
			pkg("syn", "2.0.1", "git+https://example.invalid/syn#0"),
		}, "serde_derive syn", false},
		{"missing", []cargotoml.LockedPackage{
			pkg("serde_derive", "1.0.229", cio, "syn"),
		}, "", false},
		{"ambiguous", []cargotoml.LockedPackage{
			pkg("serde_derive", "1.0.229", cio, "syn"),
			pkg("syn", "2.0.1", cio),
			pkg("syn", "1.0.9", cio),
		}, "", false},
		{"replace", []cargotoml.LockedPackage{
			pkg("serde_derive", "1.0.229", cio, "quote"),
			{Name: "quote", Version: "1.0.47", Source: cio, Replace: "quote 1.0.47 (git+https://example.invalid/q#0)"},
		}, "serde_derive quote", false},
	}
	for _, c := range cases {
		closure, ok := lockClosure(c.lock, []*cargotoml.LockedPackage{&c.lock[0]})
		var names []string
		for _, p := range closure {
			names = append(names, p.Name)
		}
		if got := strings.Join(names, " "); got != c.want || ok != (c.want != "") {
			t.Errorf("%s: closure %q ok %v, want %q", c.name, got, ok, c.want)
		}
		if clean := ok && closureClean(closure, map[string]bool{}); clean != c.clean {
			t.Errorf("%s: clean %v, want %v", c.name, clean, c.clean)
		}
	}
	// A patch naming a closure package, in lockName form (row CA-10).
	lock := cases[0].lock
	closure, _ := lockClosure(lock, []*cargotoml.LockedPackage{&lock[0]})
	if closureClean(closure, map[string]bool{"unicode_ident": true}) {
		t.Error("a patched unicode-ident left the closure clean")
	}
	if !closureClean(closure, map[string]bool{"unrelated": true}) {
		t.Error("a patch outside the closure refused it")
	}
}

// TestToolEnvLoader checks the dynamic loader names of row CA-9 (c) (T109
// Revision 9).
func TestToolEnvLoader(t *testing.T) {
	for _, n := range []string{"LD_PRELOAD", "LD_AUDIT", "LD_LIBRARY_PATH"} {
		if !toolEnv(n) {
			t.Errorf("%s is not a tool name", n)
		}
	}
	if toolEnv("AWS_LC_SYS_CFLAGS") {
		t.Error("AWS_LC_SYS_CFLAGS is a tool name")
	}
}
