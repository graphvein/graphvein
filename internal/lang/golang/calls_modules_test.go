package golang

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const modulesFixture = "../../../testdata/fixtures/go-modules"

// moduleBuild is what the go command says about the builds of one module.
type moduleBuild struct {
	module string
	// folder is the folder of each import path, in the fixture.
	folder map[string]string
	// programs are the folders the module's main packages hold.
	programs map[string]bool
}

// goListModule asks the go command, without network, which folders the
// packages of the module in dir and their imports have.
func goListModule(t *testing.T, root, dir string) moduleBuild {
	t.Helper()
	type listed struct {
		ImportPath, Dir, Name string
		Standard              bool
		Deps                  []string
	}
	command := exec.Command("go", "list", "-e", "-deps", "-test", "-json=ImportPath,Dir,Name,Standard,Deps", "./...")
	command.Dir = filepath.Join(root, filepath.FromSlash(dir))
	command.Env = append(os.Environ(), "GOPROXY=off", "GOFLAGS=", "GOWORK=", "GOTOOLCHAIN=local", "GONOSUMDB=*", "GONOSUMCHECK=1")
	var stderr bytes.Buffer
	command.Stderr = &stderr
	out, err := command.Output()
	if err != nil {
		t.Fatalf("go list in %s: %v\n%s", dir, err, stderr.String())
	}
	build := moduleBuild{module: dir, folder: map[string]string{}, programs: map[string]bool{}}
	var mains []listed
	for decoder := json.NewDecoder(bytes.NewReader(out)); decoder.More(); {
		var p listed
		if err := decoder.Decode(&p); err != nil {
			t.Fatal(err)
		}
		if p.Standard || p.Dir == "" || strings.ContainsAny(p.ImportPath, " ") || strings.HasSuffix(p.ImportPath, ".test") {
			continue
		}
		in, err := filepath.Rel(root, p.Dir)
		if err != nil || strings.HasPrefix(in, "..") {
			continue
		}
		build.folder[p.ImportPath] = filepath.ToSlash(in)
		if p.Name == "main" {
			mains = append(mains, p)
		}
	}
	for _, p := range mains {
		build.programs[build.folder[p.ImportPath]] = true
		for _, d := range p.Deps {
			if f, ok := build.folder[d]; ok {
				build.programs[f] = true
			}
		}
	}
	return build
}

// TestGoCallsModules compares every stored call of the fixture go-modules
// with go/types over the folders the go command gives each import: in the
// builds of every module whose main packages hold the caller, or of its own
// module for a test file. A call into a folder that some of these builds do
// not use is wrong. The calls between modules that all of them take from the
// folder and that are not stored are listed.
func TestGoCallsModules(t *testing.T) {
	root, err := filepath.Abs(modulesFixture)
	if err != nil {
		t.Fatal(err)
	}
	run := runStructure(t, root)
	modules := ModulePaths(run.sources)
	claims := callClaims(run, "")
	type answer struct {
		builds  int
		targets map[string]bool
	}
	reached := map[string]*answer{}
	for dir := range modules {
		build := goListModule(t, root, dir)
		o := newCallsOracle(t, run, "linux/amd64", nil)
		o.built = build.folder
		for _, tested := range append([]string{""}, sortedFolders(build.folder)...) {
			own, _ := ModuleAt(path.Join(tested, "x.go"), modules)
			if tested != "" && own != dir {
				continue
			}
			if tested != "" {
				delete(o.pkgs, tested)
			}
			o.tested = tested
			for _, folder := range sortedFolders(build.folder) {
				o.check(folder)
			}
		}
		for site, target := range o.calls() {
			file, _, _ := strings.Cut(site, ":")
			own, _ := ModuleAt(file, modules)
			if strings.HasSuffix(file, "_test.go") && own != dir || !strings.HasSuffix(file, "_test.go") && !build.programs[path.Dir(file)] {
				continue
			}
			if reached[site] == nil {
				reached[site] = &answer{targets: map[string]bool{}}
			}
			reached[site].builds++
			reached[site].targets[target] = true
		}
		// A build that holds the caller and does not decide the call.
		for site := range claims {
			file, _, _ := strings.Cut(site, ":")
			if build.programs[path.Dir(file)] && !strings.HasSuffix(file, "_test.go") {
				if _, ok := o.calls()[site]; !ok {
					t.Errorf("%s: the builds of %s do not reach the claimed %s", site, dir, claims[site])
				}
			}
		}
	}
	across := 0
	for site, claim := range claims {
		file, _, _ := strings.Cut(site, ":")
		_, target, _ := strings.Cut(claim, ":")
		target, _, _ = strings.Cut(target, "#")
		from, _ := ModuleAt(file, modules)
		to, _ := ModuleAt(target, modules)
		if from != to {
			across++
		}
		a := reached[site]
		if a == nil {
			if from != to {
				t.Errorf("%s claims %s, no build of the repository holds the caller", site, claim)
			}
			continue
		}
		if len(a.targets) != 1 || !a.targets[claim] {
			t.Errorf("%s claims %s, go/types says %v", site, claim, a.targets)
		}
	}
	var missed []string
	for site, a := range reached {
		if _, ok := claims[site]; !ok && len(a.targets) == 1 && !a.targets[""] {
			for target := range a.targets {
				missed = append(missed, site+" "+target)
			}
		}
	}
	sort.Strings(missed)
	if across < 40 {
		t.Errorf("%d calls between modules, want at least 40", across)
	}
	t.Logf("%d claims, %d between modules; not claimed:\n%s", len(claims), across, strings.Join(missed, "\n"))
}

func sortedFolders(folder map[string]string) []string {
	var out []string
	for _, f := range folder {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

// TestGoCallsVendoredModule: a vendor folder beside the main module or its
// workspace holds the copy that is built (audit row W10).
func TestGoCallsVendoredModule(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(modulesFixture)); err != nil {
		t.Fatal(err)
	}
	run := runStructure(t, root)
	for _, c := range []struct {
		vendor, app string
		want        bool
	}{{"", "replaced/app", true}, {"replaced/app", "replaced/app", false}, {"replaced/lib", "replaced/app", true}, {"work", "work/app", false}, {"", "work/app", true}} {
		vendor := map[string][]byte{}
		if c.vendor != "" {
			vendor[c.vendor] = []byte("# example.test/lib v0.1.0\n")
		}
		_, edges, _ := Link(run.files, ModulePaths(run.sources), Repository{Sources: run.sources, Vendor: vendor})
		got := false
		for _, e := range edges {
			got = got || e.Kind == "calls" && strings.HasPrefix(e.Source, "function:"+c.app+"/main.go#")
		}
		if got != c.want {
			t.Errorf("vendor beside %q: calls from %s %v, want %v", c.vendor, c.app, got, c.want)
		}
	}
}
