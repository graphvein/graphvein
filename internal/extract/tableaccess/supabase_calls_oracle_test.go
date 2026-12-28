package tableaccess

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/graphvein/graphvein/internal/egress"
	"github.com/graphvein/graphvein/internal/extract/supabase"
)

// oracleRequest is one request the client library made.
type oracleRequest struct {
	Method, Path, Query, Schema, Region string
	Args                                []string
	Body                                json.RawMessage
}

type oracleCall struct {
	ID, Error, PublicURL string
	Requests             []oracleRequest
}

// clientRequests runs the calls of a fixture through one installed client
// library (scripts/oracle/nextjs_supabase/supabase_calls.cjs).
// given and absent say what the parameters of the fixture's functions hold; a
// name in neither is a placeholder.
func clientRequests(t *testing.T, dir string, sites []callSite, given map[string]any, absent []string) map[string]oracleCall {
	t.Helper()
	type call struct {
		ID       string            `json:"id"`
		Receiver string            `json:"receiver"`
		Chain    string            `json:"chain"`
		Schema   string            `json:"schema"`
		Consts   map[string]string `json:"consts,omitempty"`
		Bound    *constBound       `json:"bound,omitempty"`
		Given    map[string]any    `json:"given,omitempty"`
		Absent   []string          `json:"absent,omitempty"`
	}
	var calls []call
	for _, s := range sites {
		calls = append(calls, call{siteID(s), s.receiver, s.chain, s.schema, s.consts, s.bound, given, absent})
	}
	data, err := json.Marshal(calls)
	if err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(t.TempDir(), "calls.json")
	if err := os.WriteFile(input, data, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("node", "../../../scripts/oracle/nextjs_supabase/supabase_calls.cjs", dir, input)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("supabase_calls.cjs: %v\n%s", err, stderr.String())
	}
	var results []oracleCall
	if err := json.Unmarshal(out, &results); err != nil {
		t.Fatal(err)
	}
	byID := map[string]oracleCall{}
	for _, r := range results {
		byID[r.ID] = r
	}
	return byID
}

func siteID(s callSite) string {
	return fmt.Sprintf("%s:%d:%d", s.file, s.span.StartLine, s.span.StartColumn)
}

// TestSupabaseCallsOracle is the call-shape oracle of rows SB-R, SB-E and
// SB-S (never run by CI): every linked call of our own fixtures runs
// through each installed client library of GRAPHVEIN_SUPABASE_JS_DIRS (an OS
// path list), and the request's method, path and schema must be the link's.
// It evaluates the call's source text, so it takes no other repository: code
// of a checkout is never run.
func TestSupabaseCallsOracle(t *testing.T) {
	dirs := filepath.SplitList(os.Getenv("GRAPHVEIN_SUPABASE_JS_DIRS"))
	if len(dirs) == 0 {
		t.Skip("set GRAPHVEIN_SUPABASE_JS_DIRS to directories with node_modules/@supabase/supabase-js")
	}
	for _, root := range []string{supabaseCallsRoot, supabaseEdgeRoot, supabaseClientsRoot, supabaseArgumentsRoot} {
		sites := analyze(loadRoot(t, root)).calls
		for _, dir := range dirs {
			t.Run(filepath.Base(root)+"/"+filepath.Base(dir), func(t *testing.T) {
				got := clientRequests(t, dir, sites, nil, nil)
				compared, skipped := 0, 0
				for _, s := range sites {
					r := got[siteID(s)]
					if s.method == "GET" && strings.HasPrefix(filepath.Base(dir), "2.39") {
						// postgrest-js 1.9 has no get option and sends POST.
						skipped++
						continue
					}
					if strings.HasPrefix(filepath.Base(dir), "2.39") && strings.Contains(s.chain, "destinationBucket") {
						// storage-js 2.5 has no destinationBucket option.
						skipped++
						continue
					}
					if why := compareCall(s, r); why != "" {
						t.Errorf("%s: %s", siteID(s), why)
					}
					compared++
				}
				t.Logf("%d linked calls compared, %d not (options the version does not have)", compared, skipped)
			})
		}
	}
}

