package schema

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

// supabaseHeld links one Supabase set made of the given migration files and
// lists its functions and buckets as "name flags", with the gaps.
func supabaseHeld(t *testing.T, files ...string) string {
	t.Helper()
	sources := map[string][]byte{"supabase/config.toml": []byte("project_id = \"x\"\n")}
	for i, f := range files {
		sources[fmt.Sprintf("supabase/migrations/2024010%d000000_m.sql", i+1)] = []byte(f)
	}
	nodes, _, _ := Link(Input{Sources: sources})
	var out []string
	gaps := map[string]bool{}
	for _, n := range nodes {
		switch n.Kind {
		case "db_function":
			s := n.QualifiedName
			if n.Attributes["uncertain"] == true {
				s += " uncertain"
			}
			if n.Attributes["security"] == "definer" {
				s += " definer"
			}
			out = append(out, s)
		case "storage_bucket":
			s := fmt.Sprintf("bucket %s public=%v", n.QualifiedName, n.Attributes["public"])
			if n.Attributes["uncertain"] == true {
				s += " uncertain"
			}
			out = append(out, s)
		case "migration":
			platform := n.Attributes["platform"].(map[string]any)
			for _, k := range []string{"functions_not_listed", "buckets_not_listed"} {
				list, _ := platform[k].([]any)
				for _, x := range list {
					m := x.(map[string]any)
					gaps[fmt.Sprintf("gap %s %v.%v", strings.TrimSuffix(k, "_not_listed"), m["schema"], m["name"])] = true
				}
			}
		}
	}
	for g := range gaps {
		out = append(out, g)
	}
	sort.Strings(out)
	return strings.Join(out, "; ")
}

const body = " returns int language sql as 'select 1';\n"

