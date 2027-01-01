package secretplaces

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/secretmask/planted"
)

// TestLineAfterJoinedLines: a literal that goes on behind a backslash counts
// its lines, so that a place below it names its own line.
func TestLineAfterJoinedLines(t *testing.T) {
	r := &reader{file: "a.rs", source: "let a = \"one \\\n  two\";\nconst TOKEN: &str = \"planted0text1two3\";\n", group: GroupCode, kind: kindCode, worker: &worker{names: map[string]bool{}}}
	r.code()
	if len(r.places) != 1 || r.places[0].Line != 3 {
		t.Errorf("places %+v, want one in line 3", r.places)
	}
}

// TestPlantedSecretsAreHidden: no planted text can be read in what is shown,
// whole or in one of its words, whichever lines are asked for, and every
// column stays. Each of the rows HM-1 to HM-5 has its files.
func TestPlantedSecretsAreHidden(t *testing.T) {
	rows := map[string]int{}
	defer func() {
		for _, row := range []string{"HM-1", "HM-2", "HM-3", "HM-4", "HM-5"} {
			if rows[row] == 0 {
				t.Errorf("no planted text for %s", row)
			}
		}
		if len(rows) != 5 {
			t.Errorf("rows %v", rows)
		}
	}()
	for _, c := range planted.Files {
		rows[c.Row]++
		text, secrets := c.Plain()
		for _, end := range []string{"\n", "\r\n"} {
			lines := strings.Split(strings.ReplaceAll(text, "\n", end), "\n")
			whole := HideLines(c.File, lines, 1, len(lines))
			got := strings.Join(whole, "\n")
			for _, s := range secrets {
				for _, w := range strings.Fields(s) {
					if len(w) > 1 && strings.Contains(got, w) {
						t.Errorf("%s, %s (%s): %q can be read in\n%s", c.Row, c.Name, c.File, w, got)
					}
				}
			}
			for _, s := range strings.Split(c.Shown, "|") {
				if !strings.Contains(got, s) {
					t.Errorf("%s (%s): %q is hidden in\n%s", c.Name, c.File, s, got)
				}
			}
			for i, l := range whole {
				if len(utf16.Encode([]rune(l))) != len(utf16.Encode([]rune(lines[i]))) {
					t.Errorf("%s: line %d changed its length", c.Name, i+1)
				}
				if one := HideLines(c.File, lines, i+1, i+1); len(one) != 1 || one[0] != l {
					t.Errorf("%s: line %d alone is %q, in the file %q", c.Name, i+1, one, l)
				}
			}
		}
	}
}

// TestAFileThatFailsIsHidden: HM-6.
func TestAFileThatFailsIsHidden(t *testing.T) {
	const text = "const a = 1\nconst b = 2"
	ranges := orWhole(text, func() []span { panic("no reader is free of faults") })
	view := NewView(text, []Range{{ranges[0].start, ranges[0].end}})
	if got := strings.Join(view.Lines(1, 2), "|"); got != "***********|***********" {
		t.Errorf("shown %q", got)
	}
}

// TestNoNameOfAProgramIsHidden: the word of a value stays where a program uses
// it as a name, and a text that is no value stays in its place (HM-2 to HM-5).
func TestNoNameOfAProgramIsHidden(t *testing.T) {
	for _, c := range []struct{ file, text string }{
		{"src/a.ts", "const token1 = service.getToken()\nexpect(token1).toBe(other)"},
		{"src/a.ts", "headers.set('Authorization', `Bearer ${token}`)\nconst t = 'Bearer {{token}}'"},
		{"src/a.ts", "if (!checkApiKey(key, 'OpenAI')) log('url=%s')"},
		{"src/a.ts", "type A = { password: string; token?: string }\nconst path = '/api/token/refresh'"},
		{"src/a.ts", "throw new Error('the password must have eight characters')"},
		{"db/a.sql", "CREATE PROCEDURE p @password varchar(20) AS\nSELECT token FROM t WHERE password = @password"},
		{"docs/a.md", "| Name | Type |\n|---|---|\n| password | string |\n| token | none |"},
		{"a.env", "TOKEN_URL=https://a.internal/token\nSECRET_FILE=/run/secrets/a\nPASSWORD=$OTHER_NAME\nUSE_TOKEN=true"},
		{"chart/templates/a.yaml", "password: {{ .Values.password | quote }}\ntoken: {{ include \"shop.token\" . }}"},
	} {
		lines := strings.Split(c.text, "\n")
		if got := strings.Join(HideLines(c.file, lines, 1, len(lines)), "\n"); got != c.text {
			t.Errorf("%s: %q is shown as %q", c.file, c.text, got)
		}
	}
}

