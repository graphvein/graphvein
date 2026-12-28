create function public.kept() returns integer language sql immutable as $$ select 1 $$;
insert into storage.buckets (id, name) values ('kept', 'kept');
