create or replace function public.add(a int4, b int4) returns int
language sql immutable strict as $$ select b + a $$;
alter function public.old_name(integer) rename to new_name;
alter function public.to_api(integer) set schema api;
alter function public.list_notes(uuid, integer, integer) set search_path = public;
drop function if exists public.gone(integer);

-- Code of the migration creates one function and may change another.
create function public.may_change(x integer) returns integer
language sql immutable as $$ select x $$;
do $$
begin
  create or replace function public.from_code() returns integer language sql as 'select 1';
  if false then
    drop function public.may_change(integer);
  end if;
end $$;

-- Unqualified names go to public.
create function unqualified(x text default 'a') returns text
language sql immutable as $$ select x $$;

insert into storage.buckets (id, name) values ('temporary', 'temporary');
update storage.buckets set public = true where id = 'documents';
delete from storage.buckets where id = 'temporary';

-- One definition is left of two: the arguments must still fit it.
create function public.two(a integer) returns integer
language sql immutable as $$ select a $$;
create function public.two(a integer, b integer) returns integer
language sql immutable as $$ select a + b $$;
drop function public.two(integer);
