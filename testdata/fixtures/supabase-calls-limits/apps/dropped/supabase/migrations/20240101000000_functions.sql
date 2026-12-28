create function public.dropped_by_code() returns integer language sql immutable as $$ select 1 $$;
create function public.made_again() returns integer language sql immutable as $$ select 1 $$;
insert into storage.buckets (id, name) values ('old', 'old');
