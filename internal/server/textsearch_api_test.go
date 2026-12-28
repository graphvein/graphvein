package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

func TestSearchTextContractTable(t *testing.T) {
	documented := contractTableRows(t, "../../docs/contract/claims/text-search.md", "TX")
	var code []string
	tests := map[string]string{}
	for _, r := range searchTextRows {
		code = append(code, r.ID+" "+r.Topic)
		tests[r.ID] = r.Test
	}
	if strings.Join(documented, ",") != strings.Join(code, ",") {
		t.Fatalf("text-search.md rows %v\ncode rows %v", documented, code)
	}
	checkRowTests(t, tests, "textsearch_api_test.go")
}

// textFixture copies the text-search fixture and adds files.
func textFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/text-search")); err != nil {
		t.Fatal(err)
	}
	for name, text := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func textGet(t *testing.T, opt Options, query string) searchTextResponse {
	t.Helper()
	rec := get(t, opt, http.MethodGet, searchTextPath+"?"+query, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
	}
	var out searchTextResponse
	dec := json.NewDecoder(bytes.NewReader(rec.Body.Bytes()))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		t.Fatal(err, rec.Body)
	}
	return out
}

// textPlaces are the matches as "file:line".
func textPlaces(r searchTextResponse) []string {
	out := []string{}
	for _, f := range r.Files {
		for _, m := range f.Matches {
			out = append(out, f.File+":"+itoa(m.Line))
		}
	}
	return out
}

func itoa(n int) string { raw, _ := json.Marshal(n); return string(raw) }

// TestSearchTextFixture: TX-3 to TX-5, TX-9, TX-16 and D as goldens, equal on
// both backends.
func TestSearchTextFixture(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := textFixture(t, nil)
		indexRoot(t, root, w)
		opt := testOptions(root, s)
		got := map[string]any{}
		for _, q := range []string{
			"q=orders.created", "q=ORDERS.CREATED&case=1", "q=orders.created&scope=all&limit=3&offset=2&editor=zed",
			"q=" + url.QueryEscape(`(insert into|update) orders\b`) + "&regexp=1&path=" + url.QueryEscape("services/**/*.ts"),
			"q=orders&path=nowhere", "q=orders.deleted",
		} {
			rec := get(t, opt, http.MethodGet, searchTextPath+"?"+q, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: %d %s", q, rec.Code, rec.Body)
			}
			var v any
			if err := json.Unmarshal([]byte(golden.ReplaceRoot(rec.Body.String(), filepath.ToSlash(root))), &v); err != nil {
				t.Fatal(err)
			}
			got[q] = v
		}
		golden.Check(t, filepath.Join("testdata", "search-text.golden.json"), got)
	})
}

// TestSearchTextParameters: TX-1, TX-2 and the refusals of the others.
func TestSearchTextParameters(t *testing.T) {
	opt := handlerOptions(t)
	for query, reason := range map[string]string{
		"":                   "q is required",
		"q=":                 "is empty",
		"q=%20%20":           "is empty",
		"q=a%0Ab":            "one line at a time",
		"q=%ff":              "not valid UTF-8",
		"q=a&q=b":            "more than once",
		"q=(a&regexp=1":      "is not a regular expression Go can read",
		"q=a*&regexp=1":      "matches an empty line",
		"q=a&regexp=true":    "regexp must be 1 or 0",
		"q=a&case=":          "case must be 1 or 0",
		"q=a&scope=tests":    "scope must be production",
		"q=a&limit=0":        "limit must be an integer from 1 to 500",
		"q=a&limit=501":      "limit must be",
		"q=a&offset=-1":      "offset must be",
		"q=a&path=%2Fetc":    "path must be relative",
		"q=a&path=" + "%5Ba": "is not a path pattern",
		"q=a&editor=vi":      "editor must be one of",
		"q=a&first=x":        "first is for graphvein serve --project",
		"q=" + strings.Repeat("a", MaxTextPattern+1): "longer than 1000 bytes",
	} {
		rec := get(t, opt, http.MethodGet, searchTextPath+"?"+query, nil)
		if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "bad_request" || !strings.Contains(rec.Body.String(), reason) {
			t.Errorf("%.40s: %d %s", query, rec.Code, rec.Body)
		}
	}
	if rec := get(t, opt, http.MethodPost, searchTextPath+"?q=a", nil); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", rec.Code)
	}
}

