create table public.notes (id bigint primary key, body text);
alter table public.notes enable row level security;
create function public.count_notes() returns bigint language sql stable as $$ select count(*) from public.notes $$;