// compareCall compares one link with the client's requests.
func compareCall(s callSite, r oracleCall) string {
	if r.Error != "" {
		return r.Error
	}
	if s.urlOnly {
		if len(r.Requests) != 0 || !strings.HasPrefix(r.PublicURL, "/storage/v1/object/public/"+s.name+"/") {
			return fmt.Sprintf("linked as a URL of bucket %s, the client sent %v and gave %q", s.name, r.Requests, r.PublicURL)
		}
		return ""
	}
	if len(r.Requests) != 1 {
		return fmt.Sprintf("the client sent %d requests", len(r.Requests))
	}
	q := r.Requests[0]
	if !s.noMethod && s.method != "" && q.Method != s.method {
		return fmt.Sprintf("linked with method %s, the client sent %s", s.method, q.Method)
	}
	switch s.kind {
	case supabase.EdgeCallsDBFunction:
		schema, name, _ := strings.Cut(s.name, ".")
		if q.Path != "/rest/v1/rpc/"+name {
			return fmt.Sprintf("linked to function %s, the client sent %s", s.name, q.Path)
		}
		if q.Schema != schema && !(q.Schema == "" && schema == "public") {
			return fmt.Sprintf("linked to schema %s, the client named %q", schema, q.Schema)
		}
	case supabase.EdgeInvokes:
		want := "/functions/v1/" + s.name
		if s.subpath != "" {
			want += "/" + s.subpath
		}
		if q.Path != want || q.Region != s.region {
			return fmt.Sprintf("linked to %s (region %q), the client sent %s (region %q)", want, s.region, q.Path, q.Region)
		}
	default:
		if strings.HasSuffix(q.Path, "/object/copy") || strings.HasSuffix(q.Path, "/object/move") {
			var body struct{ BucketID, DestinationBucket string }
			if err := json.Unmarshal(q.Body, &body); err != nil {
				return err.Error()
			}
			to := body.DestinationBucket
			if to == "" {
				to = body.BucketID
			}
			writes := s.name == to || s.name == body.BucketID && strings.HasSuffix(q.Path, "/object/move")
			if s.name != to && s.name != body.BucketID || writes != (s.kind == supabase.EdgeWritesBucket) {
				return fmt.Sprintf("linked as %s of %s, the client sent %s %s", s.kind, s.name, q.Path, q.Body)
			}
			return ""
		}
		// sign and list name the bucket in the path or the body.
		if !strings.HasPrefix(q.Path, "/storage/v1/object/") || !strings.Contains(q.Path+"/", "/"+s.name+"/") && !strings.Contains(string(q.Body), `"bucketId":"`+s.name+`"`) {
			return fmt.Sprintf("linked to bucket %s, the client sent %s", s.name, q.Path)
		}
		reads := q.Method == "GET" || q.Method == "HEAD" || strings.Contains(q.Path, "/object/sign/") || strings.Contains(q.Path, "/object/list/")
		if reads == (s.kind == supabase.EdgeWritesBucket) {
			return fmt.Sprintf("linked as %s, the client sent %s %s", s.kind, q.Method, q.Path)
		}
	}
	return ""
}

// TestSupabaseRPCOracle is the target oracle of row SB-R1 (never run by
// CI): the fixture's migrations run on the server of
// GRAPHVEIN_TEST_POSTGRES_URL, the PostgREST binary GRAPHVEIN_POSTGREST_BIN
// serves that database, and the requests the client library
// (the last of GRAPHVEIN_SUPABASE_JS_DIRS) makes are sent to it. A linked
// call must run exactly the linked function (pg_stat_user_functions); a call
// left open as function_unresolved, function_not_exposed or
// arguments_do_not_fit must be refused
// as unknown (404) and one of two definitions alike as ambiguous (300).
func TestSupabaseRPCOracle(t *testing.T) {
	base, bin := os.Getenv("GRAPHVEIN_TEST_POSTGRES_URL"), os.Getenv("GRAPHVEIN_POSTGREST_BIN")
	dirs := filepath.SplitList(os.Getenv("GRAPHVEIN_SUPABASE_JS_DIRS"))
	if base == "" || bin == "" || len(dirs) == 0 {
		t.Skip("set GRAPHVEIN_TEST_POSTGRES_URL, GRAPHVEIN_POSTGREST_BIN and GRAPHVEIN_SUPABASE_JS_DIRS")
	}
	// The second fixture hands its clients on (rows SB-K4 to SB-K8).
	for _, root := range []string{supabaseCallsRoot, supabaseClientsRoot, supabaseArgumentsRoot} {
		t.Run(filepath.Base(root), func(t *testing.T) { checkRPCTargets(t, root, base, bin, dirs[len(dirs)-1]) })
	}
}

