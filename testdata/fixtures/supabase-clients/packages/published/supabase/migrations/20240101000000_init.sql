create table notes (id bigint primary key);
create function tick() returns int language sql as $$ select 1 $$;
