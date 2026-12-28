create table items (id bigint primary key, name text);
create function ping() returns int language sql as $$ select 1 $$;
-- Two functions of one name: the argument names select one.
create function find_items(prefix text, max_rows int default 10) returns int language sql as $$ select max_rows $$;
create function find_items(item_id bigint) returns int language sql as $$ select 1 $$;
