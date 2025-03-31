-- Tests for basic query dispatch on a hot standy.

CREATE EXTENSION gp_internal_tools;

-- hot standby must show on and the sync mode is remote_apply for the tests to make sense
-1S: show gp_hot_standby_snapshot_mode;
-1S: show hot_standby;
-1S: show synchronous_commit;

-- will be checking if QD/QE info looks good
-1S: select id, type, content, port from gp_backend_info();

----------------------------------------------------------------
-- Test: basic query dispatch
----------------------------------------------------------------
create table hs_t1(a int);
create table hs_t2(a int);

-- standby should see the results for 2pc immediately.
insert into hs_t1 select * from generate_series(1,10);
-1S: select * from hs_t1;
-- standby should see the results for 1pc immediately
insert into hs_t2 values(1);
-1S: select * from hs_t2;

-- we have three QEs launched on the mirror segments.
-- note that the first QE on a segment is still a "writer" because we
-- need it to manage locks, same as read-only queries on a primary QD.
-1S: select id, type, content, port from gp_backend_info();

-- should have parallel readers launched
-1S: select * from hs_t1 join (select * from hs_t2) hs_t2 on (hs_t1 = hs_t2);
-1S: select id, type, content, port from gp_backend_info();

-- now a singleton reader added too
-1S: select a from hs_t1 join pg_class on hs_t1.a = pg_class.oid;
-1S: select id, type, content, port from gp_backend_info();

-- un-committed result should not be seen by the standby
begin;
insert into hs_t1 select * from generate_series(11,20);

-- standby should only see 1...10
-1S: select * from hs_t1;

end;

-- standby should see 1...20 now
-1S: select * from hs_t1;

----------------------------------------------------------------
-- Test: other things that a hot standby can do.
--
-- More refer to regress test 'hs_standby_allowed'.
----------------------------------------------------------------
-- set/reset and show GUC
-1S: set optimizer = on;
-1S: show optimizer;
-1S: reset optimizer;
-- copy command
-1S: copy hs_t1 to '/tmp/hs_copyto.csv' csv null '';
-- query catalogs
-1S: select count(*) from pg_class where relname = 'hs_t1';
-1S: select dbid,content,role,preferred_role,mode,status from gp_segment_configuration where dbid = current_setting('gp_dbid')::integer;

-- Here are the things hot standby in PG can do but currently cannot in GPDB:
-- checkpoint is allowed on standby but a restart point is created instead
-1S: checkpoint;
-- SERIALIZABLE falls back to REPEATABLE READ, same as on primary
-1S: begin transaction isolation level serializable;
-1S: show transaction isolation level;
-1S: end;

----------------------------------------------------------------
-- Test: things that can't be done on a hot standby:
-- no DML, DDL or anything that generates WAL
--
-- More refer to regress test 'hs_standby_disallowed'.
----------------------------------------------------------------
-1S: insert into hs_t1 values(1);
-1S: delete from hs_t1;
-1S: update hs_t1 set a = 0;
-1S: create table hs_t2(a int);
-1S: create database hs_db;
-1S: vacuum hs_t1;

--
-- No hintbit WAL generation in SELECT.
--
create table hs_nohintbit(a int) distributed by (a);
insert into hs_nohintbit select generate_series (1, 10);
-- flush the data to disk
checkpoint;

-1S: set gp_disable_tuple_hints=off;
-- no WAL is being generated (otherwise an error would occur "cannot make new WAL entries during recovery")
-1S: SELECT count(*) FROM hs_nohintbit;

----------------------------------------------------------------
-- Test: Ensure that relcache init file invalidation messages
-- are generated and processed for:
--    * Coordinator and standby (on distributed commit).
--    * Primary and mirror (on commit prepared).
--    * Local commit (utility mode)
----------------------------------------------------------------
select gp_inject_fault('process_init_file_invalidation', 'skip', dbid)
    from gp_segment_configuration where role = 'm';
-- Cause a relcache init file invalidation on the coordinator and segments
create user hs_basic_user;
grant all on pg_authid to hs_basic_user;
-- Ensure that we received and processed the invalidation on all mirrors
select gp_wait_until_triggered_fault('process_init_file_invalidation', 1, dbid)
    from gp_segment_configuration where role = 'm';
select gp_inject_fault('process_init_file_invalidation', 'reset', dbid)
    from gp_segment_configuration where role = 'm';
revoke all on pg_authid from hs_basic_user;
drop user hs_basic_user;

select gp_inject_fault('process_init_file_invalidation', 'skip', dbid)
    from gp_segment_configuration where role = 'm' and content = -1;
-- Cause a relcache init file invalidation in utility mode
-1U: vacuum full pg_attribute;
-- Ensure that we received and processed the invalidation on the standby
select gp_wait_until_triggered_fault('process_init_file_invalidation', 1, dbid)
    from gp_segment_configuration where role = 'm' and content = -1;
select gp_inject_fault('process_init_file_invalidation', 'reset', dbid)
    from gp_segment_configuration where role = 'm' and content = -1;

----------------------------------------------------------------
-- Repeatable-read isolation
----------------------------------------------------------------
1: create table hs_rr(a int) with (appendonly=true);
1: insert into hs_rr select * from generate_series(1,10);

-1S: begin isolation level repeatable read;
-- should see 10
-1S: select count(*) from hs_rr;

-- do some more INSERT, DELETE and UPDATE
1: insert into hs_rr select * from generate_series(11,20);
1: delete from hs_rr where a <= 10;
1: update hs_rr set a = a + 100;

-- should still the initial rows {1...10}
-1S: select * from hs_rr;
-1S: end;

-- should see the results from the INSERT, DELETE and UPDATE
-1S: begin isolation level repeatable read;
-1S: select * from hs_rr;

-- standby won't see ongoing or aborted transactions either
1: begin;
1: insert into hs_rr select * from generate_series(1,10);
2: begin;
2: insert into hs_rr select * from generate_series(1,10);
2: abort;

-1S: select * from hs_rr;

1: end;
-1S: end;

----------------------------------------------------------------
-- Subtransactions
----------------------------------------------------------------
1: create table hs_subtrx(a int);

-- (1) read-committed
-1S: begin;
-1S: select count(*) from hs_subtrx;
-1S: savepoint s1;

1: insert into hs_subtrx select * from generate_series(1,10);

-1S: select count(*) from hs_subtrx;
-1S: savepoint s2;
-1S: select count(*) from hs_subtrx;
-1S: rollback to savepoint s1;
-1S: select count(*) from hs_subtrx;
-1S: end;

-- (2) repeatable-read
-1S: begin isolation level repeatable read;
-1S: select * from hs_subtrx;
-1S: savepoint s1;

1: insert into hs_subtrx select * from generate_series(11,20);
1: delete from hs_subtrx where a <= 10;
1: update hs_subtrx set a = a + 100;

-1S: select * from hs_subtrx;
-1S: savepoint s2;
-1S: select * from hs_subtrx;
-1S: rollback to savepoint s1;
-1S: select * from hs_subtrx;
-1S: end;
-1S: select * from hs_subtrx;
