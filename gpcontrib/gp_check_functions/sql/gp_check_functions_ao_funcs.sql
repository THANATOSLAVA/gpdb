-- Run some basic tests on the gp_check_functions UDFs that deal with AO segfiles.
-- The exact output varies depending on cluster configuration and concurrent
-- activity in the system, so for most functions, we only do count(*). That
-- at least verifies that they don't crash.

create extension if not exists gp_check_functions;

-- Create some tables with various seg layout for testing aoseg/aocsseg UDFs.
create table checkfuncs_ao_test(a int) with (appendonly, compresslevel=5);
create table checkfuncs_aocs_test(a int) with (appendonly, orientation=column, compresslevel=5);
insert into checkfuncs_ao_test select * from generate_series(1,10);
insert into checkfuncs_aocs_test select * from generate_series(1,10);
delete from checkfuncs_ao_test where a % 2 = 0;
delete from checkfuncs_aocs_test where a % 2 = 0;
vacuum checkfuncs_ao_test;
vacuum checkfuncs_aocs_test;
insert into checkfuncs_ao_test select * from generate_series(1,10);
insert into checkfuncs_aocs_test select * from generate_series(1,10);
begin;
alter table checkfuncs_ao_test add column b int default 123;
insert into checkfuncs_ao_test select * from generate_series(1,100);
end;
begin;
alter table checkfuncs_aocs_test add column b int default 123;
insert into checkfuncs_aocs_test select * from generate_series(1,100);
end;
alter table checkfuncs_ao_test add column c int;
alter table checkfuncs_aocs_test add column c int;
analyze checkfuncs_ao_test;
analyze checkfuncs_aocs_test;
-- some corner cases: empty tables, either from start, or after all column being dropped.
create table checkfuncs_ao_test_empty1() with(appendonly);
create table checkfuncs_aocs_test_empty1() with(appendonly, orientation=column);
create table checkfuncs_ao_test_empty2(a int) with(appendonly);
create table checkfuncs_aocs_test_empty2(a int) with(appendonly, orientation=column);
insert into checkfuncs_ao_test_empty2 select * from generate_series(1,10);
insert into checkfuncs_aocs_test_empty2 select * from generate_series(1,10);
alter table checkfuncs_ao_test_empty2 drop column a;
alter table checkfuncs_aocs_test_empty2 drop column a;

-- AO/CO partitioned tables have empty aoseg info. They won't produce any rows in the aoseg UDFs.
create table checkfuncs_ao_test_part(a int, b int, c text)  with (appendonly)
partition by range (b) 
subpartition by list(c) 
subpartition template
(
	subpartition l1 values ('subpart')
)
(
	partition p1 start(0) end(100),
	partition p2 start(100) end(200)
);
insert into checkfuncs_ao_test_part select i,i,'subpart' from generate_series(1,199)i;

create table checkfuncs_co_test_part(a int, b int, c text) with (appendonly, orientation=column)
partition by range (b) 
subpartition by list(c) 
subpartition template
(
	subpartition l1 values ('subpart')
)
(
	partition p1 start(0) end(100),
	partition p2 start(100) end(200)
);
insert into checkfuncs_co_test_part select i,i,'subpart' from generate_series(1,199)i;

-- Functions to collect all ao or co tables' segfile info in one dispatch.
select aorel::regclass, segment_id, segno, eof, tupcount, varblockcount, eof_uncompressed, modcount, formatversion, state
from (select (__gp_aoseg_all()).* from gp_dist_random('gp_id'))q order by 1,2,3;
select aocsrel::regclass, segment_id, segno, column_num, physical_segno, tupcount, eof, eof_uncompressed, modcount, formatversion, state
from (select (__gp_aocsseg_all()).* from gp_dist_random('gp_id'))q order by 1,2,3,4;

-- function to collect _both_ ao and co tables' segfile info in one dispatch,
-- only showing the summary of all segs per-table (if AO) or per-table-per-column (if CO).
select rel::regclass, segment_id, column_num, tupcount, varblockcount, eof, eof_uncompressed, modcount, formatversion
from __gp_seg_all_summary() order by 1,2,3;

-- Zero-column CO tables might have problem with pg_dumpall in later tests.
-- We've decided to ignore that problem in 6X (in 7X it's fixed in https://github.com/greenplum-db/gpdb/pull/17157).
drop table checkfuncs_aocs_test_empty1;
drop table checkfuncs_aocs_test_empty2;
