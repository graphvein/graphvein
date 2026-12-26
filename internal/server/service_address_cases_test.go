package server

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/config"
)

var addressesKey = regexp.MustCompile(`, addresses: \[[^\]]*\]`)

// TestServiceAddressCasesPreview: for every case of the
// service-address-cases fixture, what the preview says of an address is what
// the next index run changes, by who calls it (rows SI-D5 and RS-20).
func TestServiceAddressCasesPreview(t *testing.T) {
	dir := "../../testdata/fixtures/service-address-cases"
	list, _ := filepath.Glob(dir + "/*.case")
	saved := 0
	for _, file := range list {
		t.Run(strings.TrimSuffix(filepath.Base(file), ".case"), func(t *testing.T) {
			root := t.TempDir()
			if err := os.CopyFS(root, os.DirFS(dir+"/base")); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			for _, part := range strings.Split("\n"+string(data), "\n-- ")[1:] {
				name, text, _ := strings.Cut(part, " --\n")
				if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(root, name), []byte(text+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			cfg, err := config.Load(root)
			if err != nil {
				t.Fatal(err)
			}
			at := filepath.Join(root, config.File)
			yaml, _ := os.ReadFile(at)
			if err := os.WriteFile(at, addressesKey.ReplaceAll(yaml, nil), 0o644); err != nil {
				t.Fatal(err)
			}
			s := openTempStore(t)
			indexRoot(t, root, s)
			p := linksPage{t, serveTryFixture(t, root, s, "")}
			links := func() []string {
				edges, err := s.EdgesOfKind(t.Context(), "fixture", "calls_route")
				if err != nil {
					t.Fatal(err)
				}
				var out []string
				for _, e := range edges {
					if strings.Contains(e.Evidence[0].File, ".test.") {
						continue // the preview counts production calls
					}
					out = append(out, fmt.Sprintf("%s:%d", e.Evidence[0].File, e.Evidence[0].Span.StartLine))
				}
				slices.Sort(out)
				return out
			}
			for _, f := range cfg.ServiceFolders {
				if len(f.Addresses) == 0 {
					continue
				}
				n := p.preview(f.Folder, f.Service, f.Addresses...)
				if n.Refused != nil {
					continue
				}
				saved++
				want := links()
				if n.Links != nil {
					for _, c := range n.Links.Removed {
						i := slices.Index(want, fmt.Sprintf("%s:%d", c.File, c.Line))
						if i < 0 {
							t.Fatalf("a link that does not exist is removed: %+v", c)
						}
						want = slices.Delete(want, i, i+1)
					}
					for _, c := range n.Links.Added {
						want = append(want, fmt.Sprintf("%s:%d", c.File, c.Line))
					}
				}
				slices.Sort(want)
				p.save(n)
				indexRoot(t, root, s)
				if got := links(); !slices.Equal(got, want) {
					t.Errorf("%s: the index run gives %v, the preview said %v", f.Folder, got, want)
				}
			}
		})
	}
	if saved < 20 {
		t.Errorf("only %d previews saved", saved)
	}
}
