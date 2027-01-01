package parse

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPack packs the trees of the repository's own pages and fixtures and
// compares what Unpack gives with them, node by node.
func TestPack(t *testing.T) {
	s := NewSession(Options{})
	defer s.Close()
	compared, source, packed := 0, 0, 0
	check := func(name, language string, data []byte) {
		r := s.Parse(context.Background(), Job{Language: language, Source: data})
		if r.Root == nil {
			return
		}
		p := Pack(r.Root)
		if p == nil {
			t.Errorf("%s: not packed", name)
			return
		}
		got, err := Unpack(p, data)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			return
		}
		if d := treeDifference(got, r.Root); d != "" {
			t.Errorf("%s: %s", name, d)
		}
		compared, source, packed = compared+1, source+len(data), packed+len(p)
	}
	for _, text := range []string{"", "\n", "a", "a\r\nb\r", "const é = \"ü\";\n\n\n", "(", "class A { b = `x${1}y` }", "\xff\xfe", strings.Repeat("a(", 300)} {
		check(text, "typescript", []byte(text))
	}
	for _, dir := range []string{"../../web/src", "../../testdata/fixtures"} {
		err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			language := walkerLanguages[filepath.Ext(p)]
			if d.IsDir() || compared > 700 && dir == "../../web/src" || compared > 1400 || language != "typescript" && language != "tsx" && language != "javascript" {
				return nil
			}
			data, err := os.ReadFile(p)
			if err == nil && len(data) < 200_000 {
				check(p, language, data)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if compared < 300 || packed > source*2/3 {
		t.Errorf("%d trees, %d bytes of source in %d", compared, source, packed)
	}
}

// TestUnpackDamaged reads packed trees that were cut or changed: an error or
// another tree, never a panic.
func TestUnpackDamaged(t *testing.T) {
	source := []byte("import { a } from \"b\";\nexport const c = (d: string) => a(d, [1, 2]);\n")
	r := parseOne(t, source)
	p := Pack(r)
	for i := range p {
		Unpack(p[:i], source)
		for _, bit := range []byte{1, 8, 128} {
			q := append([]byte(nil), p...)
			q[i] ^= bit
			Unpack(q, source)
		}
	}
	if _, err := Unpack(nil, source); err == nil {
		t.Error("an empty tree was read")
	}
	if got, err := Unpack(p, source[:20]); err != nil || got == nil {
		t.Error("a tree of a longer text was not read")
	}
}

func parseOne(t *testing.T, source []byte) *Node {
	t.Helper()
	results, err := Batch(context.Background(), []Job{{Language: "typescript", Source: source}}, Options{})
	if err != nil || results[0].Root == nil {
		t.Fatal(err, results[0].Err)
	}
	return results[0].Root
}
