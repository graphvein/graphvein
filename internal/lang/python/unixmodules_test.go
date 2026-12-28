package python

import (
	"reflect"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// TestUnixModules checks row PS-I8: an import of a built-in module that
// only Linux and macOS have is inferred exactly where the repository holds
// a module of the name on the importer's search path, never dropped, and
// every other import keeps its claim.
func TestUnixModules(t *testing.T) {
	named := func(name, file string) string {
		return "the program runs on Linux or macOS, where Python loads its built-in module " + name + " instead of " + file
	}
	unnamed := "the module of that name in this repository"
	for _, c := range []struct {
		name    string
		sources map[string]string
		skipped []string
		dirs    []string
		file    string
		target  string
		text    string // empty: a fact
	}{
		{"no file of the name", map[string]string{"a.py": "import pwd\n"}, nil, nil, "a.py", "pwd", ""},
		{"a file at the root", map[string]string{"a.py": "import pwd\n", "pwd.py": ""}, nil, nil, "a.py", "pwd", named("pwd", "pwd.py")},
		{"a from-import", map[string]string{"a.py": "from posix import stat\n", "posix.py": ""}, nil, nil, "a.py", "posix", named("posix", "posix.py")},
		{"a dotted import", map[string]string{"a.py": "import posix.x\n", "posix.py": ""}, nil, nil, "a.py", "posix", named("posix", "posix.py")},
		{"a package at another root", map[string]string{"a.py": "import posix\n", "lib/setup.py": "", "lib/posix/__init__.py": ""}, nil, nil, "a.py", "posix", named("posix", "lib/posix/__init__.py")},
		{"two other roots", map[string]string{"a.py": "import pwd\n", "one/setup.py": "", "one/pwd.py": "", "two/setup.py": "", "two/pwd.py": ""}, nil, nil, "a.py", "pwd", named("pwd", unnamed)},
		{"the script directory", map[string]string{"tools/run.py": "import pwd\n", "tools/pwd.py": ""}, nil, nil, "tools/run.py", "pwd", named("pwd", "tools/pwd.py")},
		{"another script directory", map[string]string{"a.py": "import pwd\n", "tools/pwd.py": ""}, nil, nil, "a.py", "pwd", ""},
		{"inside a regular package", map[string]string{"pkg/__init__.py": "", "pkg/a.py": "import pwd\n", "pkg/pwd.py": ""}, nil, nil, "pkg/a.py", "pwd", ""},
		{"an unread candidate", map[string]string{"a.py": "import pwd\n"}, []string{"pwd.pyd"}, nil, "a.py", "pwd", named("pwd", unnamed)},
		{"a directory without Python files", map[string]string{"a.py": "import posix\n"}, nil, []string{"posix"}, "a.py", "posix", ""},
		{"a namespace directory", map[string]string{"a.py": "import posix\n", "posix/x.py": ""}, nil, []string{"posix"}, "a.py", "posix", named("posix", unnamed)},
		{"built in on every system", map[string]string{"a.py": "import sys\n", "sys.py": ""}, nil, nil, "a.py", "sys", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			files, raw := syntaxFiles(t, c.sources)
			r := NewModuleResolver(files, raw).WithSkipped(c.skipped).WithDirectories(c.dirs)
			_, edges, _ := LinkWithResolver(files, r)
			var got []contract.Edge
			for _, e := range edges {
				if e.Kind == "imports" {
					got = append(got, e)
				}
			}
			if len(got) != 1 || got[0].Target != facts.ID("external", ".", "python-stdlib:"+c.target) {
				t.Fatalf("imports edges %+v", got)
			}
			provenance, confidence := "fact", 1.0
			var want []facts.EdgeAssumption
			if c.text != "" {
				provenance, confidence = "inferred", 0.3
				want = []facts.EdgeAssumption{{ID: "PS-I8", Text: c.text, Lines: []int{1}}}
			}
			if got[0].Provenance != provenance || got[0].Confidence != confidence {
				t.Errorf("%s %v, want %s %v", got[0].Provenance, got[0].Confidence, provenance, confidence)
			}
			if have := files[c.file].EdgeAssumptions; !reflect.DeepEqual(have, want) {
				t.Errorf("assumptions %+v, want %+v", have, want)
			}
		})
	}
}

// TestStartupModuleOfAProgram: linecache is loaded at start-up only for the
// text of -c, so a repository's own linecache.py answers the import of a
// program that is a file, as its other standard-library names do.
func TestStartupModuleOfAProgram(t *testing.T) {
	for _, name := range []string{"linecache", "json"} {
		files, raw := syntaxFiles(t, map[string]string{"a.py": "import " + name + "\n", name + ".py": ""})
		_, edges, _ := LinkWithResolver(files, NewModuleResolver(files, raw))
		var got []string
		for _, e := range edges {
			if e.Kind == "imports" {
				got = append(got, e.Target)
			}
		}
		if want := []string{facts.ID("file", name+".py", name+".py")}; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
}
