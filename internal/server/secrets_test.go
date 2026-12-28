package server

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/egress"
	"github.com/graphvein/graphvein/internal/secretmask/planted"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

const secretsFixture = "../../testdata/fixtures/secrets-in-code"

// TestNoCredentialInTheIndex plants a distinct value in every place a
// literal of a repository can enter an index and looks for all of them in
// the whole store, the log and every GET answer (ADR 0122).
func TestNoCredentialInTheIndex(t *testing.T) {
	root := t.TempDir()
	values := planted.Write(t, secretsFixture, root, true)
	if len(values.Secret) < 200 {
		t.Fatalf("%d planted values", len(values.Secret))
	}
	var log bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(before)
	none := func(t *testing.T, where string, text []byte) {
		t.Helper()
		if found := values.Find(text); len(found) > 0 {
			sort.Strings(found)
			t.Errorf("%s holds %v", where, found)
		}
	}
	// shown is none for an answer that holds the lines of the source view.
	shown := func(t *testing.T, where string, text []byte) {
		t.Helper()
		for _, label := range values.Find(text) {
			if !planted.ShownInSource[label] {
				t.Errorf("%s shows %s", where, label)
			}
		}
	}
	runBackends(t, root, func(t *testing.T, rb runBackend) {
		ctx := context.Background()
		// A second run and a run after an edit fill the journal and
		// replay the cache.
		calls := filepath.Join(root, "web", "src", "calls.ts")
		source, err := os.ReadFile(calls)
		if err != nil {
			t.Fatal(err)
		}
		defer os.WriteFile(calls, source, 0o644)
		w, err := rb.open(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Pin(ctx, "fixture", 1, "before", 10); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(calls, append([]byte("// moved\n"), bytes.Replace(source, []byte("lang=en"), []byte("lang=de"), 1)...), 0o644); err != nil {
			t.Fatal(err)
		}
		indexRoot(t, root, w)
		dump, err := w.Dump(ctx, "fixture")
		if err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		for name, data := range storedBytes(t, rb) {
			none(t, name, data)
		}

		var logs bytes.Buffer
		h := newIndexHandler(Options{Store: rb.read, Repository: "fixture", Root: root, Now: fixedNow, Logger: slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))})
		// The settings editor holds the text of graphvein.yaml it saves
		// again, and a preview shows the lines an answer changes in it: a
		// masked text would replace the file's.
		editorText := func(body []byte) []byte {
			for _, label := range []string{"config-comment", "config-comment-query"} {
				body = bytes.ReplaceAll(body, []byte(values.Secret[label]), nil)
			}
			return body
		}
		asked, answered := 0, 0
		get := func(target string) []byte {
			req := httptest.NewRequest(http.MethodGet, target, nil)
			req.Host = testHost
			rec := httptest.NewRecorder()
			h.serve(rec, req)
			asked++
			if rec.Code == http.StatusOK {
				answered++
			}
			return rec.Body.Bytes()
		}
		post := func(path string, body []byte) *httptest.ResponseRecorder {
			req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
			req.Host = testHost
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			h.serve(rec, req)
			return rec
		}
		paths := append([]string{serviceNamePath, serviceNamePath + "?folder=tools", questionsPath, questionsPreviewPath, searchPath, unreadPath, frameworksNotReadPath, leftOutFoldersPath, servicesPath, configPath, openapiPath, explorerValuesPath, ignorePath,
			tryItEnvironmentsPath, tryItSuggestionsPath, "/api/v0/status", changesBasesPath, changesSummaryPath, changesItemsPath, changesImpactPath, changesRefsPath}, ReadPaths...)
		for p := range newAPIRoutes(Options{Store: rb.read, Repository: "fixture", Root: root, Now: fixedNow}) {
			paths = append(paths, p)
		}
		for _, p := range paths {
			for _, q := range []string{"", "?detail=full&limit=500", "?scope=all&limit=500", "?transport=cli", "?transport=mcp", "?base=pin:before", "?base=previous&limit=500", "?q=https", "?q=token", "?download=1"} {
				body := get(p + q)
				if p == configPath {
					body = editorText(body)
				}
				if p == searchTextPath {
					// The lines of the source view, with what it shows.
					shown(t, "GET "+p+q, body)
					continue
				}
				none(t, "GET "+p+q, body)
			}
		}
		for _, n := range dump.Nodes {
			id := url.QueryEscape(n.Identity)
			for _, p := range []string{"/api/v0/api/endpoint", "/api/v0/api/flow", "/api/v0/schema/table", "/api/v0/schema/migration", "/api/v0/architecture/component", "/api/v0/architecture/chain", changesImpactPath, explorerValuesPath} {
				none(t, "GET "+p+" of "+n.Identity, get(p+"?id="+id))
			}
			if n.Kind == "file" {
				// The whole file is shown for a file node.
				shown(t, "the source of "+n.File, get("/api/v0/source?context=50&id="+id))
				shown(t, "a page of "+n.File, get("/api/v0/source?from=1&mark=s&id="+id))
			}
		}
		// The previews of the Help panel: every answer offered for every
		// question, a typed one, and taking an answer back.
		var questions questionsResponse
		if err := json.Unmarshal(get(questionsPath+"?limit=500"), &questions); err != nil {
			t.Fatal(err)
		}
		previews := 0
		for _, q := range append(questions.Questions.Items, questions.Stale.Items...) {
			answers := []previewRequest{{Kind: q.Kind, Key: q.Key, Value: "/v1"}, {Kind: q.Kind, Key: q.Key, Action: "remove"}}
			for _, p := range q.Presets {
				answers = append(answers, previewRequest{Kind: q.Kind, Key: q.Key, Preset: p.ID})
			}
			for _, a := range answers {
				body, err := json.Marshal(a)
				if err != nil {
					t.Fatal(err)
				}
				rec := post(questionsPreviewPath, body)
				if rec.Code == http.StatusOK {
					previews++
				}
				none(t, fmt.Sprintf("the preview of %+v", a), editorText(rec.Body.Bytes()))
			}
		}
		if previews == 0 {
			t.Error("no preview was answered")
		}
		// The panel that names a service: its previews, and the check of an
		// address typed as a URL with a password.
		typed := "http://svc:" + values.Secret["tools-default"] + "@tools:4000/in/" + values.Secret["tools-default-path"]
		for _, a := range []struct {
			path string
			body any
		}{
			{serviceNamePath, nameRequest{Folder: "tools", Service: "billing"}},
			{serviceNamePath, nameRequest{Folder: "tools", Service: "tools", Addresses: &[]string{"tools:4000", "elsewhere:4000"}}},
			{serviceNamePath, nameRequest{Folder: "tools", Service: "tools", Addresses: &[]string{}}},
			{serviceNamePath, nameRequest{Folder: "tools", Action: "remove"}},
			{serviceNamePath, nameRequest{Folder: "tools", Service: "tools", Addresses: &[]string{typed}}},
			{serviceAddressPath, addressRequest{Folder: "tools", Service: "tools", Address: "elsewhere:4000"}},
			{serviceAddressPath, addressRequest{Folder: "tools", Service: "tools", Address: typed}},
		} {
			body, err := json.Marshal(a.body)
			if err != nil {
				t.Fatal(err)
			}
			rec := post(a.path, body)
			if rec.Code != http.StatusOK && !bytes.Contains(body, []byte("svc:")) {
				t.Errorf("POST %s %s: %d %s", a.path, body, rec.Code, rec.Body)
			}
			none(t, "POST "+a.path, editorText(rec.Body.Bytes()))
		}
		if answered < 200 {
			t.Errorf("%d of %d requests answered", answered, asked)
		}
		none(t, "the server's log", logs.Bytes())
	})
	none(t, "the log", log.Bytes())
}