// TestSearchTextPages: TX-6, TX-7. The pages of a search are its lines, once
// each and in order, and a file's count is the whole file's on every page.
func TestSearchTextPages(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := textFixture(t, map[string]string{
			".tools/a.ts": "// needle 1\n", "a/.hidden/b.ts": "// needle 1\n", "a/x.ts": "// needle 1\n// needle 2\n// needle 3\n", "z.ts": "// needle 1\n",
		})
		indexRoot(t, root, w)
		opt := testOptions(root, s)
		want := []string{"a/x.ts:1", "a/x.ts:2", "a/x.ts:3", "z.ts:1", ".tools/a.ts:1", "a/.hidden/b.ts:1"}
		if got := textPlaces(textGet(t, opt, "q=needle")); !reflect.DeepEqual(got, want) {
			t.Fatalf("order %v, want %v", got, want)
		}
		var paged []string
		for offset := range len(want) {
			r := textGet(t, opt, "q=needle&limit=1&offset="+itoa(offset))
			if r.Total != (TextCount{Lines: 6, Files: 4}) || len(r.Files) != 1 {
				t.Fatalf("page at %d: %+v", offset, r)
			}
			if f := r.Files[0]; f.File == "a/x.ts" && f.Lines != 3 {
				t.Errorf("page at %d: %d lines in a/x.ts", offset, f.Lines)
			}
			paged = append(paged, textPlaces(r)...)
		}
		if !reflect.DeepEqual(paged, want) {
			t.Errorf("pages %v", paged)
		}
		if r := textGet(t, opt, "q=needle&offset=6"); len(r.Files) != 0 || r.Total.Lines != 6 {
			t.Errorf("past the end: %+v", r)
		}
	})
}

// TestSearchTextParts: TX-8.
func TestSearchTextParts(t *testing.T) {
	for _, c := range []struct {
		line, expression, text string
		ranges                 [][2]int
		column                 int
	}{
		{"\t  retry(retry)  ", "retry", "retry(retry)", [][2]int{{0, 5}, {6, 11}}, 3},
		{"  ab", `^\s+a`, "ab", [][2]int{{0, 1}}, 0},
		{"é😀x", "x", "é😀x", [][2]int{{3, 4}}, 6},
		{"a  b", `\b`, "a  b", [][2]int{}, 0},
		{strings.Repeat("é", 300) + "x" + strings.Repeat("y", 300), "x", "…" + strings.Repeat("é", 66) + "x" + strings.Repeat("y", 133) + "…", [][2]int{{67, 68}}, 600},
		{"xx" + strings.Repeat("y", 300) + "xx", "xx", "xx" + strings.Repeat("y", 198) + "…", [][2]int{{0, 2}}, 0},
	} {
		text, ranges, column := shownText(c.line, regexp.MustCompile(c.expression))
		if text != c.text || !reflect.DeepEqual(ranges, c.ranges) || column != c.column {
			t.Errorf("%q in %.20q: %q %v %d", c.expression, c.line, text, ranges, column)
		}
	}
}

