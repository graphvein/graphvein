package server

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/helpkind"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

// helpRoot copies the help-read-more fixture, restoring the inert names of
// its environment files (_env.* to .env.*, the fixture README's mapping).
func helpRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/help-read-more")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"production", "development"} {
		if err := os.Rename(filepath.Join(root, "web", "_env."+name), filepath.Join(root, "web", ".env."+name)); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// helpServer serves the indexed fixture with one handler (one session
// token for the guarded edits).
type helpServer struct {
	*explorerServer
	root  string
	write store.Store
}

func newHelpServer(t *testing.T, write, read store.Store) *helpServer {
	t.Helper()
	return newHelpServerAt(t, helpRoot(t), write, read)
}

// newHelpServerAt serves the repository at root.
func newHelpServerAt(t *testing.T, root string, write, read store.Store) *helpServer {
	t.Helper()
	indexRoot(t, root, write)
	hs := &helpServer{explorerServer: &explorerServer{t: t, h: NewHandler(testOptions(root, read), testHosts)}, root: root, write: write}
	var cfg configResponse
	rec := hs.do(http.MethodGet, configPath, "", nil)
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &cfg) != nil {
		t.Fatalf("GET config: %d %s", rec.Code, rec.Body)
	}
	hs.token = cfg.Token
	return hs
}

func (hs *helpServer) questions(query string) questionsResponse {
	hs.t.Helper()
	rec := hs.do(http.MethodGet, questionsPath+query, "", nil)
	if rec.Code != 200 {
		hs.t.Fatalf("GET %s: %d %s", questionsPath+query, rec.Code, rec.Body)
	}
	var out questionsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		hs.t.Fatal(err)
	}
	return out
}

func (hs *helpServer) preview(body string) (int, previewResponse, string) {
	hs.t.Helper()
	rec := hs.do(http.MethodPost, questionsPreviewPath, body, nil)
	var out previewResponse
	if rec.Code == 200 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			hs.t.Fatal(err)
		}
	}
	return rec.Code, out, rec.Body.String()
}

// confirm writes a preview's text through the guarded edit of its file:
// a preview of the edit, then the apply with its result hash.
func (hs *helpServer) confirm(p previewResponse) {
	hs.t.Helper()
	if p.Text == nil {
		hs.t.Fatalf("nothing to confirm: %+v", p)
	}
	text, _ := json.Marshal(*p.Text)
	path := configPath
	if p.File == ignoreFile {
		path = ignorePath
	}
	first := hs.do(http.MethodPost, path, `{"base_hash":"`+p.BaseHash+`","text":`+string(text)+`}`, nil)
	var pre struct {
		ResultHash    string `json:"result_hash"`
		ReindexNeeded bool   `json:"reindex_needed"`
	}
	if first.Code != 200 || json.Unmarshal(first.Body.Bytes(), &pre) != nil {
		hs.t.Fatalf("edit preview %s: %d %s", path, first.Code, first.Body)
	}
	if !pre.ReindexNeeded {
		hs.t.Errorf("%s: a declaration is an index input (row HR-14)", path)
	}
	applied := hs.do(http.MethodPost, path, `{"base_hash":"`+p.BaseHash+`","text":`+string(text)+`,"apply":true,"result_hash":"`+pre.ResultHash+`"}`, nil)
	if applied.Code != 200 {
		hs.t.Fatalf("edit apply %s: %d %s", path, applied.Code, applied.Body)
	}
}

func questionOf(t *testing.T, r questionsResponse, kind string) helpkind.Question {
	t.Helper()
	for _, q := range r.Questions.Items {
		if q.Kind == kind {
			return q
		}
	}
	t.Fatalf("no %s question in %+v", kind, r.Questions.Items)
	return helpkind.Question{}
}

const helpHop = "mount:server/api.go#API%20r.Route%28base%29"

// TestQuestionsFixture checks the questions of the help-read-more fixture
// (rows HR-2, HR-3, HR-6, HR-7, HR-13, HR-15, HR-16, HR-20, HR-21, HR-29,
// HR-32, HR-33): one question per kind with its stored key, the presets
// found while indexing ordered by evidence and none pre-selected, an
// example from the fixture's own paths, and the environments section.
func TestQuestionsFixture(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		hs := newHelpServer(t, write, read)
		r := hs.questions("")
		if !r.Available || r.Questions.Total != 4 || len(r.Kinds) != len(helpkind.Kinds) {
			t.Fatalf("questions %+v kinds %+v", r.Questions, r.Kinds)
		}
		prefix := questionOf(t, r, helpkind.RoutePrefix)
		if prefix.Key != helpHop || prefix.Records != 3 || len(prefix.Presets) != 1 || prefix.Presets[0].Value != "/api" || prefix.Presets[0].Count != 3 {
			t.Errorf("route prefix %+v", prefix)
		}
		if prefix.Answer.Example != "/api" || !strings.Contains(prefix.Answer.Result, " /api/hrm/") || strings.Contains(prefix.Answer.Result, "/api/api") || !strings.Contains(prefix.Question, "server/api.go:15") || prefix.Gain.Parts["routes_placed"] != 3 || prefix.Gain.Parts["links_changed"] != 4 {
			t.Errorf("route prefix question %q answer %+v gain %+v", prefix.Question, prefix.Answer, prefix.Gain)
		}
		// The hint is one plain sentence; the technical rule is in More.
		for _, q := range r.Questions.Items {
			if q.Answer.Hint == "" || strings.Count(q.Answer.Hint, ". ") > 0 || strings.Contains(q.Answer.Hint, "${") || q.Answer.More == "" {
				t.Errorf("%s answer %+v", q.Kind, q.Answer)
			}
		}
		env := questionOf(t, r, helpkind.EnvBase)
		if env.Key != "import.meta.env.VITE_HRM_API" || len(env.Presets) != 2 || env.Presets[0].Value != "/api" || env.Presets[0].Environment != "production" || env.Presets[1].Environment != "development" {
			t.Errorf("env base %+v", env.Presets)
		}
		if env.Answer.Example != "/api" || !strings.HasPrefix(env.Answer.Result, "/api/") || strings.Contains(env.Answer.Result, "/api/api") || !strings.HasPrefix(env.Question, "What value does `import.meta.env.VITE_HRM_API` hold") {
			t.Errorf("env base question %q answer %+v", env.Question, env.Answer)
		}
		if len(env.DependsOn) != 1 || env.DependsOn[0] != helpHop {
			t.Errorf("env base depends on %v", env.DependsOn)
		}
		wrapper := questionOf(t, r, helpkind.ClientWrapper)
		if wrapper.Key != "function:web/api.ts#fetchData" || wrapper.Records != 2 || len(wrapper.Presets) < 2 || wrapper.Presets[0].ID != "argument:0:method1" {
			t.Errorf("wrapper %+v", wrapper)
		}
		ignore := questionOf(t, r, helpkind.IgnoreFolder)
		if ignore.Key != "static/web/" || ignore.Gain.Unit != helpkind.UnitLeftOut {
			t.Errorf("ignore %+v", ignore)
		}
		// Row HR-5: reads-more questions rank before left-out ones.
		if last := r.Questions.Items[len(r.Questions.Items)-1]; last.Kind != helpkind.IgnoreFolder {
			t.Errorf("last question %s", last.Kind)
		}
		files := map[string]helpkind.EnvFileDoc{}
		for _, f := range r.Environments.Files {
			files[f.File] = f
		}
		if f := files["web/.env.production"]; f.Environment != "production" || f.Label != "production (web)" || f.State != "read" || f.Keys != 4 || f.NotListed != 1 {
			t.Errorf("env file %+v", f)
		}
		rows := map[string]helpkind.EnvRow{}
		for _, row := range r.Environments.Rows {
			rows[row.Key] = row
		}
		if row := rows["VITE_HRM_API"]; row.Why != "base" || row.UsedBy != 2 || len(row.Values) != 2 {
			t.Errorf("VITE_HRM_API row %+v", row)
		}
		if row := rows["PORT"]; row.Why != "port" || len(row.Values) != 1 || row.Values[0].Kind != "port" {
			t.Errorf("PORT row %+v", row)
		}
		if _, listed := rows["VITE_HRM_TOKEN"]; listed {
			t.Error("a key no call names, no port and no URL is counted, not listed")
		}
	})
}

