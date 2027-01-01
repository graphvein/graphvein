package testcode

import (
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestReadByHand: the readings written out for speed find what their expressions
// find, in the test sources and in random texts of the characters they turn on.
func TestReadByHand(t *testing.T) {
	check := func(name, s string) {
		var want [][2]int
		for _, m := range quoted.FindAllStringIndex(s, -1) {
			want = append(want, [2]int{m[0], m[1]})
		}
		if got := quotedTexts(s); !slices.Equal(got, want) {
			t.Fatalf("%s: quoted texts %v, want %v in %q", name, got, want, s)
		}
		if got, want := withoutCommentLines(s), commentLine.ReplaceAllString(s, ""); got != want {
			t.Fatalf("%s: without comments %q, want %q", name, got, want)
		}
		if globCall.MatchString(s) && !globWord.MatchString(s) {
			t.Fatalf("%s: globWord misses a call in %q", name, s)
		}
	}
	pieces := []string{"\"", "'", "`", "a", "bc", "ä/b", " ", "\n", "\t", "\r\n", "//", "/*", "*", "<!--", "glob(", "FG<x>(", strings.Repeat("x", 199), strings.Repeat("y", 200), "\f", "\v"}
	random := rand.New(rand.NewSource(1))
	for range 20000 {
		var b strings.Builder
		for range random.Intn(14) {
			b.WriteString(pieces[random.Intn(len(pieces))])
		}
		check("random", b.String())
	}
	if err := filepath.WalkDir("../../../testdata", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !mentionsCode.MatchString(p) {
			return err
		}
		data, err := os.ReadFile(p)
		check(p, string(data))
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
