-- test tuple store memleak fix
create temp table ts_memleak (a text, b text, c text) with (appendonly=true) distributed randomly;
insert into ts_memleak
select repeat(random()::text, 8192),
       repeat(random()::text, 8192),
       repeat(random()::text, 8129)
from generate_series(1, 200)i;

insert into ts_memleak select x.a, x.b, x.c from ts_memleak x, ts_memleak y;
insert into ts_memleak select * from ts_memleak;
insert into ts_memleak select * from ts_memleak;
insert into ts_memleak select * from ts_memleak;
insert into ts_memleak select * from ts_memleak;
insert into ts_memleak select * from ts_memleak;
insert into ts_memleak select * from ts_memleak;


-- without fix, the above data size will lead to OOM under below config
show gp_vmem_protect_limit;

-- return next will put tuple into a tuplestore
create or replace function get_all_ts() returns setof ts_memleak as
$body$
declare
    r ts_memleak%rowtype;
begin
    for r in
        select * from ts_memleak
    loop
        return next r; -- return current row of select
    end loop;
    return;
end;
$body$
language plpgsql;

select count(*) from get_all_ts();
drop function get_all_ts();
drop table ts_memleak;