// TestQuestionsSecrets: rows HR-8 and HR-34. A value the classifier
// withholds is shown as "hidden: <rule>" with its file and line and never
// leaves the server, a URL value is shown masked (its user information
// {redacted}); a typed base for a secret-looking variable is refused.
func TestQuestionsSecrets(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		hs := newHelpServer(t, write, read)
		rec := hs.do(http.MethodGet, questionsPath, "", nil)
		body := rec.Body.String()
		for _, secret := range []string{"demo:demo", "planted-hrm-token-0123456789"} {
			if strings.Contains(body, secret) {
				t.Errorf("the questions body holds the hidden value %q", secret)
			}
		}
		var r questionsResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		found := false
		for _, row := range r.Environments.Rows {
			if row.Key == "UPSTREAM_URL" {
				found = len(row.Values) == 1 && row.Values[0].Value != nil && *row.Values[0].Value == "https://{redacted}@upstream.example.invalid" && row.Values[0].Hidden == nil && row.Values[0].Line == 4
			}
		}
		if !found {
			t.Errorf("UPSTREAM_URL is not listed masked (SEC-2): %+v", r.Environments.Rows)
		}
	})
	// Section 6 rule 5 on a synthetic question.
	out := previewResponse{Summary: map[string]int{}, Source: "other", Value: "/x"}
	d := &helpData{}
	if err := d.previewEnvBase(&out, &helpkind.Question{Key: "process.env.API_TOKEN"}, nil, ""); err != nil || out.Refused == nil || !strings.Contains(*out.Refused, "SEC-1") {
		t.Errorf("a typed base for a secret-looking variable: %+v", out)
	}
}

// TestQuestionsLimit: row HR-4.
func TestQuestionsLimit(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		hs := newHelpServer(t, write, read)
		r := hs.questions("?limit=1")
		if r.Questions.Total != 4 || !r.Questions.Truncated || len(r.Questions.Items) != 1 {
			t.Errorf("limit 1: %+v", r.Questions)
		}
		if k := hs.questions("?kind=env_base"); k.Questions.Total != 1 || k.Questions.Items[0].Kind != helpkind.EnvBase {
			t.Errorf("kind filter %+v", k.Questions)
		}
		for _, bad := range []string{"?limit=0", "?limit=501", "?kind=condition"} {
			if rec := hs.do(http.MethodGet, questionsPath+bad, "", nil); rec.Code != http.StatusBadRequest {
				t.Errorf("%s: %d", bad, rec.Code)
			}
		}
	})
}

