package schema

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/graphvein/graphvein/internal/egress"
)

// TestSupabaseFunctionsPostgres is the end-state oracle of rows SB-F1 and
// SB-S1: the migrations of every case of supabaseFunctionCases run on the
// server of GRAPHVEIN_TEST_POSTGRES_URL, one transaction per file as the
// Supabase CLI runs them. A function or bucket the pass lists without a doubt
// must be there, and one it does not list must be covered by a gap.
func TestSupabaseFunctionsPostgres(t *testing.T) {
	base := os.Getenv("GRAPHVEIN_TEST_POSTGRES_URL")
	if base == "" {
		t.Skip("set GRAPHVEIN_TEST_POSTGRES_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	admin, err := egress.OpenPostgres(base, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	template := fmt.Sprintf("supabase_functions_%d", os.Getpid())
	open := func(name string) *sql.DB {
		u, err := url.Parse(base)
		if err != nil {
			t.Fatal(err)
		}
		u.Path = "/" + name
		db, err := egress.OpenPostgres(u.String(), nil)
		if err != nil {
			t.Fatal(err)
		}
		return db
	}
	exec := func(db *sql.DB, text string) {
		if _, err := db.ExecContext(ctx, text); err != nil {
			t.Fatal(err)
		}
	}
	prelude, err := os.ReadFile("../../../scripts/oracle/nextjs_supabase/supabase-prelude.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(admin, "CREATE DATABASE "+template)
	defer admin.Exec("DROP DATABASE " + template + " WITH (FORCE)")
	db := open(template)
	exec(db, string(prelude)+"\ncreate function storage.delete_bucket(b text) returns void language sql as 'delete from storage.buckets where id = b';")
	db.Close()
	exec(admin, "ALTER DATABASE "+template+` SET search_path = "$user", public, extensions`)

	compared := 0
	for i, c := range supabaseFunctionCases {
		name := fmt.Sprintf("%s_%d", template, i)
		exec(admin, "CREATE DATABASE "+name+" TEMPLATE "+template)
		exec(admin, "ALTER DATABASE "+name+` SET search_path = "$user", public, extensions`)
		db := open(name)
		refused := ""
		for _, f := range c.files {
			if _, err := db.ExecContext(ctx, f); err != nil {
				refused = err.Error()
				break
			}
			// The CLI resets the session before each file.
			db.Close()
			db = open(name)
		}
		if refused != "" {
			t.Logf("%s: Postgres refuses the set: %s", c.name, refused)
		} else {
			compared++
			compareHeld(ctx, t, db, c.name, supabaseHeld(t, c.files...))
		}
		db.Close()
		exec(admin, "DROP DATABASE "+name+" WITH (FORCE)")
	}
	t.Logf("%d of %d sets compared", compared, len(supabaseFunctionCases))
}

var qualifiedType = regexp.MustCompile(`"?[\w$]+"?\.`)

// compareHeld compares supabaseHeld's list with the catalog. Functions of a
// temporary schema are left out: the session that made them is closed, and the
// server takes a moment to remove them.
func compareHeld(ctx context.Context, t *testing.T, db *sql.DB, name, held string) {
	t.Helper()
	rows, err := db.QueryContext(ctx, `select n.nspname || '.' || p.proname || '(' || coalesce((select string_agg(format_type(a.t, null), ',' order by a.i) from unnest(p.proargtypes) with ordinality a(t, i)), '') || ')'
from pg_proc p join pg_namespace n on n.oid = p.pronamespace
where p.prokind = 'f' and n.nspname not in ('pg_catalog', 'information_schema', 'auth', 'storage', 'extensions') and n.nspname not like 'pg\_temp\_%' and not exists (select from pg_depend d where d.objid = p.oid and d.deptype = 'e')
union all select 'bucket ' || id from storage.buckets`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	real := map[string]bool{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		real[plainIdentity(s)] = true
	}
	listed := map[string]bool{}
	gaps := []string{}
	for _, x := range strings.Split(held, "; ") {
		if strings.HasPrefix(x, "gap ") {
			gaps = append(gaps, x)
			continue
		}
		s := strings.TrimSuffix(strings.TrimSuffix(x, " definer"), " uncertain")
		s, _, _ = strings.Cut(s, " public=")
		listed[plainIdentity(s)] = true
		// A function without a known schema is as open as an uncertain one.
		sure := x != "" && !strings.Contains(x, " uncertain") && (strings.HasPrefix(x, "bucket ") || strings.Contains(strings.Split(x, "(")[0], "."))
		if !sure {
			_, name, _ := strings.Cut("."+s, ".")
			gaps = append(gaps, "gap functions <nil>."+strings.Split(name[strings.LastIndex(strings.Split(name, "(")[0], ".")+1:], "(")[0])
		}
		if sure && !real[plainIdentity(s)] {
			t.Errorf("%s: %s is listed, Postgres has %v", name, x, keys(real))
		}
	}
	for s := range real {
		if listed[s] {
			continue
		}
		covered := false
		for _, g := range gaps {
			if strings.HasPrefix(s, "bucket ") {
				covered = covered || strings.HasPrefix(g, "gap buckets")
				continue
			}
			schema, fn, _ := strings.Cut(strings.TrimPrefix(g, "gap functions "), ".")
			sSchema, sFn, _ := strings.Cut(s, ".")
			sFn, _, _ = strings.Cut(sFn, "(")
			covered = covered || strings.HasPrefix(g, "gap functions") && (schema == "<nil>" || schema == sSchema) && (fn == "<nil>" || fn == sFn)
		}
		if !covered {
			t.Errorf("%s: Postgres has %s, which is not listed (%s)", name, s, held)
		}
	}
}

// plainIdentity is a function identity whose types have no schema and no
// quotes, because a type is listed as it was written.
func plainIdentity(s string) string {
	fn, args, ok := strings.Cut(s, "(")
	if !ok {
		return s
	}
	return fn + "(" + strings.ReplaceAll(qualifiedType.ReplaceAllString(args, ""), `"`, "")
}

func keys(m map[string]bool) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