func checkRPCTargets(t *testing.T, root, base, bin, dir string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db, dsn := rpcDatabase(ctx, t, base, root)
	in := loadRoot(t, root)
	a := analyze(in)
	var linked []callSite
	for _, s := range a.calls {
		if s.kind == supabase.EdgeCallsDBFunction && !strings.HasPrefix(s.file, "apps/") && !strings.HasPrefix(s.file, "packages/") {
			linked = append(linked, s)
		}
	}
	// The open calls are rebuilt from their source lines: the fixture writes
	// each on one line.
	open := map[string]string{}
	for _, u := range a.callUnknowns {
		reason, _, _ := strings.Cut(u.entry.Reason, ":")
		if u.entry.Row != "SB-R1" || !strings.HasPrefix(u.owner, "function:src/") {
			continue
		}
		file := strings.TrimPrefix(u.owner[:strings.Index(u.owner, "#")], "function:")
		line := strings.TrimSpace(strings.Split(string(in.Sources[file]), "\n")[u.entry.Line-1])
		chain := strings.TrimSuffix(strings.TrimPrefix(line, "return "), ";")
		s := callSite{file: file, span: u.entry.Span, kind: supabase.EdgeCallsDBFunction, name: u.entry.Name, schema: "public", receiver: "supabase", chain: chain}
		switch {
		case reason == ReasonFunctionUnresolved, reason == ReasonFunctionNotExposed, reason == ReasonArgumentsDoNotFit:
			open[siteID(s)] = "404"
		case reason == ReasonAmbiguousOverload && !strings.Contains(chain, "rows"):
			open[siteID(s)] = "300"
		default:
			continue
		}
		linked = append(linked, s)
	}
	// The arguments of these calls are not all written in the call, so the
	// link rests on values of the declared types, which the fixture's
	// callers would hand on.
	given := map[string]any{"args": map[string]int{"a": 1, "b": 2}, "rest": map[string]int{"b": 2}}
	requests := clientRequests(t, dir, linked, given, []string{"c"})
	server := servePostgREST(ctx, t, bin, dsn)
	checked, refused := 0, 0
	for _, s := range linked {
		r := requests[siteID(s)]
		if r.Error != "" || len(r.Requests) != 1 {
			t.Errorf("%s: %s %v", siteID(s), r.Error, r.Requests)
			continue
		}
		before := functionCalls(ctx, t, db)
		status, body := send(ctx, t, server, r.Requests[0])
		if want := open[siteID(s)]; want != "" {
			if fmt.Sprint(status) != want {
				t.Errorf("%s: left open, PostgREST answers %d (want %s): %s", siteID(s), status, want, body)
			}
			refused++
			continue
		}
		var ran []string
		for try := 0; try < 40 && len(ran) == 0; try++ {
			// Function statistics are flushed after the transaction.
			time.Sleep(50 * time.Millisecond)
			for name, n := range functionCalls(ctx, t, db) {
				if n > before[name] {
					ran = append(ran, name)
				}
			}
		}
		sort.Strings(ran)
		want := s.target[strings.Index(s.target, "#")+1:]
		if u, err := url.PathUnescape(want); err == nil {
			want = u
		}
		if len(ran) != 1 || ran[0] != want {
			t.Errorf("%s: linked to %s, PostgREST ran %v (status %d: %s)", siteID(s), want, ran, status, body)
		}
		checked++
	}
	t.Logf("%d linked calls ran the linked function, %d open calls were refused", checked, refused)
}