// supabaseFunctionCases are the forms of rows SB-F1 and SB-S1: what a set
// holds at its end, and what stays open.
var supabaseFunctionCases = []struct {
	name  string
	files []string
	want  string
}{
	{"create, types normalised", []string{"create function f(a int4, b varchar(20), c vector(3), d int[] default '{}')" + body}, "public.f(integer,character varying,vector,integer[])"},
	{"replace keeps one", []string{"create function f(a int)" + body, "create or replace function public.f(a integer)" + body}, "public.f(integer)"},
	{"replace of another signature adds one", []string{"create function f(a int)" + body + "create or replace function f(a text)" + body}, "public.f(integer); public.f(text)"},
	{"out parameters are no identity", []string{"create function f(in a int, out b text) language sql as $$ select 'x' $$;"}, "public.f(integer)"},
	{"rename, schema, drop", []string{"create schema s; create function f()" + body + "create function g()" + body + "create function h()" + body,
		"alter function f() rename to f2; alter function g set schema s; drop function h;"}, "public.f2(); s.g()"},
	{"schema renamed and dropped", []string{"create schema s; create schema z; create function s.f()" + body + "create function z.f()" + body, "alter schema s rename to t; drop schema z cascade;"}, "t.f()"},
	{"a drop that does not say which", []string{"create function f(a mood)" + body, "drop function f(other.mood); drop function f(int);"}, "public.f(mood) uncertain"},
	{"security", []string{"create function f() returns int language sql security definer as 'select 1';create function g()" + body + "alter function g() security definer;"}, "public.f() definer; public.g() definer"},
	{"procedures, aggregates and temporary functions are left out", []string{"create procedure p() language sql as 'select 1'; create function pg_temp.t()" + body}, ""},
	{"a path set in the file ends with it", []string{"create schema s; set search_path = s; create function f()" + body, "create function g()" + body}, "public.g(); s.f()"},
	{"an unread path", []string{"select set_config('search_path', current_user, false); create function f()" + body}, "f()"},
	{"an extension", []string{"create extension pgcrypto with schema extensions; create extension pg_trgm;"}, "gap functions extensions.<nil>; gap functions public.<nil>"},
	{"code that is not read", []string{"create function f()" + body + "do $$ begin execute format('select %s', 1); end $$;"}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f() uncertain"},
	{"code that drops", []string{"create function f()" + body + "do $$ begin drop function f(); end $$;"}, "public.f() uncertain"},
	{"a schema written once", []string{"create function f(a extensions.vector)" + body, "drop function f(vector);"}, ""},
	{"a type dropped with cascade", []string{"create type m as enum ('a'); create function f(a m)" + body + "create function g(a int)" + body + "drop type m cascade;"}, "public.f(m) uncertain; public.g(integer)"},
	{"a comment that cannot be read", []string{"create function f()" + body + "comment on function f() is 'a''b' 'c';"}, "public.f()"},
	{"the rest of a file", []string{"create function f()" + body + "select 'open"}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f()"},
	{"unread code drops with a constant", []string{"create function f()" + body, "do $$ begin execute 'drop function f()'; execute v; end $$;"}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f() uncertain"},
	{"unread code drops with format", []string{"create function f()" + body, "do $$ begin execute format('drop function %I.f()', 'public'); end $$;"}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f() uncertain"},
	{"unread code without a constant", []string{"create function f()" + body, "do $$ declare v text; begin execute v; end $$;"}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f() uncertain"},
	{"unread code that builds the kind", []string{"create function f()" + body, "do $$ begin execute format('drop %s f()', 'func' || 'tion'); end $$;"}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f() uncertain"},
	{"unread code that builds a second statement", []string{"create function f()" + body, "do $$ begin execute format('select 1; %s', v); end $$;"}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f() uncertain"},
	{"unread code on policies", []string{"create function f()" + body, "do $$ begin execute format('drop policy %I on public.%I', a, b); end $$;"}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f()"},
	{"unread code with a quoted name", []string{"create function f()" + body, "do $$ begin execute (select 'alter table t drop constraint ' || quote_ident(conname) from pg_constraint limit 1); end $$;"}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f()"},
	{"unread code with a name that is not quoted", []string{"create function f()" + body, "do $$ begin execute (select 'alter table t drop constraint ' || conname from pg_constraint limit 1); end $$;"}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f() uncertain"},
	{"unread code that starts with a value", []string{"create function f()" + body, "do $$ begin execute (select quote_ident(v) || ' x' from t); end $$;"}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f() uncertain"},
	{"unread code with values", []string{"create function f()" + body, "do $$ begin execute format('update %I set x = $1', t) using 1; end $$;"}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f()"},
	{"unread code in a function it calls", []string{"create function f()" + body + "create function run() returns void language plpgsql as $$ begin execute 'drop function f()'; execute v; end $$;", "select run();"}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f() uncertain; public.run() uncertain"},
	{"unread code, then created again", []string{"create function f()" + body, "do $$ begin execute v; end $$; create or replace function public.f()" + body}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f()"},
	{"unread code on buckets", []string{"insert into storage.buckets (id, name) values ('a', 'a');", "do $$ begin perform storage.delete_bucket('a'); execute format('drop policy %I on t', p); end $$;"}, "bucket a public=false uncertain; gap buckets <nil>.<nil>; gap functions <nil>.<nil>"},
	{"unread code on rows of storage.buckets", []string{"insert into storage.buckets (id, name) values ('a', 'a');", "do $$ begin delete from storage.buckets where id = v; execute format('drop policy %I on t', p); end $$;"}, "bucket a public=false uncertain; gap buckets <nil>.<nil>; gap functions <nil>.<nil>"},
	{"unread code beside a query named buckets", []string{"insert into storage.buckets (id, name) values ('a', 'a');", "do $$ begin with buckets as (select 1) insert into t select * from buckets; execute format('drop policy %I on t', p); end $$;"}, "bucket a public=false; gap buckets <nil>.<nil>; gap functions <nil>.<nil>"},
	{"an insert whose triggers run unread code", []string{"create table t (id int); create function run() returns trigger language plpgsql as $$ begin execute format('drop policy %I on t', new.id); return new; end $$; create trigger r after insert on t for each row execute function run();" +
		"insert into storage.buckets (id, name) values ('a', 'a');"}, "bucket a public=false; gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.run()"},
	{"a bucket deleted by the platform's function", []string{"insert into storage.buckets (id, name) values ('a', 'a');", "select storage.delete_bucket('a');"}, "bucket a public=false uncertain"},
	{"a bucket deleted by read code", []string{"insert into storage.buckets (id, name) values ('a', 'a');", "do $$ begin delete from storage.buckets where id = 'a'; end $$;"}, "bucket a public=false uncertain; gap buckets <nil>.<nil>"},
	{"a rollback", []string{"create function f()" + body + "insert into storage.buckets (id, name) values ('a', 'a');", "begin; create function g()" + body + "insert into storage.buckets (id, name) values ('b', 'b'); rollback; create function h()" + body},
		"bucket a public=false; bucket b public=false uncertain; gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f(); public.g() uncertain; public.h()"},
	{"a rollback of a rename", []string{"create function f()" + body, "begin; alter function f() rename to g; rollback;"}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.g() uncertain"},
	{"a commit", []string{"begin; create function f()" + body + "commit;"}, "public.f()"},
	{"buckets", []string{"insert into storage.buckets (id, name, public) values ('a', 'a', true), ('b', 'b', false) on conflict (id) do nothing;"}, "bucket a public=true; bucket b public=false"},
	{"a bucket without public", []string{"insert into storage.buckets (id, name) values ('a', 'A');"}, "bucket a public=false"},
	{"an update", []string{"insert into storage.buckets (id, name) values ('a', 'a'), ('b', 'b');", "update storage.buckets set public = true where id = 'a';"}, "bucket a public=true; bucket b public=false"},
	{"an update of all", []string{"insert into storage.buckets (id, name) values ('a', 'a');", "update storage.buckets set public = true;"}, "bucket a public=<nil>"},
	{"a delete", []string{"insert into storage.buckets (id, name) values ('a', 'a'), ('b', 'b');", "delete from storage.buckets where id = 'a';"}, "bucket b public=false"},
	{"another delete", []string{"insert into storage.buckets (id, name) values ('a', 'a');", "delete from storage.buckets where name like 'a%';"}, "gap buckets <nil>.<nil>"},
	{"rows from a query", []string{"insert into storage.buckets (id, name) select 'a', 'a';"}, "gap buckets <nil>.<nil>"},
	{"a second insert that updates", []string{"insert into storage.buckets (id, name, public) values ('a', 'a', false);", "insert into storage.buckets (id, name, public) values ('a', 'a', true) on conflict (id) do update set public = true;"}, "bucket a public=<nil>"},
	{"in code", []string{"do $$ begin insert into storage.buckets (id, name) values ('a', 'a'); end $$;"}, "gap buckets <nil>.<nil>"},
	{"a path with the catalog", []string{"set search_path = public, pg_catalog, nope; create function f()" + body + "create function g()" + body + "drop function g();"}, "public.f()"},
	// Compared with Postgres by TestSupabaseFunctionsPostgres.
	{"const calls dropper", []string{`create function f() returns int language sql as 'select 1'; create function cleanup() returns int language plpgsql as $$ begin drop function if exists f(); return 1; end $$;`, `do $$ declare r record; begin execute 'select cleanup()'; execute format('select %s', 1); end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.cleanup() uncertain; public.f() uncertain"},
	{"format calls dropper", []string{`create function f() returns int language sql as 'select 1'; create function cleanup() returns int language plpgsql as $$ begin drop function if exists f(); return 1; end $$;`, `do $$ begin execute format('select %I()', 'cleanup'); end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.cleanup() uncertain; public.f() uncertain"},
	{"format calls dropper by catalog", []string{`create function f() returns int language sql as 'select 1'; create function cleanup() returns int language plpgsql as $$ begin drop function if exists f(); return 1; end $$;`, `do $$ declare r record; begin for r in select proname from pg_proc where proname like 'clean%' loop execute format('select public.%I()', r.proname); end loop; end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.cleanup() uncertain; public.f() uncertain"},
	{"split word concat", []string{`create function f() returns int language sql as 'select 1'; `, `do $$ begin execute 'drop func' || 'tion f()'; execute format('select %s', 1); end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f() uncertain"},
	{"split word format", []string{`create function f() returns int language sql as 'select 1'; `, `do $$ begin execute format('drop f%s f()', 'unction'); end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f() uncertain"},
	{"quote_ident glue", []string{`create function f() returns int language sql as 'select 1'; `, `do $$ begin execute 'drop f' || quote_ident('unction') || ' f()'; end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f() uncertain"},
	{"E string escape", []string{`create type m as enum ('a'); create function f(a m) returns int language sql as 'select 1'; `, `do $$ declare r record; begin execute E'drop type m\ncascade'; execute format('select %s', 1); end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f(m) uncertain"},
	{"E string escape 2", []string{`create function f() returns int language sql as 'select 1'; `, `do $$ declare r record; begin execute E'drop\tfunction\tf()'; execute format('select %s', 1); end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f() uncertain"},
	{"E string hex", []string{`create function f() returns int language sql as 'select 1'; `, `do $$ declare r record; begin execute E'drop f\x75nction f()'; execute format('select %s', 1); end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f() uncertain"},
	{"trigger through constant insert", []string{`create function f() returns int language sql as 'select 1'; create table t(id int); create function trg() returns trigger language plpgsql as $$ begin drop function if exists f(); return new; end $$; create trigger x after insert on t for each row execute function trg();`, `do $$ declare r record; begin execute 'insert into t values (1)'; execute format('select %s', 1); end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f() uncertain; public.trg() uncertain"},
	{"trigger through format insert", []string{`create function f() returns int language sql as 'select 1'; create table t(id int); create function trg() returns trigger language plpgsql as $$ begin drop function if exists f(); return new; end $$; create trigger x after insert on t for each row execute function trg();`, `do $$ begin execute format('insert into %I values (1)', 't'); end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f() uncertain; public.trg() uncertain"},
	{"view calls dropper", []string{`create function f() returns int language sql as 'select 1'; create function cleanup() returns int language plpgsql as $$ begin drop function if exists f(); return 1; end $$;create view v as select cleanup() as x;`, `do $$ declare r record; begin perform * from v; execute format('select %s', 1); end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.cleanup() uncertain; public.f() uncertain"},
	{"value with statement", []string{`create function f() returns int language sql as 'select 1'; `, `do $$ begin execute format('select %s', '1; drop fun' || 'ction f()'); end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f() uncertain"},
	{"call dropper directly", []string{`create function f() returns int language sql as 'select 1'; create function cleanup() returns int language plpgsql as $$ begin drop function if exists f(); return 1; end $$;`, `do $$ declare r record; begin perform cleanup(); execute format('select %s', 1); end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.cleanup() uncertain; public.f() uncertain"},
	{"event trigger", []string{`create function ev() returns event_trigger language plpgsql as $$ begin drop function if exists f(); end $$; create event trigger e on ddl_command_end when tag in ('CREATE TABLE') execute function ev();`, `create function f() returns int language sql as 'select 1'; `, `create table t(id int);`}, "public.ev() uncertain; public.f() uncertain"},
	{"schema type cascade", []string{`create schema s; create type s.m as enum ('a'); create function f(a s.m) returns int language sql as 'select 1'; `, `drop schema s cascade;`}, "public.f(s.m) uncertain"},
	{"begin atomic table", []string{`create table t(id int); create function f() returns bigint language sql begin atomic select count(*) from t; end;`, `drop table t cascade;`}, "public.f() uncertain"},
	{"default depends", []string{`create function g() returns int language sql as 'select 1'; create function f(a int default g()) returns int language sql as 'select 1'; `, `drop function g() cascade;`}, "public.f(integer) uncertain"},
	{"view of table cascade", []string{`create table t(id int); create view v as select * from t; create function f() returns setof v language sql as 'select 1';`, `drop table t cascade;`}, "public.f() uncertain"},
	{"domain over type", []string{`create type m as enum ('a'); create domain d as m; create function f(a d) returns int language sql as 'select 1'; `, `drop type m cascade;`}, "public.f(d) uncertain"},
	{"type renamed then dropped", []string{`create type m as enum ('a'); create function f(a m) returns int language sql as 'select 1'; `, `alter type m rename to n; drop type n cascade;`}, "public.f(n) uncertain"},
	{"type renamed function dropped", []string{`create type m as enum ('a'); create function f(a m) returns int language sql as 'select 1'; `, `alter type m rename to n; drop function f(n);`}, ""},
	{"enum replaced", []string{`create type m as enum ('a'); create function f(a m) returns int language sql as 'select 1'; `, `alter type m rename to n; create type m as enum ('a','b'); create or replace function f(a m) returns int language sql as 'select 1'; `}, "public.f(m); public.f(n)"},
	{"enum replaced and dropped", []string{`create type m as enum ('a'); create function f(a m) returns int language sql as 'select 1'; `, `alter type m rename to n; create type m as enum ('a','b'); create or replace function f(a m) returns int language sql as 'select 1'; drop function f(n); drop type n;`}, "public.f(m)"},
	{"table renamed", []string{`create table t(id int); create function f() returns setof t language sql as 'select 1';`, `alter table t rename to u; drop table u cascade;`}, "public.f() uncertain"},
	{"inherited", []string{`create table t(id int); create table c() inherits (t); create function f() returns setof c language sql as 'select 1';`, `drop table t cascade;`}, "public.f() uncertain"},
	{"view in schema", []string{`create schema s; create table s.t(id int); create view v as select * from s.t; create function f() returns setof v language sql as 'select 1';`, `drop schema s cascade;`}, "public.f() uncertain"},
	{"dynamic truncate", []string{`insert into storage.buckets (id, name) values ('a', 'a');`, `do $$ declare r record; begin for r in select 'storage' s, 'buckets' t loop execute format('truncate %I.%I', r.s, r.t); end loop; end $$;`}, "bucket a public=false uncertain; gap buckets <nil>.<nil>; gap functions <nil>.<nil>"},
	{"dynamic delete", []string{`insert into storage.buckets (id, name) values ('a', 'a');`, `do $$ declare r record; begin for r in select schemaname, tablename from pg_tables where schemaname='storage' loop execute format('delete from %I.%I', r.schemaname, r.tablename); end loop; end $$;`}, "bucket a public=false uncertain; gap buckets <nil>.<nil>; gap functions <nil>.<nil>"},
	{"delete in storage", []string{`insert into storage.buckets (id, name) values ('a', 'a');`, `do $$ declare r record; begin for r in select tablename from pg_tables where schemaname='storage' loop execute 'delete from storage.' || quote_ident(r.tablename); end loop; end $$;`}, "bucket a public=false uncertain; gap buckets <nil>.<nil>; gap functions <nil>.<nil>"},
	{"bucket const call", []string{`insert into storage.buckets (id, name) values ('a', 'a');create function wipe() returns int language sql as $$ delete from storage.buckets; select 1 $$;`, `do $$ declare r record; begin execute 'select wipe()'; execute format('select %s', 1); end $$;`}, "bucket a public=false uncertain; gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.wipe() uncertain"},
	{"body of code function", []string{`create function f() returns int language sql as 'select 1'; `, `do $$ begin execute 'create function mk() returns int language plpgsql as ''begin drop function if exists f(); return 1; end'''; end $$; select mk();`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; gap functions <nil>.mk; public.f() uncertain"},
	{"rollback to savepoint", []string{`begin; savepoint a; create function f() returns int language sql as 'select 1'; rollback to savepoint a; commit;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f() uncertain"},
	{"replaced keeps", []string{`create function f() returns int language sql as 'select 1'; create function cleanup() returns int language plpgsql as $$ begin drop function if exists f(); return 1; end $$;`, `do $$ begin perform cleanup(); execute format('select %s', 1); end $$; create or replace function f() returns int language sql as 'select 1'; `}, "f(); gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.cleanup() uncertain; public.f() uncertain"},
	{"dml cte drop", []string{`create function f() returns int language sql as 'select 1'; create function cleanup() returns int language plpgsql as $$ begin drop function if exists f(); return 1; end $$;`, `with x as (select cleanup()) select * from x;`}, "public.cleanup(); public.f() uncertain"},
	{"default calls dropper", []string{`create function f() returns int language sql as 'select 1'; create function cleanup() returns int language plpgsql as $$ begin drop function if exists f(); return 1; end $$;create table t(id int default cleanup());`, `insert into t default values;`}, "public.cleanup(); public.f() uncertain"},
	{"constant default", []string{`create function f() returns int language sql as 'select 1'; create function cleanup() returns int language plpgsql as $$ begin drop function if exists f(); return 1; end $$;create table t(id int default cleanup());`, `do $$ declare r record; begin execute format('insert into %I default values', 't'); execute format('select %s', 1); end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.cleanup() uncertain; public.f() uncertain"},
	{"generated check", []string{`create function f() returns int language sql as 'select 1'; create function cleanup() returns int language plpgsql as $$ begin drop function if exists f(); return 1; end $$;create table t(id int check (cleanup() = 1));`, `do $$ declare r record; begin execute 'insert into t values (1)'; execute format('select %s', 1); end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.cleanup() uncertain; public.f() uncertain"},
	{"create table as", []string{`create function f() returns int language sql as 'select 1'; create function cleanup() returns int language plpgsql as $$ begin drop function if exists f(); return 1; end $$;create view v as select cleanup() as x;`, `create table z as select * from v;`}, "public.cleanup() uncertain; public.f() uncertain"},
	{"materialized", []string{`create function f() returns int language sql as 'select 1'; create function cleanup() returns int language plpgsql as $$ begin drop function if exists f(); return 1; end $$;create view v as select cleanup() as x;`, `do $$ declare r record; begin execute 'create table z as select * from v'; execute format('select %s', 1); end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.cleanup() uncertain; public.f() uncertain"},
	{"top view", []string{`create function f() returns int language sql as 'select 1'; create function cleanup() returns int language plpgsql as $$ begin drop function if exists f(); return 1; end $$;create view v as select cleanup() as x;`, `select * from v;`}, "public.cleanup() uncertain; public.f() uncertain"},
	{"composite", []string{`create type m as enum ('a'); create type cc as (x m); create function f(a cc) returns int language sql as 'select 1'; `, `drop type m cascade;`}, "public.f(cc) uncertain"},
	{"array", []string{`create type m as enum ('a'); create function f(a m[]) returns int language sql as 'select 1'; `, `drop type m cascade;`}, "public.f(m[]) uncertain"},
	{"quoted type", []string{`create type "M" as enum ('a'); create function f(a "M") returns int language sql as 'select 1'; `, `drop type "M" cascade;`}, "public.f(M) uncertain"},
	{"table column type", []string{`create type m as enum ('a'); create function f() returns table (x m) language sql as $$ select 'a'::m $$;`, `drop type m cascade;`}, "public.f() uncertain"},
	{"out param type", []string{`create type m as enum ('a'); create function f(out x m) language sql as $$ select 'a'::m $$;`, `drop type m cascade;`}, "public.f() uncertain"},
	{"view cascade in read code", []string{`create type m as enum ('a'); create function f(a m) returns int language sql as 'select 1'; `, `do $$ begin drop type m cascade; end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f(m) uncertain"},
	{"type attr", []string{`create table t(id int); create function f(a t.id%type) returns int language sql as 'select 1'; `, `drop table t cascade;`}, "public.f(?) uncertain"},
	{"drop if exists type missing", []string{`create type m as enum ('a'); create function f(a m) returns int language sql as 'select 1'; `, `drop function f(a m);`}, ""},
	{"types moved", []string{`create schema s; create type m as enum ('a'); create function f(a m) returns int language sql as 'select 1'; `, `alter type m set schema s; drop function f(s.m);`}, ""},
	{"create same types moved", []string{`create schema s; create type m as enum ('a'); create function f(a public.m) returns int language sql as 'select 1'; `, `alter type m set schema s; drop schema s cascade;`}, "public.f(s.m) uncertain"},
	{"dropped trigger table", []string{`create table t(id int); create function trg() returns trigger language plpgsql as 'begin return new; end'; create trigger x after insert on t for each row execute function trg(); create function f() returns int language sql begin atomic select 1; end;`, `drop table t cascade;`}, "public.f(); public.trg()"},
	{"prepared", []string{`create function f() returns int language sql as 'select 1'; create function cleanup() returns int language plpgsql as $$ begin drop function if exists f(); return 1; end $$;`, `prepare p as select cleanup(); execute p;`}, "gap functions <nil>.<nil>; public.cleanup(); public.f() uncertain"},
	{"begin atomic calls", []string{`create function g() returns int language sql as 'select 1'; create function f() returns int language sql begin atomic select g(); end;`, `drop function g() cascade;`}, "public.f() uncertain"},
	{"language cased", []string{`create function f() returns int language sql as 'select 1'; `, `do language plpgsql $$ begin execute 'DROP FUNCTION f()'; end $$;`}, "public.f() uncertain"},
	{"routine list", []string{`create function f() returns int language sql as 'select 1'; create function g() returns int language sql as 'select 1'; `, `drop function f(), g();`}, ""},
	{"same name other schema path", []string{`create schema s;create function f() returns int language sql as 'select 1'; create function s.f() returns int language sql as 'select 1'; `, `set search_path = s, public; drop function f();`}, "public.f()"},
	{"path second", []string{`create schema s;create function f() returns int language sql as 'select 1'; `, `set search_path = s, public; drop function f();`}, ""},
	{"set local path", []string{`create schema s;create function f() returns int language sql as 'select 1'; `, `begin; set local search_path = s; create function g() returns int language sql as 'select 1'; commit; create function h() returns int language sql as 'select 1'; `}, "public.f(); public.h(); s.g()"},
	{"path to missing schema", []string{`set search_path = nope, public; create function g() returns int language sql as 'select 1'; `}, "g()"},
	{"view on type function chain", []string{`create function g() returns int language sql as 'select 1'; create view v as select g() as x; create function f() returns setof v language sql as 'select 1';`, `drop function g() cascade;`}, "public.f() uncertain"},
	{"string wrapped in replace", []string{`create function f() returns int language sql as 'select 1'; `, `do $$ begin execute format('select %s', replace('1; drop fxnction f()', 'x', 'u')); end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f() uncertain"},
	{"inventory bounded const dropper", []string{`create function f() returns int language sql as 'select 1'; create function cleanup() returns int language plpgsql as $$ begin drop function if exists f(); return 1; end $$;`, `do $$ begin execute 'select cleanup()'; end $$;`}, "public.cleanup(); public.f() uncertain"},
	{"owner drop owned quoted", []string{`create function f() returns int language sql as 'select 1'; `, `do $$ begin execute 'drop routine f()'; execute format('select %s', 1); end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f() uncertain"},
	{"bucket rename", []string{`insert into storage.buckets (id, name) values ('a', 'a');`, `do $$ begin execute format('update storage.%I set id = ''z''', 'buckets'); end $$;`}, "bucket a public=false uncertain; gap buckets <nil>.<nil>; gap functions <nil>.<nil>"},
	{"alter in code", []string{`create function f() returns int language sql as 'select 1'; `, `do $$ begin execute 'alter function f() rename to g'; end $$;`}, "gap functions <nil>.g; public.f() uncertain"},
	{"list", []string{`create function f() returns int language sql as 'select 1'; create function g() returns int language sql as 'select 1'; `, `do $$ begin drop function g(), f(); end $$;`}, "public.f() uncertain; public.g() uncertain"},
	{"part", []string{`create table t(id int, n int); create view v as select n from t; create function f() returns setof v language sql as 'select 1'; create function h() returns setof t language sql as 'select 1,1';`, `alter table t drop column n cascade;`}, "public.f() uncertain; public.h()"},
	{"schema type renamed", []string{`create schema a; create type a.m as enum ('x'); create function f(p a.m) returns int language sql as 'select 1'; `, `alter schema a rename to b; drop function f(b.m);`}, ""},
	{"local path", []string{`create schema s;create function f() returns int language sql as 'select 1'; `, `set local search_path = s; create function s.f() returns int language sql as 'select 1'; drop function f();`}, "public.f() uncertain; s.f() uncertain"},
	{"from func", []string{`create function f() returns int language sql as 'select 1'; create function cleanup() returns int language plpgsql as $$ begin drop function if exists f(); return 1; end $$;`, `do $$ begin execute format('create table z as select * from %I()', 'cleanup'); end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.cleanup() uncertain; public.f() uncertain"},
	{"code view", []string{`create function f() returns int language sql as 'select 1'; create function cleanup() returns int language plpgsql as $$ begin drop function if exists f(); return 1; end $$;`, `do $$ begin execute 'create view v as select cleanup() as x'; end $$;`, `select * from v;`}, "public.cleanup(); public.f() uncertain"},
	{"alter type rename in code then drop", []string{`create type m as enum ('a'); create function f(a m) returns int language sql as 'select 1'; `, `do $$ begin alter type m rename to n; end $$; drop function f(n);`}, "public.f(m) uncertain"},
	{"the platform's event trigger", []string{`create function f() returns int language sql as 'select 1'; create function rls_auto() returns event_trigger language plpgsql security definer as $$ declare cmd record; begin for cmd in select * from pg_event_trigger_ddl_commands() where command_tag in ('CREATE TABLE', 'CREATE TABLE AS') loop if cmd.schema_name in ('public') then execute format('alter table if exists %s enable row level security', cmd.object_identity); end if; end loop; end $$; create event trigger ensure_rls on ddl_command_end when tag in ('CREATE TABLE') execute function rls_auto();`, `create table t(id int);`}, "public.f(); public.rls_auto() definer"},
	{"grants in code", []string{`create function f() returns int language sql as 'select 1'; `, `do $$ declare s text; begin foreach s in array array['public'] loop execute format('grant select on all tables in schema %I to anon', s); execute format('grant execute on function public.%s to anon', 'f()'); end loop; end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f()"},
	{"a query over rows", []string{`create function f() returns int language sql as 'select 1'; create table t(id int);`, `do $$ declare r record; begin for r in execute format('select id from %I where id > %L', 't', 0) loop null; end loop; end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f()"},
	{"overload dropped with cascade", []string{`create function g() returns int language sql as 'select 1'; create function g(a int) returns int language sql as 'select 1'; create function f() returns int language sql begin atomic select g(1); end;`, `drop function g(int) cascade;`}, "public.f() uncertain; public.g()"},
	{"a view renamed", []string{`create view v as select 1 as x; create function f() returns setof v language sql as 'select 1';`, `alter view v rename to w; drop view w cascade;`}, "public.f() uncertain"},
	{"a column renamed", []string{`create table t(id int); create function f() returns setof t language sql as 'select 1';`, `alter table t rename column id to n;`}, "public.f()"},
	{"comment between words", []string{`create function f() returns int language sql as 'select 1'; `, `do $$ begin execute 'drop/**/function f()'; execute format('select count(*) from %I', 'pg_class'); end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f() uncertain"},
	{"rollback of a path", []string{`create schema s;create function f() returns int language sql as 'select 1'; `, `begin; set search_path = s; rollback; create function g() returns int language sql as 'select 1'; `}, "g(); gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f()"},
	{"table dropped, other types", []string{`create table t(id int); create table u(id int); create function f() returns setof u language sql as 'select 1';`, `drop table t cascade;`}, "public.f()"},
	{"constraint dropped", []string{`create table t(id int primary key); create function f() returns setof t language sql as 'select 1';`, `alter table t drop constraint t_pkey cascade;`}, "public.f()"},
	{"server cascade", []string{`create type m as enum ('a'); create function f(a m) returns int language sql as 'select 1'; create function g(a int) returns int language sql as 'select 1'; `, `drop owned by anon cascade;`}, "public.f(m) uncertain; public.g(integer) uncertain"},
	{"value list", []string{`create function f() returns int language sql as 'select 1'; create table t(id int);`, `do $$ begin execute format('create index %I on %I (%s)', 'i', 't', 'id'); end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f() uncertain"},
	{"glued policy names", []string{`create function f() returns int language sql as 'select 1'; create table t(id int);`, `do $$ declare n text := 't'; begin execute format('create policy %s_select on %I for select using (true)', n, n); execute format('create policy "%s read" on public.%s for select using (true)', n, n); end $$;`}, "gap buckets <nil>.<nil>; gap functions <nil>.<nil>; public.f()"},
}

// TestSupabaseFunctions checks rows SB-F1 and SB-S1 form by form.
func TestSupabaseFunctions(t *testing.T) {
	for _, c := range supabaseFunctionCases {
		if got := supabaseHeld(t, c.files...); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
}

// TestSupabaseFunctionPlace: a function stands where its current body is
// written; the statements before that are its history, as for a table.
func TestSupabaseFunctionPlace(t *testing.T) {
	first := "create function total(a int) returns int language sql as 'select 1';\n"
	second := "-- the sum was wrong\ncreate or replace function public.total(a integer) returns int language sql as 'select 2';\n"
	third := "create or replace function total(a int) returns int language sql as 'select 3';\n\ncreate function other() returns int language sql as 'select 0';\n"
	link := func(files ...string) (contract.Node, map[string][]string) {
		sources := map[string][]byte{"supabase/config.toml": []byte("project_id = \"x\"\n")}
		for i, f := range files {
			sources[fmt.Sprintf("supabase/migrations/2024010%d000000_m.sql", i+1)] = []byte(f)
		}
		nodes, edges, _ := Link(Input{Sources: sources})
		var out contract.Node
		history := map[string][]string{}
		for _, n := range nodes {
			if n.Kind == "db_function" && n.Name == "total" {
				out = n
			}
		}
		for _, e := range edges {
			if e.Target != out.Identity {
				continue
			}
			for _, x := range e.Evidence {
				history[e.Kind] = append(history[e.Kind], fmt.Sprintf("%s:%d", x.File, x.Span.StartLine))
			}
		}
		sort.Strings(history["alters"])
		return out, history
	}
	one, _ := link(first)
	n, history := link(first, second, third)
	if n.File != "supabase/migrations/20240103000000_m.sql" || n.Span.StartLine != 1 || n.ContentHash != contract.ContentHash([]byte(strings.SplitN(third, "\n", 2)[0])) {
		t.Errorf("the function stands at %s:%d with %s", n.File, n.Span.StartLine, n.ContentHash)
	}
	for _, x := range []contract.Node{one, n} {
		if _, file, _, err := contract.ParseIdentity(x.Identity); err != nil || file != x.File {
			t.Errorf("%s stands in %s: %v", x.Identity, x.File, err)
		}
		created, _ := x.Attributes["created"].(map[string]any)
		if created["file"] != "supabase/migrations/20240101000000_m.sql" {
			t.Errorf("created at %v", created)
		}
	}
	want := map[string][]string{"contains": {"supabase/migrations/20240101000000_m.sql:1"}, "alters": {"supabase/migrations/20240102000000_m.sql:2", "supabase/migrations/20240103000000_m.sql:1"}}
	if fmt.Sprint(history) != fmt.Sprint(want) {
		t.Errorf("history %v, want %v", history, want)
	}
	// A rename changes no body.
	renamed, _ := link(strings.Replace(first, "total", "sum", 1), "alter function sum(int) rename to total;\n")
	if renamed.File != "supabase/migrations/20240101000000_m.sql" {
		t.Errorf("a renamed function stands at %s", renamed.File)
	}
}
