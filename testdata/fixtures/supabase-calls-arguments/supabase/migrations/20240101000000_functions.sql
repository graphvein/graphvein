-- One definition per name, so only the arguments can refuse a call.
create function public.one(a integer) returns integer
language sql as $$ select a $$;
create function public.two(a integer, b integer) returns integer
language sql as $$ select a + b $$;
create function public.page(size integer default 10) returns integer
language sql as $$ select size $$;
create function public.none() returns integer
language sql as $$ select 1 $$;
create function public.folded(userId integer) returns integer
language sql as $$ select userId $$;
create function public.quoted("userId" integer) returns integer
language sql as $$ select "userId" $$;
create function public.total(first integer, variadic rest integer[]) returns integer
language sql as $$ select first $$;
create function public.with_result(a integer, out doubled integer)
language sql as $$ select a * 2 $$;
create function public.both_ways(inout a integer)
language sql as $$ select a $$;

-- One parameter without a name: the API hands over the whole body.
create function public.whole_json(json) returns text
language sql as $$ select $1::text $$;
create function public.whole_text(text) returns text
language sql as $$ select $1 $$;
create function public.half_named(text, b integer) returns text
language sql as $$ select $1 $$;
create function public.named_json(data json) returns text
language sql as $$ select data::text $$;

-- Two definitions, chosen by the names.
create function public.find(a integer) returns integer
language sql as $$ select a $$;
create function public.find(a integer, b integer) returns integer
language sql as $$ select a + b $$;
create function public.take(event integer) returns integer
language sql as $$ select event $$;
create function public.take(jsonb) returns integer
language sql as $$ select 1 $$;

-- The API reads the names of all parameters in order, so the name of an OUT
-- parameter before an input parameter stands for the input.
create function public.out_first(out doubled integer, a integer)
language sql as $$ select a * 2 $$;
