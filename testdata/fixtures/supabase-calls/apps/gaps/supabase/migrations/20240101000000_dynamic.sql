create function public.known() returns integer language sql immutable as $$ select 1 $$;
do $$
declare s text;
begin
  foreach s in array array['a', 'b'] loop
    execute format('create function public.made_%s() returns integer language sql as ''select 1''', s);
  end loop;
end $$;
insert into storage.buckets (id, name) select 'made', 'made';
