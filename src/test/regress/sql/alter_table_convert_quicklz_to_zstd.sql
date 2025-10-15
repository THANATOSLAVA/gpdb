--
-- Test for "ALTER TABLE SET WITH(REORGANIZE, convert_quicklz_to_zstd)".
--
-- This command converts quicklz to zstd for corresponding reloption or column
-- encoding option of AO/CO tables, and rewrite the tables with the new compresstype.
--

PREPARE check_reloptions AS
select -1 as segment_id, reloptions
  from pg_class c
where relname = $1
union all
select c.gp_segment_id as segment_id, reloptions
  from gp_dist_random('pg_class') c
where relname = $1;

PREPARE check_pg_appendonly AS
select -1 as segment_id, compresstype, compresslevel
from pg_appendonly where relid = $1::regclass
union all
select gp_segment_id, compresstype, compresslevel
from gp_dist_random('pg_appendonly') where relid = $1::regclass;

PREPARE check_pg_attribute_encoding AS
select -1 as segment_id, attnum, attoptions
from pg_attribute_encoding where attrelid = $1::regclass
union all
select gp_segment_id, attnum, attoptions
from gp_dist_random('pg_attribute_encoding') where attrelid = $1::regclass;

--
-- Common cases:
-- For AO tables, if reloption is quicklz , whole table will be converted
-- to zstd.
-- For CO tables, if reloption is quicklz, all columms except those with their
-- own ENCODING options will be converted to zstd.
-- For CO tables, if reloption is not quicklz but some column ENCODING option is,
-- then only those columns will be converted to zstd.
--

-- AO tables
create table t_convertquicklz_ao1(a int, b int, c text) with(appendonly, compresstype=quicklz);
create table t_convertquicklz_ao2(a int, b int, c text) with(appendonly, compresstype=quicklz, compresslevel=1);
create table t_convertquicklz_ao3(a int, b int, c text) with(appendonly, compresstype=zlib, compresslevel=5);
-- CO tables
create table t_convertquicklz_co1(a int, b int, c text) with(appendonly, orientation=column, compresstype=quicklz);
create table t_convertquicklz_co2(a int, b int encoding (compresstype=quicklz), c text) with(appendonly, orientation=column);
create table t_convertquicklz_co3(a int, b int encoding (compresstype=quicklz), c text encoding (compresslevel=5)) with(appendonly, orientation=column, compresstype=zlib);
-- heap table, just to help verify the results for AO/CO
create table t_convertquicklz_heap(a int, b int, c text);

-- insert some data
insert into t_convertquicklz_ao1 select i,i,i::text from generate_series(1,1000)i;
insert into t_convertquicklz_ao2 select i,i,i::text from generate_series(1,1000)i;
insert into t_convertquicklz_ao3 select i,i,i::text from generate_series(1,1000)i;
insert into t_convertquicklz_co1 select i,i,i::text from generate_series(1,1000)i;
insert into t_convertquicklz_co2 select i,i,i::text from generate_series(1,1000)i;
insert into t_convertquicklz_co3 select i,i,i::text from generate_series(1,1000)i;
insert into t_convertquicklz_heap select i,i,i::text from generate_series(1,1000)i;

-- firstly check some unsupported syntax
alter table t_convertquicklz_ao1 set with(convert_quicklz_to_zstd, reorganize);
alter table t_convertquicklz_ao1 set with(reorganize, compresstype=zstd);
alter table t_convertquicklz_ao1 set with(reorganize, compresstype=zstd, convert_quicklz_to_zstd);
alter table t_convertquicklz_ao1 set with(reorganize=false, convert_quicklz_to_zstd);

-- AO tables
alter table t_convertquicklz_ao1 set with(reorganize, convert_quicklz_to_zstd);
alter table t_convertquicklz_ao2 set with(reorganize, convert_quicklz_to_zstd);
alter table t_convertquicklz_ao3 set with(reorganize, convert_quicklz_to_zstd);
-- check reloptions and pg_appendonly
execute check_reloptions('t_convertquicklz_ao1');
execute check_pg_appendonly('t_convertquicklz_ao1');
execute check_reloptions('t_convertquicklz_ao2');
execute check_pg_appendonly('t_convertquicklz_ao2');
execute check_reloptions('t_convertquicklz_ao3');
execute check_pg_appendonly('t_convertquicklz_ao3');
-- verify results
select * from t_convertquicklz_ao1 except select * from t_convertquicklz_heap;
select * from t_convertquicklz_ao2 except select * from t_convertquicklz_heap;
select * from t_convertquicklz_ao3 except select * from t_convertquicklz_heap;