// TestSearchTextMasked: TX-10. The answer is the same for a right and a wrong
// guess, and the marks of the source view are those of the masked line.
func TestSearchTextMasked(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		const secret = "Zq8rT4vK2mXw9Lp3"
		root := textFixture(t, map[string]string{"settings.env": "\uFEFFNAME=shop\nDB_PASSWORD=" + secret + "\n"})
		indexRoot(t, root, w)
		opt := testOptions(root, s)
		for _, guess := range []string{secret, secret[:6], "Zq8rT4vK2mXw9Lp4"} {
			if r := textGet(t, opt, "scope=all&q="+guess); r.Total.Lines != 0 || len(r.Files) != 0 {
				t.Errorf("a credential is found: %+v", r.Files)
			}
		}
		r := textGet(t, opt, "scope=all&q=db_password")
		if len(r.Files) != 1 || r.Files[0].ID == nil {
			t.Fatalf("%+v", r.Files)
		}
		m := r.Files[0].Matches[0]
		if m.Text != "DB_PASSWORD="+strings.Repeat("*", len(secret)) || !reflect.DeepEqual(m.Ranges, [][2]int{{0, 11}}) {
			t.Errorf("%+v", m)
		}
		mark := url.QueryEscape("PASSWORD=(" + secret + `|\*+)`)
		b := getSource(t, opt, *r.Files[0].ID, "&from=1&regexp=1&mark="+mark)
		if want := []sourceMark{{Line: 2, Ranges: [][2]int{{3, 12 + len(secret)}}}}; !reflect.DeepEqual(b.Source.Marks, want) || b.Source.Lines[1] != m.Text {
			t.Errorf("source marks %+v of %q", b.Source.Marks, b.Source.Lines)
		}
		if b = getSource(t, opt, *r.Files[0].ID, "&from=1&mark="+secret); b.Source.Marks != nil {
			t.Errorf("a credential is marked: %+v", b.Source.Marks)
		}
	})
}

// TestSearchTextLimits: TX-11, TX-12.
func TestSearchTextLimits(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := textFixture(t, map[string]string{"gone.ts": "// needle\n", "long.ts": "// needle " + strings.Repeat("a", MaxTextLine) + "\n"})
		indexRoot(t, root, w)
		if err := os.Remove(filepath.Join(root, "gone.ts")); err != nil {
			t.Fatal(err)
		}
		opt := testOptions(root, s)
		r := textGet(t, opt, "q=needle")
		if r.NotRead != 1 || r.LongLines != 1 || r.NotReached != 0 || r.Searched != r.PathFiles-1 || r.TimeLimitSeconds != 10 {
			t.Errorf("%+v", r.textReach)
		}
		// The time is up before the search starts: every file is counted as
		// not reached, and nothing is said to be without a match.
		opt.textBudget = time.Nanosecond
		r = textGet(t, opt, "q=needle")
		if r.Searched+r.NotReached+r.NotRead != r.PathFiles || r.NotReached == 0 || r.TimeLimitSeconds != 10 {
			t.Errorf("without time %+v", r.textReach)
		}
	})
}

// TestSearchTextChanged: TX-13.
func TestSearchTextChanged(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := textFixture(t, nil)
		indexRoot(t, root, w)
		file := filepath.Join(root, "services", "orders", "src", "store.ts")
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, append([]byte("// moved\n"), src...), 0o644); err != nil {
			t.Fatal(err)
		}
		r := textGet(t, testOptions(root, s), "q=INSERT+INTO&path=services")
		if len(r.Files) != 1 || !r.Files[0].Changed || r.Files[0].Matches[0].Line != 3 || r.Files[0].Matches[0].In != nil || r.Files[0].Matches[0].IDE.Exact {
			t.Errorf("%+v", r.Files)
		}
		rec := httptest.NewRecorder()
		answerText(rec, httptest.NewRequest(http.MethodGet, searchTextPath, nil), Options{}, nil, ErrTextChanged)
		if rec.Code != http.StatusServiceUnavailable || errorCode(t, rec) != "index_changed" {
			t.Errorf("a file saved during the search: %d %s", rec.Code, rec.Body)
		}
	})
}

// cancellingStore cancels a request while the search reads the store.
type cancellingStore struct {
	store.Store
	cancel context.CancelFunc
}

func (c cancellingStore) FileHashes(ctx context.Context, repo string) (map[string]string, error) {
	hashes, err := c.Store.FileHashes(ctx, repo)
	c.cancel()
	return hashes, err
}

