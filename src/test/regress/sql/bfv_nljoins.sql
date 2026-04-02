drop schema if exists nlj;
create schema nlj;
set search_path=nlj;
set optimizer_trace_fallback=on;
-- start_ignore
set optimizer_expression_constraints=on;
-- end_ignore
set optimizer_enable_hashjoin to off;
set enable_hashjoin to off;

-- Test that Redistribute Hashexpr has correct opfamily during IndexNLJoin
-- Test that Redistribute Hashexpr has correct opfamily during IndexNLJoin
create table inv (id varchar(20)) distributed by (id);
insert into inv values('000000000000        ');
create table monitor (
                         id character(20) primary key,
                         name character varying(1024)
) distributed by (id);
insert into monitor (id, name) values ('000000000000', 'john doe');

explain (costs off) select t1.id, t2.name from inv t1 join monitor t2 on t1.id = t2.id;
select t1.id, t2.name from inv t1 join monitor t2 on t1.id = t2.id;
explain (costs off) select t1.id, t2.name from inv t1 left join monitor t2 on t1.id = t2.id;
select t1.id, t2.name from inv t1 left join monitor t2 on t1.id = t2.id;

-- In IndexNLJoin, avoid requesting hash distribution on the outer side when outer and inner keys
-- belong to different opfamilies and are not binary coercible
create table part (eid varchar, id int) distributed by (eid);
create view partV as select part.eid from part where (part.id = 1);
create index bmidx on part using bitmap(id);
create table table1 (eid char) distributed by (eid);

insert into part select i::text, i from generate_series(1, 10)i;
insert into table1 select i::char from generate_series(1, 5)i;
analyze part;
analyze table1;

-- Expect: Broadcast motion on the outer child (table1)
explain (costs off) select A.eid from table1 A inner join partV B on A.eid = B.eid;
select A.eid from table1 A inner join partV B on A.eid = B.eid;

-- IndexNLLeft outer join variant with same expectations
explain (costs off) select A.eid from table1 A left outer join partV B on A.eid = B.eid;
select A.eid from table1 A left outer join partV B on A.eid = B.eid;
