begin;
create function public.undone() returns integer language sql immutable as $$ select 1 $$;
insert into storage.buckets (id, name) values ('undone', 'undone');
rollback;
create function public.after_it() returns integer language sql immutable as $$ select 1 $$;
