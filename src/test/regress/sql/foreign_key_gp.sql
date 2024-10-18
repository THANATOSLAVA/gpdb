--
-- GPDB currently does not support foreign key constraints: table can be created
-- with the constraints, but they won't be enforced. Tables operations will ignore
-- the constraints. We should not see errors.
--
CREATE TABLE fk_ref(id int primary key);
CREATE TABLE fk_heap(id int references fk_ref);
CREATE TABLE fk_ao(id int references fk_ref) WITH (appendonly);
CREATE TABLE fk_co(id int references fk_ref) WITH (appendonly, orientation=column);
INSERT INTO fk_heap VALUES (1);
INSERT INTO fk_ao VALUES (1);
-- Note that for CO tables we still throw errors in 6X, unless we are going to
-- backport fix https://github.com/greenplum-db/gpdb/commit/5ccbf8e1403bd70947d1df1bde513fbb80a7ac33
-- No plan to backport it until customer complains...
INSERT INTO fk_co VALUES (1);

--
-- Test that coordinator and segments pick the same source index to use for FK.
-- This is not technically a problem, but just so gpcheckcat won't complain about
-- inconsistent index between coordinator and segments.
--
-- Create a reference table with both unique and PK index on the same column.
create table fk_ref2 (i int unique);
alter table fk_ref2 add primary key(i);
-- Create two tables that reference the above table.
-- If reference column is not specified, primary key index will be used.
-- If reference column is specifiied, any unique index with the smallest OID will be picked.
create table fk_consistent_index1 (i int references fk_ref2);
create table fk_consistent_index2 (i int references fk_ref2(i));
-- Coordinator and segments should pick the same index in both cases.
select -1 as gp_segment_id, conname,conrelid::regclass,confrelid::regclass,conindid::regclass
  from pg_constraint where conrelid = 'fk_consistent_index1'::regclass
union all
select gp_segment_id,conname,conrelid::regclass,confrelid::regclass,conindid::regclass
  from gp_dist_random('pg_constraint') where conrelid = 'fk_consistent_index1'::regclass;
select -1 as gp_segment_id, conname,conrelid::regclass,confrelid::regclass,conindid::regclass
  from pg_constraint where conrelid = 'fk_consistent_index2'::regclass
union all
select gp_segment_id,conname,conrelid::regclass,confrelid::regclass,conindid::regclass
  from gp_dist_random('pg_constraint') where conrelid = 'fk_consistent_index2'::regclass;