// TestQuestionsEnvironmentsNeverNull: a repository without environment
// files answers an empty list, never null.
func TestQuestionsEnvironmentsNeverNull(t *testing.T) {
	d := &helpData{envFiles: map[string][]helpkind.EnvEntry{}}
	raw, err := json.Marshal(d.environments())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"files":[]`) || !strings.Contains(string(raw), `"rows":[]`) {
		t.Fatalf("environments %s", raw)
	}
}

// TestQuestionsRank: row HR-5.
func TestQuestionsRank(t *testing.T) {
	used, stale := &helpkind.Declared{Used: true}, &helpkind.Declared{}
	list := []helpkind.Question{
		{Kind: helpkind.IgnoreFolder, Key: "a", Gain: helpkind.Gain{Unit: helpkind.UnitLeftOut, Total: 900}},
		{Kind: helpkind.EnvBase, Key: "b", Gain: helpkind.Gain{Unit: helpkind.UnitReadsMore, Total: 5}},
		{Kind: helpkind.RoutePrefix, Key: "c", Gain: helpkind.Gain{Unit: helpkind.UnitReadsMore, Total: 5}},
		{Kind: helpkind.RoutePrefix, Key: "d", Gain: helpkind.Gain{Unit: helpkind.UnitReadsMore, Total: 50}, Declared: used},
		{Kind: helpkind.ClientWrapper, Key: "e", Gain: helpkind.Gain{Unit: helpkind.UnitReadsMore, Total: 1}, Declared: stale},
		{Kind: helpkind.ClientWrapper, Key: "f", Gain: helpkind.Gain{Unit: helpkind.UnitReadsMore, Total: 7}},
	}
	helpkind.Rank(list)
	var got []string
	for _, q := range list {
		got = append(got, q.Key)
	}
	if strings.Join(got, "") != "efcbad" {
		t.Errorf("rank %v", got)
	}
}

// TestQuestionsPreview: rows HR-9, HR-18, HR-23. A preset prefix is
// previewed exactly (the matcher rerun: four links leave the
// unknown-prefix tier for an exact one); a typed value the index does not
// know is previewed with the "not found in the index" note; a malformed
// one is refused; an origin base changes no link.
func TestQuestionsPreview(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		hs := newHelpServer(t, write, read)
		code, p, body := hs.preview(`{"kind":"route_prefix","key":"` + helpHop + `","preset":"calls:/api"}`)
		if code != 200 || p.Class != helpkind.PreviewExact || p.Summary["links_changed"] != 4 || p.Text == nil || !strings.Contains(*p.Text, "routes:\n  prefixes:") || !p.InIndex || p.Note != nil {
			t.Fatalf("preset preview %d %s", code, body)
		}
		for _, it := range p.Items.Items {
			if it.After == nil || it.After.Confidence == nil || *it.After.Confidence != 0.9 || !contains(it.After.Assumes, routes.AssumeDeclaredPrefix) {
				t.Errorf("item %+v after %+v", it, it.After)
			}
		}
		_, typed, _ := hs.preview(`{"kind":"route_prefix","key":"` + helpHop + `","value":"/api"}`)
		if typed.Source != "preset" || !typed.InIndex {
			t.Errorf("a typed value the index knows is its preset: %+v", typed)
		}
		_, other, _ := hs.preview(`{"kind":"route_prefix","key":"` + helpHop + `","value":"/v9"}`)
		if other.Source != "other" || other.InIndex || other.Note == nil || !strings.Contains(*other.Note, "the index does not suggest this value") || other.Text == nil {
			t.Errorf("unknown value %+v", other)
		}
		_, bad, _ := hs.preview(`{"kind":"route_prefix","key":"` + helpHop + `","value":"/api/"}`)
		if bad.Refused == nil || bad.Text != nil {
			t.Errorf("trailing slash %+v", bad)
		}
		_, origin, _ := hs.preview(`{"kind":"env_base","key":"import.meta.env.VITE_HRM_API","preset":"env:web/.env.development:1"}`)
		if origin.Note == nil || origin.Items.Total != 0 || origin.Text == nil || !strings.Contains(*origin.Text, "use: development") {
			t.Errorf("origin base %+v", origin)
		}
		_, envPath, _ := hs.preview(`{"kind":"env_base","key":"import.meta.env.VITE_HRM_API","preset":"env:web/.env.production:1"}`)
		// Alone, the base changes no link: the routes below the hop have
		// no full path until the prefix is declared too (depends_on).
		if envPath.Summary["links_changed"] != 0 || envPath.Text == nil || !strings.Contains(*envPath.Text, "production: /api") {
			t.Errorf("env path base %+v", envPath)
		}
		if code, _, _ := hs.preview(`{"kind":"route_prefix","key":"mount:nope","value":"/x"}`); code != http.StatusNotFound {
			t.Errorf("unknown key %d", code)
		}
		if code, _, _ := hs.preview(`{"kind":"route_prefix","key":"` + helpHop + `"}`); code != http.StatusBadRequest {
			t.Errorf("no answer %d", code)
		}
	})
}

// TestQuestionsWrite: rows HR-10, HR-14, HR-17. The confirm writes
// through POST /api/v0/config; the index is "settings changed" until the
// next run, after which the question shows the declaration used and the
// links carry it.
func TestQuestionsWrite(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		hs := newHelpServer(t, write, read)
		_, p, _ := hs.preview(`{"kind":"route_prefix","key":"` + helpHop + `","preset":"calls:/api"}`)
		hs.confirm(p)
		data, _ := os.ReadFile(filepath.Join(hs.root, config.File))
		if !strings.Contains(string(data), "value: /api") {
			t.Fatalf("graphvein.yaml %s", data)
		}
		if r := hs.questions(""); r.Settings == nil || r.Settings.State != config.IndexSettingsChanged || !contains(r.Settings.ChangedKeys, config.RoutePrefixesInputKey) {
			t.Errorf("settings before re-index %+v", r.Settings)
		}
		indexRoot(t, hs.root, hs.write)
		r := hs.questions("")
		q := questionOf(t, r, helpkind.RoutePrefix)
		if q.Declared == nil || !q.Declared.Used || q.Declared.Value != "/api" {
			t.Errorf("declared %+v", q.Declared)
		}
		if r.Settings == nil || r.Settings.State != config.IndexSettingsUnchanged {
			t.Errorf("settings after re-index %+v", r.Settings)
		}
		// The ignore answer writes .graphveinignore through POST
		// /api/v0/ignore.
		_, ig, _ := hs.preview(`{"kind":"ignore_folder","key":"static/web/","preset":"yes"}`)
		hs.confirm(ig)
		if data, _ := os.ReadFile(filepath.Join(hs.root, ignoreFile)); string(data) != "/static/web/\n" {
			t.Errorf(".graphveinignore %q", data)
		}
	})
}

// TestIgnoreEdit checks the guards of POST /api/v0/ignore.
func TestIgnoreEdit(t *testing.T) {
	s, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	root := t.TempDir()
	es := &explorerServer{t: t, h: NewHandler(testOptions(root, s), testHosts)}
	if rec := es.do(http.MethodPost, ignorePath, `{"base_hash":"absent","text":"/x/\n"}`, nil); rec.Code != http.StatusForbidden {
		t.Errorf("no token: %d", rec.Code)
	}
	var cfg configResponse
	_ = json.Unmarshal(es.do(http.MethodGet, configPath, "", nil).Body.Bytes(), &cfg)
	es.token = cfg.Token
	if rec := es.do(http.MethodPost, ignorePath, `{"base_hash":"absent","text":"/x/\n"}`, map[string]string{"RemoteAddr": "10.0.0.2:1"}); rec.Code != http.StatusForbidden {
		t.Errorf("not loopback: %d", rec.Code)
	}
	if rec := es.do(http.MethodPost, ignorePath, `{"base_hash":"sha256:00","text":"/x/\n"}`, nil); rec.Code != http.StatusConflict {
		t.Errorf("stale base: %d", rec.Code)
	}
	rec := es.do(http.MethodPost, ignorePath, `{"base_hash":"absent","text":"/x/\n","apply":true,"result_hash":"sha256:00"}`, nil)
	if rec.Code != http.StatusConflict {
		t.Errorf("wrong result hash: %d", rec.Code)
	}
	if _, err := os.Stat(filepath.Join(root, ignoreFile)); err == nil {
		t.Error("a refused edit wrote the file")
	}
}

// TestQuestionsStale: row HR-12. A declaration whose hop changed is listed
// first, not used, and applies to nothing.
func TestQuestionsStale(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		hs := newHelpServer(t, write, read)
		stale := "version: 1\nroutes:\n  prefixes:\n    - hop: " + helpHop + "\n      value: /api\n      registration: sha256:" + strings.Repeat("0", 64) + "\n"
		if err := os.WriteFile(filepath.Join(hs.root, config.File), []byte(stale), 0o644); err != nil {
			t.Fatal(err)
		}
		indexRoot(t, hs.root, hs.write)
		r := hs.questions("")
		if r.Stale.Total != 1 || r.Questions.Items[0].Key != helpHop || r.Questions.Items[0].Declared == nil || r.Questions.Items[0].Declared.Used {
			t.Errorf("stale %+v first %+v", r.Stale, r.Questions.Items[0])
		}
	})
}

// TestQuestionsWrapper: rows HR-24..HR-26. The wrapper's parameters are
// the presets (URL argument with a method rule); the confirm writes a
// clients.wrappers entry, and the next index adds the declared calls.
func TestQuestionsWrapper(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		hs := newHelpServer(t, write, read)
		_, p, body := hs.preview(`{"kind":"client_wrapper","key":"function:web/api.ts#fetchData","preset":"argument:0:method1"}`)
		if p.Class != helpkind.PreviewEstimated || p.Text == nil || !strings.Contains(*p.Text, "function: fetchData") || !strings.Contains(*p.Text, "property: method") || p.Summary["calls_added"] != 2 {
			t.Fatalf("wrapper preview %s", body)
		}
		_, no, _ := hs.preview(`{"kind":"client_wrapper","key":"function:web/api.ts#fetchData","preset":"no"}`)
		if no.Refused == nil {
			t.Errorf("no writes nothing: %+v", no)
		}
		hs.confirm(p)
		indexRoot(t, hs.root, hs.write)
		calls, err := read.Nodes(context.Background(), "fixture", store.Query{Kind: "client_call", File: "web/calls.ts"})
		if err != nil {
			t.Fatal(err)
		}
		declared := 0
		for _, c := range calls {
			if c.Attributes["declared_wrapper"] != nil {
				declared++
			}
		}
		if declared != 2 {
			t.Errorf("%d declared calls after the answer, want 2", declared)
		}
		// Row HR-36: the answered question stays listed with its answer.
		w := questionOf(t, hs.questions(""), helpkind.ClientWrapper)
		if w.Declared == nil || !w.Declared.Used || !strings.Contains(w.Declared.Value, "argument 1") || w.Declared.Reason != nil {
			t.Errorf("answered wrapper %+v", w.Declared)
		}
	})
}

// TestQuestionsUnplaced: rows HR-27, HR-28 on synthetic stored calls.
func TestQuestionsUnplaced(t *testing.T) {
	call := func(id, key string) contract.Node {
		return contract.Node{Identity: id, Kind: "client_call", File: "svc/a.py", Name: id, Span: &contract.Span{StartLine: 3}, Attributes: map[string]any{"status": "unplaced", "base_env": key}}
	}
	calls := []contract.Node{call("c1", "BILLING_URL"), call("c2", "BILLING_URL"), call("c3", "MAILER_URL"),
		{Identity: "c4", Kind: "client_call", Attributes: map[string]any{"status": "linked", "base_env": "X"}}}
	got := unplacedQuestions(calls, nil, config.Config{Clients: config.Clients{ExternalBases: []string{"MAILER_URL"}}})
	if len(got) != 2 || got[0].Key != "BILLING_URL" || got[0].Records != 2 || got[0].Presets[0].ID != "external" || got[0].Declared != nil {
		t.Fatalf("unplaced %+v", got)
	}
	// Row HR-36: the answered key stays listed with its answer.
	if got[1].Key != "MAILER_URL" || got[1].Declared == nil || got[1].Declared.Value != "external" {
		t.Errorf("answered %+v", got[1])
	}
	out := previewResponse{Summary: map[string]int{}, Value: "external"}
	d := &helpData{cfgText: []byte("version: 1\n")}
	if err := d.previewUnplaced(&out, &got[0]); err != nil || out.Text == nil || !strings.Contains(*out.Text, "external_bases:\n    - BILLING_URL") {
		t.Errorf("unplaced preview %+v", out)
	}
	if _, err := config.Parse(config.File, []byte(*out.Text)); err != nil {
		t.Error(err)
	}
	if k, _ := helpkind.KindByID(helpkind.Unplaced); !k.Wired {
		t.Error("the unplaced kind reads the status the outbound passes write")
	}
}

// TestQuestionsIgnoreRefused: row HR-30. A folder whose calls link is
// never proposed, whatever its file names.
func TestQuestionsIgnoreRefused(t *testing.T) {
	s, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	d := &helpData{
		files: []contract.File{{Path: "client/gen/api.min.js"}, {Path: "public/dist/app.min.js"}},
		calls: []contract.Node{{File: "client/gen/api.min.js", Kind: "client_call", Attributes: map[string]any{"status": "linked"}}},
	}
	got, err := d.ignoreQuestions(&reader{ctx: context.Background(), s: s, repo: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Key != "public/dist/" {
		t.Errorf("ignore questions %+v", got)
	}
}

// TestQuestionsReader: row HR-35.
func TestQuestionsReader(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := helpRoot(t)
		indexRoot(t, root, write)
		opt := testOptions(root, read)
		r := NewReader(opt)
		defer r.Close()
		got, err := r.Read(context.Background(), questionsPath, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := get(t, opt, http.MethodGet, questionsPath, nil)
		var a, b any
		if json.Unmarshal(got, &a) != nil || json.Unmarshal(want.Body.Bytes(), &b) != nil || !jsonEqual(a, b) {
			t.Errorf("reader %s\nHTTP %s", got, want.Body.String())
		}
		if _, err := r.Read(context.Background(), questionsPreviewPath, nil); err == nil {
			t.Error("the preview is not readable in process")
		}
	})
}

// TestHelpContractTable keeps helpRows, helpkind.Kinds and the claim
// document 1:1 (rows HR-1 and HR-D): every row in both in the same order
// with the same topic, each naming a test that exists; every kind's row is
// a row of the document.
func TestHelpContractTable(t *testing.T) {
	data, err := os.ReadFile("../../docs/contract/claims/help-read-more.md")
	if err != nil {
		t.Fatal(err)
	}
	row := regexp.MustCompile(`(?m)^\| (HR-[0-9D]+) \| ([^|]+) \|`)
	var doc [][2]string
	for _, m := range row.FindAllStringSubmatch(string(data), -1) {
		doc = append(doc, [2]string{m[1], strings.TrimSpace(m[2])})
	}
	if len(doc) != len(helpRows) {
		t.Fatalf("document has %d rows, code %d", len(doc), len(helpRows))
	}
	tests := map[string]bool{}
	for _, dir := range []string{".", "../index", "../mcp"} {
		files, _ := filepath.Glob(filepath.Join(dir, "*_test.go"))
		for _, f := range files {
			src, _ := os.ReadFile(f)
			for _, m := range regexp.MustCompile(`func (Test\w+)\(`).FindAllStringSubmatch(string(src), -1) {
				tests[m[1]] = true
			}
		}
	}
	for i, r := range helpRows {
		if doc[i][0] != r.ID || doc[i][1] != r.Topic {
			t.Errorf("row %d: document %v, code %s %q", i, doc[i], r.ID, r.Topic)
		}
		if !tests[r.Test] {
			t.Errorf("%s names %s, which does not exist", r.ID, r.Test)
		}
	}
	ids := map[string]bool{}
	for _, r := range helpRows {
		ids[r.ID] = true
	}
	for _, k := range helpkind.Kinds {
		if !ids[k.Row] || !strings.Contains(string(data), "`"+k.ID+"`") {
			t.Errorf("kind %s: row %s or its id is not in the document", k.ID, k.Row)
		}
	}
}

// TestQuestionsRevert: row HR-36. An answered question stays listed with
// its answer; removing the declaration is previewed (exactly for a route
// prefix: the links return to the unknown-prefix tier) and written
// through the same guarded edit, and the question is open again.
func TestQuestionsRevert(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		hs := newHelpServer(t, write, read)
		_, p, _ := hs.preview(`{"kind":"route_prefix","key":"` + helpHop + `","preset":"calls:/api"}`)
		hs.confirm(p)
		indexRoot(t, hs.root, hs.write)
		if code, _, _ := hs.preview(`{"kind":"route_prefix","key":"` + helpHop + `","action":"remove","value":"/x"}`); code != http.StatusBadRequest {
			t.Errorf("a removal with a value: %d", code)
		}
		_, rm, body := hs.preview(`{"kind":"route_prefix","key":"` + helpHop + `","action":"remove"}`)
		if rm.Source != "remove" || rm.Class != helpkind.PreviewExact || rm.Summary["links_changed"] != 4 || rm.Text == nil || strings.Contains(*rm.Text, "prefixes") {
			t.Fatalf("remove preview %s", body)
		}
		for _, it := range rm.Items.Items {
			if it.After == nil || it.After.Confidence == nil || *it.After.Confidence != 0.6 {
				t.Errorf("after removal %+v", it.After)
			}
		}
		// Change the answer: an answered question previews a new value.
		_, change, _ := hs.preview(`{"kind":"route_prefix","key":"` + helpHop + `","value":"/v2"}`)
		if change.Text == nil || !strings.Contains(*change.Text, "value: /v2") {
			t.Errorf("change answer %+v", change)
		}
		hs.confirm(rm)
		indexRoot(t, hs.root, hs.write)
		if q := questionOf(t, hs.questions(""), helpkind.RoutePrefix); q.Declared != nil || len(q.Presets) != 1 {
			t.Errorf("after removal the question is open again: %+v", q)
		}
		// Leave out folder: answer, re-index, the answer stays listed and
		// is removed again.
		_, ig, _ := hs.preview(`{"kind":"ignore_folder","key":"static/web/","preset":"yes"}`)
		hs.confirm(ig)
		if q := questionOf(t, hs.questions(""), helpkind.IgnoreFolder); q.Declared == nil || q.Declared.Reason == nil {
			t.Errorf("written ignore answer before re-index %+v", q.Declared)
		}
		indexRoot(t, hs.root, hs.write)
		if q := questionOf(t, hs.questions(""), helpkind.IgnoreFolder); q.Declared == nil || q.Evidence[0].File != ignoreFile {
			t.Errorf("answered ignore question %+v", q)
		}
		_, back, _ := hs.preview(`{"kind":"ignore_folder","key":"static/web/","action":"remove"}`)
		if back.Text == nil || *back.Text != "" || back.File != ignoreFile {
			t.Fatalf("remove ignore %+v", back)
		}
		hs.confirm(back)
		indexRoot(t, hs.root, hs.write)
		if q := questionOf(t, hs.questions(""), helpkind.IgnoreFolder); q.Declared != nil || q.Records == 0 {
			t.Errorf("ignore question open again %+v", q)
		}
	})
}

// TestQuestionsUnplacedReasons: row HR-37, the outbound passes' reasons
// placeholder_host (project service / external / example) and
// request_passed_to_helper (yes / no) on synthetic stored calls, answered
// and removed through the key lists.
func TestQuestionsUnplacedReasons(t *testing.T) {
	call := func(id string, attrs map[string]any) contract.Node {
		attrs["status"] = "unplaced"
		return contract.Node{Identity: id, Kind: "client_call", File: "svc/a.py", Name: id, Span: &contract.Span{StartLine: 3}, Attributes: attrs}
	}
	calls := []contract.Node{
		call("c1", map[string]any{"base_env": "DEMO_URL", "unplaced_reason": "placeholder_host"}),
		call("c2", map[string]any{"base_expression": "x", "unplaced_reason": "request_passed_to_helper", "helper": "function:svc/http.py#send"}),
		call("c3", map[string]any{"base_env": "USERS_URL", "unplaced_reason": "path_double_slash"}),
	}
	got := unplacedQuestions(calls, nil, config.Config{Clients: config.Clients{RequestHelpers: []string{"function:svc/http.py#send"}}})
	// Row CR-45: a path sent with `//` is listed on Couldn't read, never
	// asked (refusal group 3).
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	byKey := map[string]helpkind.Question{}
	for _, q := range got {
		byKey[q.Key] = q
	}
	if q := byKey["DEMO_URL"]; len(q.Presets) != 2 || q.Presets[1].ID != "example" || q.Declared != nil {
		t.Errorf("placeholder %+v", q)
	}
	if q := byKey["function:svc/http.py#send"]; q.Answer.Form != "yes_no" || q.Declared == nil || q.Declared.Value != "yes" {
		t.Errorf("helper %+v", q)
	}
	if _, asked := byKey["USERS_URL"]; asked {
		t.Errorf("a path sent with // is asked about")
	}
	d := &helpData{cfgText: []byte("version: 1\nclients:\n  request_helpers:\n    - function:svc/http.py#send\n")}
	q := byKey["function:svc/http.py#send"]
	out := previewResponse{Summary: map[string]int{}}
	if err := d.previewRemove(Options{}, &out, &q); err != nil || out.Text == nil || *out.Text != "version: 1\n" {
		t.Errorf("remove helper %+v %v", out, err)
	}
	ex := byKey["DEMO_URL"]
	out = previewResponse{Summary: map[string]int{}, Value: "example"}
	if err := d.previewUnplaced(&out, &ex); err != nil || out.Text == nil || !strings.Contains(*out.Text, "example_bases:") {
		t.Errorf("example answer %+v", out)
	}
}

// TestQuestionsUnplacedStored: row HR-37 on the shapes the outbound
// passes store: a reason on a path entry (several requests), the
// url_parameter of url_from_parameter, the candidates of
// local_port_not_unique as presets, a suggested target as a note, a
// reason with no own choice, and a masked key never asked about.
func TestQuestionsUnplacedStored(t *testing.T) {
	node := func(id string, attrs map[string]any) contract.Node {
		attrs["status"] = "unplaced"
		return contract.Node{Identity: id, Kind: "client_call", File: "svc/a.py", Name: id, Span: &contract.Span{StartLine: 3}, Attributes: attrs}
	}
	calls := []contract.Node{
		node("p1", map[string]any{"base": "unresolved", "paths": []any{
			map[string]any{"status": "linked", "origin": "http://cart:8080"},
			map[string]any{"status": "unplaced", "unplaced_reason": "url_from_parameter", "url_parameter": map[string]any{"name": "url", "function": "function:svc/http.py#fetch"}},
		}}),
		node("l1", map[string]any{"unplaced_reason": "local_port_not_unique", "paths": []any{map[string]any{"status": "unplaced", "origin": "http://localhost:8080"}},
			"service_identity": map[string]any{"row": "SI-6", "reason": "local_port_not_unique", "candidates": []any{"web", "cart"}}}),
		node("l2", map[string]any{"unplaced_reason": "local_port_not_unique", "paths": []any{map[string]any{"status": "unplaced", "origin": "http://localhost:8080"}},
			"service_identity": map[string]any{"row": "SI-6", "reason": "local_port_not_unique", "candidates": []string{"cart", "user"}}}),
		node("s1", map[string]any{"base_env": "CATALOG_URL", "unplaced_reason": "host_not_a_service", "suggested_target": "route:catalog/main.py#GET%20%2Fitems"}),
		node("x1", map[string]any{"base_expression": "client", "unplaced_reason": "library_not_read"}),
		node("r1", map[string]any{"unplaced_reason": "host_not_a_service", "paths": []any{map[string]any{"status": "unplaced", "origin": "https://{redacted}@hooks.example.org"}}}),
	}
	byKey := map[string]helpkind.Question{}
	for _, q := range unplacedQuestions(calls, nil, config.Config{}) {
		byKey[q.Key] = q
	}
	if len(byKey) != 4 {
		t.Fatalf("questions %v", byKey)
	}
	if q := byKey["function:svc/http.py#fetch"]; q.Answer.Form != "yes_no" || !strings.Contains(q.Question, "`url`") || q.Records != 1 {
		t.Errorf("url parameter %+v", q)
	}
	q := byKey["http://localhost:8080"]
	var ids []string
	for _, p := range q.Presets {
		ids = append(ids, p.ID)
	}
	if strings.Join(ids, ",") != "service:cart,service:user,service:web,external" || q.Presets[0].Source != "candidates" || q.Records != 2 {
		t.Errorf("local port presets %v %+v", ids, q)
	}
	out := previewResponse{Summary: map[string]int{}, Value: "service:cart"}
	d := &helpData{cfgText: []byte("version: 1\n")}
	if err := d.previewUnplaced(&out, &q); err != nil || out.Refused == nil || !strings.Contains(*out.Refused, "consumes") {
		t.Errorf("a project service is a consumes entry: %+v", out)
	}
	if q := byKey["CATALOG_URL"]; q.Suggested == nil || q.Suggested.Route != "route:catalog/main.py#GET%20%2Fitems" || q.Suggested.Text != "catalog/main.py" ||
		strings.Contains(strings.Join(q.Notes, " "), "%20") {
		t.Errorf("suggested target without a stored route %+v %v", q.Suggested, q.Notes)
	}
	// A stored route is named as the user sees routes: method, shown
	// path, file and line, never its URL-encoded identity.
	route := contract.Node{Identity: "route:catalog/main.py#ANY%20%2Fitems%2F%2A", Kind: "route", File: "catalog/main.py", Span: &contract.Span{StartLine: 42},
		Attributes: map[string]any{"method": "ANY", "paths": []any{map[string]any{"template": "/items/*", "full": true}}}}
	withRoute := unplacedQuestions([]contract.Node{node("s2", map[string]any{"base_env": "CATALOG_URL", "unplaced_reason": "host_not_a_service", "suggested_target": route.Identity})}, []contract.Node{route}, config.Config{})
	if s := withRoute[0].Suggested; s == nil || s.Method != "ANY" || s.Line != 42 || s.File != "catalog/main.py" || !strings.HasPrefix(s.Text, "ANY ") || !strings.HasSuffix(s.Text, "  catalog/main.py:42") || strings.Contains(s.Text, "%") {
		t.Errorf("suggested target as shown %+v", s)
	}
	if q := byKey["client"]; len(q.Presets) != 1 || q.Presets[0].ID != "external" || !strings.Contains(strings.Join(q.Notes, " "), "library_not_read") {
		t.Errorf("library not read %+v", q)
	}
}

// TestEnvBaseAnswer: the "Other" example of an environment base (row
// HR-6) is built from the calls and the stored environment files: a
// server address when the calls already carry the routes' whole path, the
// missing start of the path when a linked route's path is longer; never a
// doubled path part, never the call's code.
func TestEnvBaseAnswer(t *testing.T) {
	route := func(id, path string) contract.Node {
		return contract.Node{Identity: id, Attributes: map[string]any{"paths": []any{map[string]any{"template": path}}}}
	}
	call := func(template, target string) contract.Node {
		return contract.Node{Name: "POST `${base}" + template + "`", Attributes: map[string]any{"base": "unresolved", "base_expression": "base",
			"paths": []any{map[string]any{"template": template, "status": "linked", "candidates": []any{target}}}}}
	}
	whole := &helpData{routes: []contract.Node{route("r1", "/api/v2/workflows")},
		envFiles: map[string][]helpkind.EnvEntry{"deploy/.env.example": {{Key: "BACKEND_URL", Value: "http://backend:7860", Line: 17}}}}
	a := whole.envBaseAnswer("base", []contract.Node{call("/api/v2/workflows", "r1")}, nil)
	if a.Example != "http://localhost:7860" || a.Result != "http://localhost:7860/api/v2/workflows" || !strings.Contains(a.Hint, "server address") || strings.Contains(a.Hint, "${") {
		t.Errorf("whole path: %+v", a)
	}
	local := &helpData{routes: whole.routes, envFiles: map[string][]helpkind.EnvEntry{".env": {{Key: "API", Value: "http://127.0.0.1:3000/", Line: 1}}}}
	if a := local.envBaseAnswer("base", []contract.Node{call("/api/v2/workflows", "r1")}, nil); a.Example != "http://127.0.0.1:3000" {
		t.Errorf("localhost origin: %+v", a)
	}
	if a := (&helpData{routes: whole.routes}).envBaseAnswer("base", []contract.Node{call("/api/v2/workflows", "r1")}, nil); a.Example != "http://localhost" {
		t.Errorf("no origin: %+v", a)
	}
	part := &helpData{routes: []contract.Node{route("r1", "/api/v2/workflows")}}
	a = part.envBaseAnswer("base", []contract.Node{call("/v2/workflows", "r1")}, nil)
	if a.Example != "/api" || a.Result != "/api/v2/workflows" || !strings.Contains(a.Hint, "path") {
		t.Errorf("missing start: %+v", a)
	}
	// A preset that would double the first part is not the example.
	a = whole.envBaseAnswer("base", []contract.Node{call("/api/v2/workflows", "r1")}, []helpkind.Preset{{Value: "/api"}})
	if a.Example == "/api" || strings.Contains(a.Result, "/api/api") {
		t.Errorf("doubled preset: %+v", a)
	}
	if got := expressionWords("base"); got != "the variable `base`" {
		t.Errorf("bare name: %q", got)
	}
	if got := expressionWords("process.env.API_URL"); got != "`process.env.API_URL`" {
		t.Errorf("member: %q", got)
	}
}

// TestQuestionsUnplacedDeclared: row HR-37 with the passes that read the
// declarations. Each preset's gain is the preview of that answer (the
// question's gain the first preset's), exact for external and example
// (the example's links by SI-7's rules over the stored routes); a
// declaration whose calls the pass changed stays answered and used, one
// that changed nothing is not used with its reason, and a helper whose
// call sites were not followed is not used either.
func TestQuestionsUnplacedDeclared(t *testing.T) {
	call := func(id string, attrs map[string]any) contract.Node {
		return contract.Node{Identity: id, Kind: "client_call", File: "svc/a.py", Name: id, Span: &contract.Span{StartLine: 3}, Attributes: attrs}
	}
	route := contract.Node{Identity: "route:svc/app.py#GET%20%2Forders%2F%7Bid%7D", Kind: "route", File: "svc/app.py", Span: &contract.Span{StartLine: 9},
		Attributes: map[string]any{"framework": "fastapi", "method": "GET", "pattern": "/orders/{id}", "paths": []any{map[string]any{"template": "/orders/{id}", "full": true}}}}
	unplaced := func(id, template string) contract.Node {
		return call(id, map[string]any{"status": "unplaced", "method": "GET", "unplaced_reason": "placeholder_host",
			"paths": []any{map[string]any{"status": "unplaced", "template": template, "origin": "https://api.example.com"}}})
	}
	calls := []contract.Node{
		unplaced("p1", "/orders/1"), unplaced("p2", "/v1/things"),
		call("e1", map[string]any{"status": "external", "declared_base": "MAILER_URL", "paths": []any{map[string]any{"status": "external"}}}),
		call("w1", map[string]any{"status": "wrapper", "declared_request_helper": "function:svc/http.py#fetch", "request_helper_call_sites": float64(0)}),
	}
	cfg := config.Config{Clients: config.Clients{ExternalBases: []string{"MAILER_URL", "GONE_URL"}, RequestHelpers: []string{"function:svc/http.py#fetch"}}}
	got, groups := unplacedQuestionsWith(calls, []contract.Node{route}, cfg, nil)
	byKey := map[string]helpkind.Question{}
	for _, q := range got {
		byKey[q.Key] = q
	}
	q := byKey["https://api.example.com"]
	if q.Gain.Total != 2 || q.Gain.Parts["calls_external"] != 2 || q.Gain.Method != "unplaced.preview_of_first_preset" {
		t.Errorf("gain is the first preset's preview: %+v", q.Gain)
	}
	if len(q.Presets) != 2 || q.Presets[1].Gain == nil || *q.Presets[1].Gain != 2 {
		t.Errorf("preset gains %+v", q.Presets)
	}
	d := &helpData{cfgText: []byte("version: 1\n"), routes: []contract.Node{route}, unplaced: groups}
	for _, value := range []string{"external", "example"} {
		out := previewResponse{Summary: map[string]int{}, Value: value}
		if err := d.previewUnplaced(&out, &q); err != nil || out.Class != helpkind.PreviewExact {
			t.Fatalf("%s preview %+v %v", value, out, err)
		}
		e := effectOf(value, groups[q.Key], d.routes, nil)
		if !reflect.DeepEqual(out.Summary, e.parts) {
			t.Errorf("%s: preview %v, gain %v", value, out.Summary, e.parts)
		}
		if value == "example" && (out.Summary["links_added"] != 1 || out.Summary["calls_examples"] != 2) {
			t.Errorf("example preview links by SI-7's rules: %v", out.Summary)
		}
	}
	if a := byKey["MAILER_URL"]; a.Declared == nil || !a.Declared.Used || a.Records != 1 {
		t.Errorf("a used declaration: %+v", a)
	}
	if a := byKey["GONE_URL"]; a.Declared == nil || a.Declared.Used || a.Declared.Reason == nil {
		t.Errorf("a declaration that changed nothing: %+v", a)
	}
	if a := byKey["function:svc/http.py#fetch"]; a.Declared == nil || a.Declared.Used || a.Declared.Reason == nil || !strings.Contains(*a.Declared.Reason, "call site") {
		t.Errorf("a helper with no call site followed: %+v", a)
	}
}

// TestQuestionsUnplacedServices: row HR-38. An unplaced base offers "our
// service X" presets (the identity layer's services, the other members)
// with their evidence; a service preset's gain is the calls linked to the
// service's folder routes; the answer writes clients.service_bases, and
// removing it restores the question.
func TestQuestionsUnplacedServices(t *testing.T) {
	calls := []contract.Node{{Identity: "c1", Kind: "client_call", File: "web/api.py", Name: "c1", Span: &contract.Span{StartLine: 3},
		Attributes: map[string]any{"status": "unplaced", "method": "GET", "base_expression": "settings.USERS", "unplaced_reason": "base_not_read",
			"paths": []any{map[string]any{"status": "unplaced", "template": "/users"}}}}}
	routes := []contract.Node{{Identity: "route:users/main.py#GET%20%2Fusers", Kind: "route", File: "users/main.py", Span: &contract.Span{StartLine: 5},
		Attributes: map[string]any{"method": "GET", "paths": []any{map[string]any{"template": "/users", "full": true}}}}}
	services := []serviceChoice{
		{value: "compose:users", label: "Our service users (Compose service, built from users/)", folder: "users", evidence: helpkind.Evidence{File: "compose.yml", Text: "service users"}},
		{value: "member:billing", label: "Project member billing", evidence: helpkind.Evidence{File: config.ProjectFile, Text: "member billing"}},
	}
	model := composeModel("users")
	list, groups := unplacedQuestionsChoices(calls, routes, config.Config{}, nil, services, model)
	if len(list) != 1 {
		t.Fatalf("%+v", list)
	}
	q := list[0]
	var ids []string
	for _, p := range q.Presets {
		ids = append(ids, p.ID)
	}
	if strings.Join(ids, ",") != "service:compose:users,service:member:billing,external" || len(q.Presets[0].Evidence) != 1 || q.Presets[0].Evidence[0].File != "compose.yml" {
		t.Fatalf("presets %v %+v", ids, q.Presets)
	}
	if q.Presets[0].Gain == nil || *q.Presets[0].Gain != 1 || q.Gain.Parts["links_added"] != 1 {
		t.Errorf("service gain %+v %+v", q.Presets[0].Gain, q.Gain)
	}
	d := &helpData{cfgText: []byte("version: 1\n"), unplaced: groups, routes: routes, services: services}
	out := previewResponse{Summary: map[string]int{}, Value: "compose:users"}
	if err := d.previewUnplaced(&out, &q); err != nil || out.Text == nil || !strings.Contains(*out.Text, "service_bases:") || !strings.Contains(*out.Text, "service: compose:users") || out.Summary["links_added"] != 1 {
		t.Fatalf("service answer %+v %v", out, err)
	}
	cfg, err := config.Parse(config.File, []byte(*out.Text))
	if err != nil || len(cfg.Clients.ServiceBases) != 1 || cfg.Clients.ServiceBases[0].Base != "settings.USERS" {
		t.Fatalf("written declaration %+v %v", cfg.Clients, err)
	}
	answered, _ := unplacedQuestionsChoices(calls, routes, cfg, nil, services, model)
	if len(answered) != 1 || answered[0].Declared == nil || answered[0].Declared.Value != "compose:users" {
		t.Fatalf("answered %+v", answered)
	}
	d.cfgText = []byte(*out.Text)
	rm := previewResponse{Summary: map[string]int{}}
	if err := d.previewRemove(Options{}, &rm, &answered[0]); err != nil || rm.Text == nil || strings.Contains(*rm.Text, "service_bases") {
		t.Errorf("remove %+v %v", rm, err)
	}
}

// TestQuestionsOneBaseOneQuestion: row HR-39. A base that both the
// environment base kind and the outbound kind ask about gets one
// question: services first, then the environment files' values, then
// external; the service and external presets preview the outbound
// declaration, a value the environment base one.
func TestQuestionsOneBaseOneQuestion(t *testing.T) {
	call := contract.Node{Identity: "c1", Kind: "client_call", File: "svc/a.py", Name: "c1", Span: &contract.Span{StartLine: 3},
		Attributes: map[string]any{"status": "unplaced", "method": "GET", "base": "unresolved", "base_expression": "os.environ.get(\"API_URL\")", "unplaced_reason": "env_value_not_found",
			"paths": []any{map[string]any{"status": "unplaced", "template": "/users"}}}}
	routes := []contract.Node{{Identity: "route:api/main.py#GET%20%2Fusers", Kind: "route", File: "api/main.py", Span: &contract.Span{StartLine: 5},
		Attributes: map[string]any{"method": "GET", "paths": []any{map[string]any{"template": "/users", "full": true}}}}}
	d := &helpData{cfgText: []byte("version: 1\n"), calls: []contract.Node{call}, routes: routes,
		envFiles: map[string][]helpkind.EnvEntry{".env.example": helpkind.ParseEnv("API_URL=http://localhost:7860\n")},
		services: []serviceChoice{{value: "compose:api", label: "Our service api (Compose service, built from api/)", folder: "api", evidence: helpkind.Evidence{File: "compose.yml", Text: "service api"}}},
		identity: composeModel("api")}
	unplaced, groups := unplacedQuestionsChoices(d.calls, d.routes, d.cfg, nil, d.services, d.identity)
	d.unplaced = groups
	list := d.mergeBaseQuestions(d.envBaseQuestions(), unplaced)
	if len(list) != 1 {
		t.Fatalf("%d questions for one base: %+v", len(list), list)
	}
	q := list[0]
	var ids []string
	for _, p := range q.Presets {
		ids = append(ids, p.Source+":"+p.Value)
	}
	if q.Kind != helpkind.EnvBase || strings.Join(ids, ",") != "services:compose:api,env_file:http://localhost:7860,choice:external" || !q.Answer.Other {
		t.Fatalf("merged question %s %v %+v", q.Kind, ids, q.Answer)
	}
	if _, ok := d.mergedUnplaced[q.Key]; !ok {
		t.Fatalf("the outbound question is not kept for the preview")
	}
	out := previewResponse{Summary: map[string]int{}, Value: "compose:api"}
	u := d.mergedUnplaced[q.Key]
	if err := d.previewUnplaced(&out, &u); err != nil || out.Text == nil || !strings.Contains(*out.Text, "service_bases:") {
		t.Errorf("service preset preview %+v %v", out, err)
	}
}

// composeModel is the identity facts of one Compose project whose
// services each build from the folder of their name.
func composeModel(services ...string) *identity.Model {
	var nodes []contract.Node
	for _, s := range services {
		nodes = append(nodes, contract.Node{Kind: identity.KindCompose, File: "compose.yml", Attributes: map[string]any{
			"service": s, "folder": s, "folder_rule": "context", "build_context": s, "files": []any{"compose.yml"}}})
	}
	return identity.NewModel(nodes)
}