// rpcDatabase creates a database with the platform prelude and the
// fixture's migrations, in which every function call is counted.
func rpcDatabase(ctx context.Context, t *testing.T, base, root string) (*sql.DB, string) {
	t.Helper()
	admin, err := egress.OpenPostgres(base, nil)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("supabase_rpc_%d_%s", os.Getpid(), strings.ReplaceAll(filepath.Base(root), "-", "_"))
	if _, err := admin.ExecContext(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	db, err := egress.OpenPostgres(u.String(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Close()
		admin.Exec("DROP DATABASE " + name + " WITH (FORCE)")
		admin.Close()
	})
	run := func(what, text string) {
		if _, err := db.ExecContext(ctx, text); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}
	prelude, err := os.ReadFile("../../../scripts/oracle/nextjs_supabase/supabase-prelude.sql")
	if err != nil {
		t.Fatal(err)
	}
	run("prelude", string(prelude))
	files, err := filepath.Glob(filepath.Join(root, "supabase", "migrations", "*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("migrations: %v %v", files, err)
	}
	sort.Strings(files)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		run(f, string(data))
	}
	// A function with a setting of its own is never inlined, so its calls
	// are counted.
	// Assumption SB-V7 is that the caller may run the function: the hosted
	// platform grants that on `public`, and a project grants it on a schema of
	// its own.
	run("settings", `ALTER DATABASE `+name+` SET track_functions = 'all';
create schema if not exists api;
grant usage on schema api to service_role;
grant execute on all functions in schema api to service_role;
create schema oracle;
grant usage on schema oracle to service_role;
create function oracle.flush() returns void language sql as 'select pg_stat_force_next_flush()';
do $$ declare f regprocedure; begin
  for f in select p.oid from pg_proc p join pg_namespace n on n.oid = p.pronamespace where n.nspname in ('public', 'api') and p.prokind = 'f' loop
    execute format('alter function %s set work_mem = ''4MB''', f);
  end loop;
end $$;`)
	return db, u.String()
}

// functionCalls counts the calls of each function of the served schemas by
// identity, as db_function names it.
func functionCalls(ctx context.Context, t *testing.T, db *sql.DB) map[string]int {
	t.Helper()
	rows, err := db.QueryContext(ctx, `select n.nspname || '.' || p.proname || '(' || coalesce((select string_agg(case when tn.nspname in ('pg_catalog') then format_type(a.t, null) else tn.nspname || '.' || ty.typname end, ',' order by a.i)
  from unnest(p.proargtypes) with ordinality a(t, i) join pg_type ty on ty.oid = a.t join pg_namespace tn on tn.oid = ty.typnamespace), '') || ')', pg_stat_get_function_calls(p.oid)
from pg_proc p join pg_namespace n on n.oid = p.pronamespace where n.nspname in ('public', 'api')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var name string
		var calls sql.NullInt64
		if err := rows.Scan(&name, &calls); err != nil {
			t.Fatal(err)
		}
		out[name] = int(calls.Int64)
	}
	return out
}

// servePostgREST starts the binary on 127.0.0.1 and waits for it.
func servePostgREST(ctx context.Context, t *testing.T, bin, dsn string) string {
	t.Helper()
	port := 20000 + os.Getpid()%20000
	cmd := exec.CommandContext(ctx, bin)
	cmd.Env = append(os.Environ(), "PGRST_DB_URI="+dsn, "PGRST_DB_SCHEMAS=public,api", "PGRST_DB_EXTRA_SEARCH_PATH=public,extensions", "PGRST_DB_ANON_ROLE=service_role", "PGRST_DB_PRE_REQUEST=oracle.flush",
		"PGRST_SERVER_HOST=127.0.0.1", fmt.Sprintf("PGRST_SERVER_PORT=%d", port))
	var log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	for i := 0; i < 100; i++ {
		if r, err := http.Get(base + "/"); err == nil {
			r.Body.Close()
			if r.StatusCode == http.StatusOK {
				return base
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("PostgREST does not answer:\n%s", log.String())
	return ""
}

// send repeats a recorded request against PostgREST. Placeholder values are
// text, so uuid arguments get a uuid.
func send(ctx context.Context, t *testing.T, base string, q oracleRequest) (int, string) {
	t.Helper()
	const id = "00000000-0000-0000-0000-000000000000"
	path := strings.TrimPrefix(q.Path, "/rest/v1") + strings.ReplaceAll(q.Query, "=u", "="+id)
	var body io.Reader
	if q.Method == "POST" {
		body = strings.NewReader(strings.ReplaceAll(string(q.Body), `"u"`, `"`+id+`"`))
	}
	r, err := http.NewRequestWithContext(ctx, q.Method, base+path, body)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Content-Type", "application/json")
	if q.Schema != "" {
		r.Header.Set("Content-Profile", q.Schema)
		r.Header.Set("Accept-Profile", q.Schema)
	}
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(data)
}