-- CO tables
alter table t_convertquicklz_co1 set with(reorganize, convert_quicklz_to_zstd);
alter table t_convertquicklz_co2 set with(reorganize, convert_quicklz_to_zstd);
alter table t_convertquicklz_co3 set with(reorganize, convert_quicklz_to_zstd);
-- check reloptions, pg_appendonly and pg_attribute_encoding
execute check_reloptions('t_convertquicklz_co1');
execute check_pg_appendonly('t_convertquicklz_co1');
execute check_pg_attribute_encoding('t_convertquicklz_co1');
execute check_reloptions('t_convertquicklz_co2');
execute check_pg_appendonly('t_convertquicklz_co2');
execute check_pg_attribute_encoding('t_convertquicklz_co2');
execute check_reloptions('t_convertquicklz_co3');
execute check_pg_appendonly('t_convertquicklz_co3');
execute check_pg_attribute_encoding('t_convertquicklz_co3');
-- verify results
select * from t_convertquicklz_co1 except select * from t_convertquicklz_heap;
select * from t_convertquicklz_co2 except select * from t_convertquicklz_heap;
select * from t_convertquicklz_co3 except select * from t_convertquicklz_heap;

--
-- the gp_default_storage_options should NOT be respected by REORGANIZE
--

create table t_convertquicklz_ao4(a int, b int, c text) with(appendonly, compresstype=quicklz);
create table t_convertquicklz_co4(a int, b int, c text) with(appendonly, orientation=column, compresstype=quicklz);
insert into t_convertquicklz_ao4 select i,i,i::text from generate_series(1,1000)i;
insert into t_convertquicklz_co4 select i,i,i::text from generate_series(1,1000)i;
set gp_default_storage_options = 'compresstype=quicklz, compresslevel=1';

-- AO table
alter table t_convertquicklz_ao4 set with(reorganize, convert_quicklz_to_zstd);
execute check_reloptions('t_convertquicklz_ao4');
execute check_pg_appendonly('t_convertquicklz_ao4');
select * from t_convertquicklz_ao4 except select * from t_convertquicklz_heap;

-- CO table
alter table t_convertquicklz_co4 set with(reorganize, convert_quicklz_to_zstd);
execute check_reloptions('t_convertquicklz_co4');
execute check_pg_appendonly('t_convertquicklz_co4');
execute check_pg_attribute_encoding('t_convertquicklz_co4');
select * from t_convertquicklz_co4 except select * from t_convertquicklz_heap;

reset gp_default_storage_options;

--
-- partitioned table
--

-- Case 1: root partition has quicklz reloption.
-- In this case, the conversion recurses into the child partition so that both
-- root and child partition will be converted to zstd, except for child partitions
-- that is not quicklz.
create table t_convertquicklz_part_ao(a int, b int, c text)
  with(appendonly=true, compresstype=quicklz)
  partition by range(b) (start(1) end(900) every(100));
alter table t_convertquicklz_part_ao
  add partition non_quicklz start(900) end(1001)
    with (appendonly=true, compresstype=zlib);
create table t_convertquicklz_part_co(a int, b int, c text)
  with(appendonly=true, orientation=column, compresstype=quicklz)
  partition by range(b) (start(1) end(900) every(100));
alter table t_convertquicklz_part_co
  add partition non_quicklz start(900) end(1001)
    with (appendonly=true, orientation=column, compresstype=zlib);

insert into t_convertquicklz_part_ao select i,i,i::text from generate_series(1,1000)i;
insert into t_convertquicklz_part_co select i,i,i::text from generate_series(1,1000)i;

-- Firstly, just alter one child, and only that child should be converted.
-- AO table
alter table t_convertquicklz_part_ao_1_prt_1 set with(reorganize, convert_quicklz_to_zstd);
execute check_reloptions('t_convertquicklz_part_ao');
execute check_pg_appendonly('t_convertquicklz_part_ao');
execute check_reloptions('t_convertquicklz_part_ao_1_prt_1');
execute check_pg_appendonly('t_convertquicklz_part_ao_1_prt_1');
select * from t_convertquicklz_part_ao except select * from t_convertquicklz_heap;
-- CO table
alter table t_convertquicklz_part_co_1_prt_1 set with(reorganize, convert_quicklz_to_zstd);
execute check_reloptions('t_convertquicklz_part_co');
execute check_pg_appendonly('t_convertquicklz_part_co');
execute check_pg_attribute_encoding('t_convertquicklz_part_co');
execute check_reloptions('t_convertquicklz_part_co_1_prt_1');
execute check_pg_appendonly('t_convertquicklz_part_co_1_prt_1');
execute check_pg_attribute_encoding('t_convertquicklz_part_co_1_prt_1');
select * from t_convertquicklz_part_co except select * from t_convertquicklz_heap;

