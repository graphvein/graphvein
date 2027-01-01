package server

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp/syntax"
	"strings"
	"testing"
	"time"

	"github.com/graphvein/graphvein/internal/store"
)

// searchLines runs q and returns the answer with its matching lines as
// "file: text".
func searchLines(t *testing.T, root string, s store.Store, q TextQuery) (TextAnswer, []string) {
	t.Helper()
	if q.Limit == 0 {
		q.Limit = 100
	}
	out, err := SearchText(context.Background(), root, "fixture", s, q)
	if err != nil {
		t.Fatalf("%+v: %v", q, err)
	}
	var lines []string
	for _, g := range out.Groups {
		for _, m := range g.Matches {
			lines = append(lines, g.File+": "+m.Text)
		}
	}
	return out, lines
}

func TestSearchText(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/text-search")); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	long := strings.Repeat("a ", MaxTextLine)
	write("services/orders/src/long.ts", "const early = 'needle-early'; //"+long+"needle-late\r\nconst next = 'needle-next';\r\n")
	write("services/orders/src/wide.ts", "x('"+strings.Repeat("b ", 300)+"needle-wide"+strings.Repeat(" c", 300)+"')\n")
	write("package-lock.json", "{\"name\": \"needle-lock\"}\n")
	runBackends(t, root, func(t *testing.T, rb runBackend) {
		s := rb.read
		for _, c := range []struct {
			name string
			q    TextQuery
			want []string
		}{
			{"a long line is searched from its start only", TextQuery{Pattern: "needle-"}, []string{
				"services/orders/src/long.ts: const early = 'needle-early'; //" + strings.Repeat("a ", 84) + "…",
				"services/orders/src/long.ts: const next = 'needle-next';",
				"services/orders/src/wide.ts: …" + strings.Repeat("b ", 33) + "needle-wide" + strings.Repeat(" c", 61) + " …"}},
			{"a file pattern", TextQuery{Pattern: "needle", Path: "*.ts", CaseSensitive: true, Limit: 1, Offset: 1}, []string{"services/orders/src/long.ts: const next = 'needle-next';"}},
			{"a file", TextQuery{Pattern: "id text", Path: "db/migrations/0001_orders.sql"}, []string{"db/migrations/0001_orders.sql: id text PRIMARY KEY,"}},
			{"no part of a name is a folder", TextQuery{Pattern: "id text", Path: "db/migr"}, nil},
			{"generated", TextQuery{Pattern: "needle", Scope: TextGenerated}, []string{"package-lock.json: {\"name\": \"needle-lock\"}"}},
			{"an anchor counts for each line", TextQuery{Pattern: `^const next`, Regexp: true}, []string{"services/orders/src/long.ts: const next = 'needle-next';"}},
			{"an expression without a fixed text", TextQuery{Pattern: `\(\$[0-9]\)`, Regexp: true}, []string{"services/orders/src/store.ts: return query('INSERT INTO orders (id) VALUES ($1)', order.id);"}},
		} {
			if _, got := searchLines(t, root, s, c.q); !reflect.DeepEqual(got, c.want) {
				t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
			}
		}
		out, _ := searchLines(t, root, s, TextQuery{Pattern: "needle", Scope: TextAll})
		if out.LongLines != 1 || out.NotReached != 0 || out.Total != (TextCount{4, 3}) || out.ByCategory[TextProduction] != (TextCount{3, 2}) {
			t.Errorf("counts %+v", out)
		}
		// Little time: every file is counted, as searched or as not reached.
		out, _ = searchLines(t, root, s, TextQuery{Pattern: "needle", Budget: time.Nanosecond})
		if out.Searched+out.NotReached != out.PathFiles || out.PathFiles == 0 {
			t.Errorf("with little time %+v", out)
		}
		// No time: nothing is reported as searched. The limit is in the past,
		// because a short one ends late where the clock is coarse (Windows).
		pattern, err := compileText(TextQuery{Pattern: "needle"})
		if err != nil {
			t.Fatal(err)
		}
		expired, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Hour))
		defer cancel()
		files := []string{"package-lock.json", "services/orders/src/long.ts", "services/orders/src/wide.ts"}
		if out, found, err := scanText(expired, root, files, pattern, hiddenOf(s, "fixture")); err != nil || out.Searched != 0 || out.NotReached != len(files) || len(found) != 0 {
			t.Errorf("without time %+v, found %v, error %v", out, found, err)
		}
		for _, q := range []TextQuery{{Pattern: " "}, {Pattern: "a\nb"}, {Pattern: "(?=x)", Regexp: true}, {Pattern: "x*", Regexp: true}, {Pattern: "a", Path: "/etc"}, {Pattern: "a", Path: `a\b`}, {Pattern: "a", Path: "[a"}, {Pattern: strings.Repeat("a", MaxTextPattern+1)}, {Pattern: "\xff"}} {
			var pe *TextPatternError
			if _, err := SearchText(context.Background(), root, "fixture", s, q); !errors.As(err, &pe) {
				t.Errorf("%q in %q: %v", q.Pattern, q.Path, err)
			}
		}
		// A stored file that is now a symbolic link out of the repository is
		// not read.
		outside := filepath.Join(t.TempDir(), "outside.ts")
		if err := os.WriteFile(outside, []byte("needle-outside\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		wide := filepath.Join(root, "services", "orders", "src", "wide.ts")
		kept, err := os.ReadFile(wide)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(wide); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, wide); err == nil {
			out, got := searchLines(t, root, s, TextQuery{Pattern: "needle-outside"})
			if len(got) != 0 || !reflect.DeepEqual(out.Unreadable, []string{"services/orders/src/wide.ts"}) {
				t.Errorf("a symbolic link was read: %q %+v", got, out)
			}
			if err := os.Remove(wide); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(wide, kept, 0o644); err != nil {
			t.Fatal(err)
		}
	})
}

// TestTextPieces: a piece stands in every match, so a line without one is
// never masked and never compared, and a piece never holds the mask.
func TestTextPieces(t *testing.T) {
	for _, c := range []struct {
		expression string
		want       []textPiece
	}{
		{"orders", []textPiece{{"orders", false}}},
		{"(?i:Orders)", []textPiece{{"orders", true}}},
		{"get|post", []textPiece{{"get", false}, {"post", false}}},
		{"get|[0-9]+", nil},
		{"a(bcd)?e", []textPiece{{"a", false}}},
		{"ab{2,}xyz.*", []textPiece{{"xyz", false}}},
		{`pass=(\*{8}|word)`, []textPiece{{"pass=", false}}},
		{`\*\*\*key`, []textPiece{{"key", false}}},
		{`\*+`, nil},
		{"(?i:größe)", []textPiece{{"gr", true}}},
		{"(?i:é)", nil},
		{"[a-z]+", nil},
	} {
		tree, err := syntax.Parse(c.expression, syntax.Perl)
		if err != nil {
			t.Fatal(err)
		}
		if got := piecesOf(tree); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", c.expression, got, c.want)
		}
	}
	// ſ and the Kelvin sign fold to s and k.
	p, err := compileText(TextQuery{Pattern: "mask"})
	if err != nil {
		t.Fatal(err)
	}
	if at, _ := p.find(context.Background(), "x\nma\u017f\u212a\nMASK\n", nil); !reflect.DeepEqual(at, []int{2, 3}) {
		t.Errorf("folded letters: %v", at)
	}
}