// TestMaskingChangesNoLink compares the index of the planted fixture with
// the index of the same tree holding ordinary words.
func TestMaskingChangesNoLink(t *testing.T) {
	shape := func(secrets bool) (nodes, edges, statuses []string) {
		root := t.TempDir()
		planted.Write(t, secretsFixture, root, secrets)
		sqliteStore(t, func(s store.Store) {
			indexRoot(t, root, s)
			dump, err := s.Dump(context.Background(), "fixture")
			if err != nil {
				t.Fatal(err)
			}
			at := map[string]string{}
			for _, n := range dump.Nodes {
				line := 0
				if n.Span != nil {
					line = n.Span.StartLine
				}
				at[n.Identity] = fmt.Sprint(n.Kind, " ", n.File, ":", line)
				nodes = append(nodes, at[n.Identity])
				if n.Kind != "client_call" {
					continue
				}
				var a struct {
					Status, Base string
					Paths        []struct {
						Status, Match string
						Count         int `json:"candidate_count"`
					}
				}
				data, _ := json.Marshal(n.Attributes)
				if err := json.Unmarshal(data, &a); err != nil {
					t.Fatal(err)
				}
				statuses = append(statuses, fmt.Sprint(at[n.Identity], a))
			}
			for _, e := range dump.Edges {
				edges = append(edges, fmt.Sprint(e.Kind, " ", at[e.Source], " ", at[e.Target], " ", e.Provenance, " ", e.Confidence))
			}
		})
		for _, l := range [][]string{nodes, edges, statuses} {
			sort.Strings(l)
		}
		return
	}
	n1, e1, s1 := shape(true)
	n2, e2, s2 := shape(false)
	for _, c := range []struct {
		what string
		a, b []string
	}{{"nodes", n1, n2}, {"edges", e1, e2}, {"call statuses", s1, s2}} {
		if len(c.a) == 0 || strings.Join(c.a, "\n") != strings.Join(c.b, "\n") {
			t.Errorf("%s differ:\n%s", c.what, difference(c.a, c.b))
		}
	}
}

