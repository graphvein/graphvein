create table public.notes (id bigint primary key, body text);
create function public.count_notes() returns bigint language sql stable as $$ select count(*) from public.notes $$;
insert into storage.buckets (id, name) values ('files', 'files');
do $$
declare p record;
begin
  for p in select policyname, tablename from pg_policies where schemaname = 'public' loop
    execute format('drop policy if exists %I on public.%I', p.policyname, p.tablename);
  end loop;
  execute 'alter publication supabase_realtime add table public.notes';
end $$;