// TestKeptRanges: ranges survive their encoding, belong to one file with one
// content, and are made once.
func TestKeptRanges(t *testing.T) {
	source := func(file, text string) Source {
		return Source{File: file, ContentHash: contract.ContentHash([]byte(text)), Data: []byte(text)}
	}
	files := []Source{source("a.env", "DB_PASSWORD=ümlaut7x\nAPI_KEY=second8y"), source("b.txt", "nothing"), source("c.env", "PORT=1")}
	kept, made := Keep(context.Background(), files, nil)
	if made != 3 || len(kept) != 3 || len(kept[Key("a.env", files[0].ContentHash)]) != 2 {
		t.Fatalf("%d made, kept %v", made, kept)
	}
	data := kept.Encode()
	if strings.Contains(string(data), "a.env") || strings.Contains(string(data), "laut7x") {
		t.Errorf("the ranges hold a text: %s", data)
	}
	again, err := DecodeKept(data)
	if err != nil || !reflect.DeepEqual(again, kept) {
		t.Errorf("read back as %v, error %v", again, err)
	}
	files[1] = source("b.txt", "password: third9z")
	next, made := Keep(context.Background(), files, again)
	if made != 1 || len(next) != 3 || len(next[Key("b.txt", files[1].ContentHash)]) != 1 {
		t.Errorf("%d made, kept %v", made, next)
	}
	for _, bad := range []string{"k 1", "k -1+2", "k 1+0", "k a+b"} {
		if _, err := DecodeKept([]byte(bad + "\n" + sumLine + sumOf([]byte(bad+"\n")) + "\n")); err == nil {
			t.Errorf("%q is read", bad)
		}
	}
	// A row that lost or changed a character is not read.
	for i := range data {
		if _, err := DecodeKept(data[:i]); err == nil && i < len(data)-1 {
			t.Fatalf("the row is read when it is cut at %d of %d", i, len(data))
		}
		changed := append([]byte(nil), data...)
		if changed[i]++; i < len(data)-1 {
			if _, err := DecodeKept(changed); err == nil {
				t.Fatalf("the row is read with another character at %d", i)
			}
		}
	}
}

// manyValues is a program of 5,000 lines with 1,000 passwords.
func manyValues() string {
	var b strings.Builder
	for i := range 1000 {
		fmt.Fprintf(&b, "const password%d = 'planted%dtext'\n// one\nconst a%d = 'b'\nf(a%d)\n\n", i, i, i, i)
	}
	return b.String()
}

func BenchmarkRanges(b *testing.B) {
	text := manyValues()
	for b.Loop() {
		Ranges("a.ts", text)
	}
}

func BenchmarkView(b *testing.B) {
	text := manyValues()
	ranges := Ranges("a.ts", text)
	for b.Loop() {
		NewView(text, ranges).Lines(5, 25)
	}
}

// TestHideVersion: ranges that an older program kept are used under the same
// version, so a rule that finds others needs another one. After a change of a
// rule raise HideVersion; after new planted files alone only the sum changes.
func TestHideVersion(t *testing.T) {
	const version, want = "hm-4", "a8037e36ee7393ac"
	sum := sha256.New()
	for _, c := range planted.Files {
		text, _ := c.Plain()
		fmt.Fprintln(sum, c.File, Ranges(c.File, text))
	}
	if got := hex.EncodeToString(sum.Sum(nil))[:16]; got != want || version != HideVersion {
		t.Errorf("the planted files give %s under %s, not %s under %s: raise HideVersion if a rule changed", got, HideVersion, want, version)
	}
}
