package clients

import (
	"context"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
)

// TestCalleeStart checks that the callee is read from its part of the text
// as from the whole.
func TestCalleeStart(t *testing.T) {
	parts := []string{"a", "$x", "_", "9", ".", "?.", " ", "\n", "\t", "\f", "\v", "é", "\u00a0", "(", "foo", "new ", "Object.assign", "..", "#", "\xff"}
	r := rand.New(rand.NewPCG(1, 2))
	for range 200000 {
		var b strings.Builder
		for range r.IntN(9) {
			b.WriteString(parts[r.IntN(len(parts))])
		}
		head := b.String()
		if got, want := calleeName.FindStringSubmatch(head[calleeStart(head):]), calleeName.FindStringSubmatch(head); (got == nil) != (want == nil) || want != nil && got[1] != want[1] {
			t.Fatalf("%q: %q, want %q", head, got, want)
		}
	}
}

// TestPackedSyntax packs and unpacks the trees of the TypeScript fixtures.
func TestPackedSyntax(t *testing.T) {
	parser := parse.NewSession(parse.Options{CacheDir: parsetest.CacheDir(t)})
	defer parser.Close()
	names := nameTable{ids: map[string]uint16{}}
	compared := 0
	for file, src := range fixtureScripts(t, filepath.Join("..", "..", "..", "testdata", "fixtures"), 250) {
		result := parser.Parse(context.Background(), parse.Job{Language: syntaxLanguage(file), Source: []byte(src)})
		if result.Err != nil {
			t.Fatal(result.Err)
		}
		p := &packedSyntax{src: src}
		if !p.pack(result.Root, &names) {
			t.Fatalf("%s: not packed", file)
		}
		clearPlaces(result.Root)
		if !reflect.DeepEqual(p.unpack(&names), result.Root) {
			t.Errorf("%s: another tree", file)
		}
		compared++
	}
	if compared < 200 {
		t.Fatalf("compared %d files", compared)
	}
}

func clearPlaces(n *parse.Node) {
	n.Row, n.Column, n.EndRow, n.EndColumn = 0, 0, 0, 0
	for _, c := range n.Children {
		clearPlaces(c)
	}
}

// fixtureScripts are up to most script files under dir.
func fixtureScripts(t *testing.T, dir string, most int) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !auditedJS(p) || len(out) >= most {
			return err
		}
		data, err := os.ReadFile(p)
		out[filepath.ToSlash(p)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