func difference(a, b []string) string {
	count := map[string]int{}
	for _, s := range a {
		count[s]++
	}
	for _, s := range b {
		count[s]--
	}
	var out []string
	for s, n := range count {
		if n != 0 {
			out = append(out, fmt.Sprintf("%+d %s", n, s))
		}
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

// TestMaskedCallsStayApart: two calls that differ only in a credential are
// two calls, and a segment that stands in a route of the repository is
// shown and linked.
func TestMaskedCallsStayApart(t *testing.T) {
	root := t.TempDir()
	values := planted.Write(t, secretsFixture, root, true)
	sqliteStore(t, func(s store.Store) {
		indexRoot(t, root, s)
		dump, err := s.Dump(context.Background(), "fixture")
		if err != nil {
			t.Fatal(err)
		}
		names, linked := map[string]contract.Node{}, map[string]string{}
		for _, n := range dump.Nodes {
			if n.Kind == "client_call" {
				names[n.QualifiedName] = n
			}
		}
		for _, e := range dump.Edges {
			if e.Kind == "calls_route" {
				linked[e.Source] = e.Target
			}
		}
		for _, want := range []string{
			`direct.GET 'https://api.example.net/api/items?page=1&token={redacted}'`, `direct.GET 'https://api.example.net/api/items?page=1&token={redacted}'@2`,
			`direct.GET '/api/hooks/{redacted}/run'`, `direct.GET '/api/hooks/{redacted}/run'@2`, `direct.GET '/api/items?page=2&lang=en'`,
			`direct.POST '/hooks/` + values.Shown["express-path"] + `'`,
		} {
			n, ok := names[want]
			if !ok || linked[n.Identity] == "" {
				t.Errorf("%s: stored %v, linked to %q", want, ok, linked[n.Identity])
			}
		}
	})
}

func sqliteStore(t *testing.T, use func(store.Store)) {
	t.Helper()
	s, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	use(s)
}

// storedBytes is everything the store holds: the bytes of every SQLite
// file, or every row of the Postgres schema as text.
func storedBytes(t *testing.T, rb runBackend) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	if rb.dir != "" {
		files, err := os.ReadDir(rb.dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			data, err := os.ReadFile(filepath.Join(rb.dir, f.Name()))
			if err != nil {
				t.Fatal(err)
			}
			out[f.Name()] = data
		}
		return out
	}
	db, err := egress.OpenPostgres(strings.TrimPrefix(rb.holder, "postgres "), nil)
	if err != nil {
		t.Fatal("invalid test database URL")
	}
	defer db.Close()
	var tables []string
	rows, err := db.Query("SELECT table_name FROM information_schema.tables WHERE table_schema=current_schema()")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	rows.Close()
	if len(tables) < 10 {
		t.Fatalf("tables %v", tables)
	}
	for _, name := range tables {
		var all sql.NullString
		if err := db.QueryRow("SELECT string_agg(t::text, E'\\n') FROM " + name + " t").Scan(&all); err != nil {
			t.Fatal(err)
		}
		out["table "+name] = []byte(all.String)
	}
	return out
}
