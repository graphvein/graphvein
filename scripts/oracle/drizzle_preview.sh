#!/usr/bin/env bash
# The oracle of the previews of Drizzle 1.0 (row DR-K4, ADR 0059). Never run by CI.
#
# It installs the pinned previews from npm into scratch (--ignore-scripts), has
# drizzle-kit print the SQL of the schemas of testdata/fixtures/drizzle-preview
# (export: no database), applies the Postgres one to a fresh database of the
# scratch cluster of scripts/cloud-postgres.sh and the SQLite one to a scratch
# file, and writes both catalogs beside the fixture. Fixtures only.
#
#   bash scripts/oracle/drizzle_preview.sh SCRATCH POSTGRES_URL
set -euo pipefail
scratch=$1 url=$2
root=$(cd "$(dirname "$0")/../.." && pwd)
fixture=$root/testdata/fixtures/drizzle-preview
mkdir -p "$scratch"
cd "$scratch"
printf '{"private":true,"type":"module"}\n' > package.json
npm install --ignore-scripts --no-audit --no-fund --silent drizzle-orm@1.0.0-rc.5 drizzle-kit@1.0.0-rc.5
for part in relay app; do mkdir -p $part; cp -r "$fixture/$part/src" $part/; done
npx --no-install drizzle-kit export --dialect postgresql --schema relay/src/schema.ts > relay.sql
npx --no-install drizzle-kit export --dialect sqlite --schema app/src/schema.ts > app.sql
[ -s relay.sql ] && [ -s app.sql ]
psql "$url" -q -c 'DROP DATABASE IF EXISTS drizzle_preview' -c 'CREATE DATABASE drizzle_preview'
db=${url%/*}/drizzle_preview
psql "$db" -q -v ON_ERROR_STOP=1 -f relay.sql
psql "$db" -At -v ON_ERROR_STOP=1 > "$fixture/oracle/relay.json" <<'SQL'
SELECT json_build_object(
 'columns', (SELECT json_agg(json_build_array(c.relname, a.attname, format_type(a.atttypid, a.atttypmod), a.attnotnull, pg_get_expr(d.adbin, d.adrelid)) ORDER BY c.relname, a.attnum)
   FROM pg_attribute a JOIN pg_class c ON c.oid = a.attrelid LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum WHERE c.relkind = 'r' AND c.relnamespace = 'public'::regnamespace AND a.attnum > 0 AND NOT a.attisdropped),
 'constraints', (SELECT json_agg(json_build_array(c.relname, n.contype, n.conname, pg_get_constraintdef(n.oid)) ORDER BY c.relname, n.conname)
   FROM pg_constraint n JOIN pg_class c ON c.oid = n.conrelid WHERE n.contype IN ('p','u','f','c') AND c.relnamespace = 'public'::regnamespace),
 'indexes', (SELECT json_agg(json_build_array(tablename, indexname) ORDER BY tablename, indexname) FROM pg_indexes WHERE schemaname = 'public'));
SQL
psql "$url" -q -c 'DROP DATABASE drizzle_preview'
node --no-warnings - "$fixture/oracle/app.json" <<'JS'
const { DatabaseSync } = require("node:sqlite");
const fs = require("fs");
const db = new DatabaseSync(":memory:");
db.exec(fs.readFileSync("app.sql", "utf8"));
const columns = [], indexes = [];
for (const { name } of db.prepare("select name from sqlite_master where type='table' and name not like 'sqlite_%' order by name").all()) {
  for (const c of db.prepare("select * from pragma_table_info(?)").all(name)) columns.push([name, c.name, c.type.toLowerCase(), !!c.notnull, c.dflt_value, c.pk > 0]);
  for (const i of db.prepare("select name from pragma_index_list(?) order by name").all(name)) indexes.push([name, i.name]);
}
fs.writeFileSync(process.argv[2], JSON.stringify({ columns, indexes }) + "\n");
JS
