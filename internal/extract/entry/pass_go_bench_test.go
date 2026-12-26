package entry_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/golang"
	"github.com/graphvein/graphvein/internal/parse"
)

// BenchmarkGoLargeModule runs the Go entry point pass on a synthetic module
// shaped like a large server (T133): packages of many files that call
// methods of package-level values, each package with an init function, and a
// cobra program over them. Reading every call of the reached functions anew
// for every init function, and every binding of a package for every call,
// made the time per package grow with the module (153, 533 and
// 1,246 ms for 4, 8 and 16 packages; 33, 37 and 72 ms since). What still
// grows is the set of reached functions kept per init function.
func BenchmarkGoLargeModule(b *testing.B) {
	for _, packages := range []int{4, 8, 16} {
		b.Run(fmt.Sprintf("packages=%d", packages), func(b *testing.B) {
			in := goLargeModule(b, packages)
			b.ResetTimer()
			for range b.N {
				if nodes, _, _ := entry.Link(in); len(nodes) == 0 {
					b.Fatal("the module's command was not read")
				}
			}
			b.ReportMetric(float64(b.Elapsed().Milliseconds())/float64(b.N*packages), "ms/package")
		})
	}
}

func goLargeModule(b *testing.B, packages int) entry.Input {
	b.Helper()
	const filesPerPackage, funcsPerFile = 40, 10
	sources := map[string][]byte{"go.mod": []byte("module example.com/large\n\ngo 1.22\n\nrequire github.com/spf13/cobra v1.8.1\n")}
	var imports, calls strings.Builder
	for p := range packages {
		dir := fmt.Sprintf("p%d", p)
		fmt.Fprintf(&imports, "\t\"example.com/large/%s\"\n", dir)
		fmt.Fprintf(&calls, "\t\t%s.F0x0()\n", dir)
		for f := range filesPerPackage {
			var s strings.Builder
			fmt.Fprintf(&s, "package %s\n\n", dir)
			if p > 0 {
				fmt.Fprintf(&s, "import \"example.com/large/p%d\"\n\n", p-1)
			}
			fmt.Fprintf(&s, "type t%d struct{ n int }\n\nvar v%d = &t%d{}\n\nfunc (t *t%d) Do%d() { t.n++ }\n\nfunc init() { F%dx0() }\n\n", f, f, f, f, f, f)
			for n := range funcsPerFile {
				fmt.Fprintf(&s, "func F%dx%d() {\n\tx := %d\n\tx, y := x+1, x\n\tx = y\n\tv%d.Do%d()\n\tF%dx%d()\n", f, n, n, (f+n)%filesPerPackage, (f+n)%filesPerPackage, (f+1)%filesPerPackage, n)
				if p > 0 {
					fmt.Fprintf(&s, "\tp%d.F%dx%d()\n", p-1, f, n)
				}
				s.WriteString("\t_ = x\n}\n\n")
			}
			sources[fmt.Sprintf("%s/f%d.go", dir, f)] = []byte(s.String())
		}
	}
	sources["main.go"] = []byte("package main\n\nimport (\n" + imports.String() + "\n\t\"github.com/spf13/cobra\"\n)\n\nvar root = &cobra.Command{Use: \"large\", Run: func(cmd *cobra.Command, args []string) {\n" + calls.String() +
		"}}\n\nfunc init() {\n\troot.AddCommand(&cobra.Command{Use: \"serve\", Run: func(cmd *cobra.Command, args []string) {}})\n}\n\nfunc main() { _ = root.Execute() }\n")
	return goInput(b, sources)
}

// goInput reads the sources of a module as an index run does.
func goInput(b testing.TB, sources map[string][]byte) entry.Input {
	b.Helper()
	var names []string
	var jobs []parse.Job
	for name, source := range sources {
		if strings.HasSuffix(name, ".go") {
			names, jobs = append(names, name), append(jobs, parse.Job{Language: "go", Source: source})
		}
	}
	files := map[string]facts.Facts{}
	err := parse.Consume(context.Background(), jobs, parse.Options{CacheDir: b.TempDir()}, func(i int, r parse.Result) {
		if r.Err != nil {
			b.Fatal(r.Err)
		}
		files[names[i]] = golang.Extract(names[i], sources[names[i]], r.Root)
	})
	if err != nil {
		b.Fatal(err)
	}
	return entry.Input{Go: files, Sources: sources}
}
