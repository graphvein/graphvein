do $$
begin
  execute 'drop function if exists public.dropped_by_code()';
  execute format('drop function if exists %I.made_again()', 'public');
  perform storage.delete_bucket('old');
end $$;
create or replace function public.made_again() returns integer language sql immutable as $$ select 2 $$;
insert into storage.buckets (id, name) values ('new', 'new');