// TestSearchTextCancelled: TX-14. No file is read after the request is gone.
func TestSearchTextCancelled(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := textFixture(t, nil)
		indexRoot(t, root, w)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		req, err := parseTextSearch(url.Values{"q": {"orders"}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := searchTexts(ctx, []Options{testOptions(root, cancellingStore{s, cancel})}, req); !errors.Is(err, context.Canceled) {
			t.Errorf("error %v", err)
		}
		// Between two blocks of one file.
		pattern, err := compileText(TextQuery{Pattern: "needle"})
		if err != nil {
			t.Fatal(err)
		}
		if at, _ := pattern.find(ctx, "a.ts", []byte(strings.Repeat("needle\n", 5000))); len(at) != 0 {
			t.Errorf("%d lines found after the cancel", len(at))
		}
	})
}

// TestSearchTextProject: TX-15.
func TestSearchTextProject(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := copyProjectFixture(t)
		for _, m := range []string{"frontend", "backend"} {
			if err := os.WriteFile(filepath.Join(root, m, "needles.ts"), []byte("// needle one\n// needle two\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			indexRepository(t, filepath.Join(root, m), w, m)
		}
		project, err := config.LoadProject(root)
		if err != nil {
			t.Fatal(err)
		}
		opt := projectOptions(project, s)
		repositories := func(r searchTextResponse) (out []string) {
			for _, f := range r.Files {
				for _, m := range f.Matches {
					out = append(out, f.Repository+":"+itoa(m.Line))
				}
			}
			return out
		}
		r := textGet(t, opt, "q=needle&first=backend")
		if got := repositories(r); !reflect.DeepEqual(got, []string{"backend:1", "backend:2", "frontend:1", "frontend:2"}) || r.Project == nil || *r.Project != "users" {
			t.Errorf("%v in %v", got, r.Project)
		}
		if r.Total != (TextCount{4, 2}) || r.ByScope[TextProduction] != r.Total || r.Searched != r.Members[0].Searched+r.Members[1].Searched {
			t.Errorf("totals %+v", r)
		}
		// One page across the members.
		if got := repositories(textGet(t, opt, "q=needle&first=backend&offset=1&limit=2")); !reflect.DeepEqual(got, []string{"backend:2", "frontend:1"}) {
			t.Errorf("page %v", got)
		}
		if got := repositories(textGet(t, opt, "q=needle&first=backend&offset=3&limit=2")); !reflect.DeepEqual(got, []string{"frontend:2"}) {
			t.Errorf("last page %v", got)
		}
		one := textGet(t, opt, "q=needle&repository=backend")
		if one.Project != nil || len(one.Members) != 1 || one.Total.Lines != 2 {
			t.Errorf("one member %+v", one)
		}
		for _, bad := range []string{"q=needle&first=nope", "q=needle&first=backend&repository=backend", "q=needle&repository=nope", "q=&first=backend"} {
			if rec := get(t, opt, http.MethodGet, searchTextPath+"?"+bad, nil); rec.Code != http.StatusBadRequest {
				t.Errorf("%s: %d", bad, rec.Code)
			}
		}
		// One budget for all members.
		short := opt
		short.textBudget = time.Nanosecond
		if r := textGet(t, short, "q=needle"); r.NotReached == 0 || r.Members[1].NotReached != r.Members[1].PathFiles {
			t.Errorf("without time %+v", r.Members)
		}
		noCheckout := project
		noCheckout.Members = append([]config.Member(nil), project.Members...)
		noCheckout.Members[1].Checkout = false
		r = textGet(t, projectOptions(noCheckout, s), "q=needle")
		if m := r.Members[1]; m.Checkout || !m.Indexed || m.Searched != 0 || m.IDE.Available || r.Total.Lines != 2 {
			t.Errorf("without a checkout %+v", r)
		}
	})
}

// TestSearchTextReader: TX-17.
func TestSearchTextReader(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := textFixture(t, nil)
		indexRoot(t, root, w)
		opt := testOptions(root, s)
		r := NewReader(opt)
		defer r.Close()
		q := url.Values{"q": {"orders"}}
		got, err := r.Read(context.Background(), searchTextPath, q)
		if err != nil {
			t.Fatal(err)
		}
		want := get(t, opt, http.MethodGet, searchTextPath+"?"+q.Encode(), nil)
		if string(got) != strings.TrimSpace(want.Body.String()) {
			t.Errorf("reader %s\nHTTP %s", got, want.Body)
		}
	})
}