-- Now alter the root, and all tables besides the one with their own compresstype will be zstd.
-- AO table
alter table t_convertquicklz_part_ao set with(reorganize, convert_quicklz_to_zstd);
execute check_reloptions('t_convertquicklz_part_ao');
execute check_pg_appendonly('t_convertquicklz_part_ao');
execute check_reloptions('t_convertquicklz_part_ao_1_prt_1');
execute check_pg_appendonly('t_convertquicklz_part_ao_1_prt_1');
execute check_reloptions('t_convertquicklz_part_ao_1_prt_non_quicklz');
execute check_pg_appendonly('t_convertquicklz_part_ao_1_prt_non_quicklz');
-- just check one other child partition is enough.
execute check_reloptions('t_convertquicklz_part_ao_1_prt_2');
execute check_pg_appendonly('t_convertquicklz_part_ao_1_prt_2');
select * from t_convertquicklz_part_ao except select * from t_convertquicklz_heap;

-- CO table
alter table t_convertquicklz_part_co set with(reorganize, convert_quicklz_to_zstd);
execute check_reloptions('t_convertquicklz_part_co');
execute check_pg_appendonly('t_convertquicklz_part_co');
execute check_pg_attribute_encoding('t_convertquicklz_part_co');
execute check_reloptions('t_convertquicklz_part_co_1_prt_1');
execute check_pg_appendonly('t_convertquicklz_part_co_1_prt_1');
execute check_pg_attribute_encoding('t_convertquicklz_part_co_1_prt_1');
execute check_reloptions('t_convertquicklz_part_co_1_prt_non_quicklz');
execute check_pg_appendonly('t_convertquicklz_part_co_1_prt_non_quicklz');
execute check_pg_attribute_encoding('t_convertquicklz_part_co_1_prt_non_quicklz');
-- just check one other child partition is enough.
execute check_reloptions('t_convertquicklz_part_co_1_prt_2');
execute check_pg_appendonly('t_convertquicklz_part_co_1_prt_2');
execute check_pg_attribute_encoding('t_convertquicklz_part_co_1_prt_2');
select * from t_convertquicklz_part_co except select * from t_convertquicklz_heap;

-- Case 2: root partition does NOT has quicklz reloption, but some child has.
-- In this case, altering the root will fix the child.
create table t_convertquicklz_part_ao2(a int, b int, c text)
  with(appendonly=true)
  partition by range(b) (start(1) end(900) every(100));
alter table t_convertquicklz_part_ao2
  add partition is_quicklz start(900) end(1001)
    with (appendonly=true, compresstype=quicklz);
create table t_convertquicklz_part_co2(a int, b int, c text)
  with(appendonly=true, orientation=column)
  partition by range(b) (start(1) end(900) every(100));
alter table t_convertquicklz_part_co2
  add partition is_quicklz start(900) end(1001)
    with (appendonly=true, orientation=column, compresstype=quicklz);

-- AO table
alter table t_convertquicklz_part_ao2 set with(reorganize, convert_quicklz_to_zstd);
execute check_reloptions('t_convertquicklz_part_ao2');
execute check_pg_appendonly('t_convertquicklz_part_ao2');
execute check_reloptions('t_convertquicklz_part_ao2_1_prt_1');
execute check_pg_appendonly('t_convertquicklz_part_ao2_1_prt_1');
execute check_reloptions('t_convertquicklz_part_ao2_1_prt_is_quicklz');
execute check_pg_appendonly('t_convertquicklz_part_ao2_1_prt_is_quicklz');
-- just check one other child partition is enough.
execute check_reloptions('t_convertquicklz_part_ao2_1_prt_2');
execute check_pg_appendonly('t_convertquicklz_part_ao2_1_prt_2');
select * from t_convertquicklz_part_ao2 except select * from t_convertquicklz_heap;

-- CO table
alter table t_convertquicklz_part_co2 set with(reorganize, convert_quicklz_to_zstd);
execute check_reloptions('t_convertquicklz_part_co2');
execute check_pg_appendonly('t_convertquicklz_part_co2');
execute check_pg_attribute_encoding('t_convertquicklz_part_co2');
execute check_reloptions('t_convertquicklz_part_co2_1_prt_1');
execute check_pg_appendonly('t_convertquicklz_part_co2_1_prt_1');
execute check_pg_attribute_encoding('t_convertquicklz_part_co2_1_prt_1');
execute check_reloptions('t_convertquicklz_part_co2_1_prt_is_quicklz');
execute check_pg_appendonly('t_convertquicklz_part_co2_1_prt_is_quicklz');
execute check_pg_attribute_encoding('t_convertquicklz_part_co2_1_prt_is_quicklz');
-- just check one other child partition is enough.
execute check_reloptions('t_convertquicklz_part_co2_1_prt_2');
execute check_pg_appendonly('t_convertquicklz_part_co2_1_prt_2');
execute check_pg_attribute_encoding('t_convertquicklz_part_co2_1_prt_2');
select * from t_convertquicklz_part_co2 except select * from t_convertquicklz_heap;
