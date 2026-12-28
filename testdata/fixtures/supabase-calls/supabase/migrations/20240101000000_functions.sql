create schema api;
create type public.mood as enum ('calm', 'busy');

create function public.add(a integer, b integer) returns integer
language sql immutable as $$ select a + b $$;

create function public.list_notes(owner uuid, page int default 1, size int default 20)
returns table (id bigint, body text)
language sql stable security definer as $$ select 1::bigint, 'note'::text $$;

-- Two definitions of one name: the argument names select one.
create function public.search(query text) returns text
language sql stable as $$ select query $$;
create function public.search(query text, max_rows integer) returns text
language sql stable as $$ select query $$;

-- Two definitions the argument names cannot tell apart.
create function public.convert(value text) returns text
language sql immutable as $$ select value $$;
create function public.convert(value integer) returns text
language sql immutable as $$ select value::text $$;

-- One named definition and one that takes the whole body.
create function public.track(event text) returns text
language sql immutable as $$ select event $$;
create function public.track(jsonb) returns text
language sql immutable as $$ select $1::text $$;

create function public.touch() returns trigger
language plpgsql as $$ begin return new; end $$;
create function public.positional(integer, integer) returns integer
language sql immutable as $$ select $1 + $2 $$;
create function public.set_mood(who uuid, value public.mood) returns void
language sql as $$ select $$;
create function public.old_name(x integer) returns integer
language sql immutable as $$ select x $$;
create function public.to_api(x integer) returns integer
language sql immutable as $$ select x $$;
create function public.gone(x integer) returns integer
language sql immutable as $$ select x $$;
create function api.ping() returns text language sql immutable as $$ select 'pong' $$;
create procedure public.cleanup() language sql as $$ select 1 $$;

insert into storage.buckets (id, name, public) values
  ('avatars', 'avatars', true),
  ('documents', 'documents', false);
