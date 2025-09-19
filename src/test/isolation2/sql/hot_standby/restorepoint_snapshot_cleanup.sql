-- Tests for UDF function that cleans up restore point based snapshots
include: helpers/server_helpers.sql;
create extension if not exists gp_pitr;

!\retcode gpconfig -c gp_hot_standby_snapshot_mode -v restorepoint;
!\retcode gpconfig -c default_transaction_isolation -v "'repeatable read'";
!\retcode gpstop -u;

-- Expected to error out when run on a non-hot standby
select gp_cleanup_unused_rp_snapshots();

--------------------------------------------
-- Test with snapshot mode as restorepoint
--------------------------------------------
create table rp_snap_cleanup(a int, b text);

-- Insert some data and create restore points while changing the transaction IDs.
-- This is done to ensure every restorepoint in hash table has different
-- transaction Id and only one restorepoint's xmin is inuse, which is rp4 here.
insert into rp_snap_cleanup select i, 'before_rp1' from generate_series(1,5) i;
select gp_create_restore_point_and_wait('rp1', ARRAY[-1,0,1,2]);

insert into rp_snap_cleanup select i, 'before_rp2' from generate_series(1,5) i;

-- function txid_current() returns transactionID of current transaction
-- and starts an implicit transaction for the command. This is done before
-- creating restorepoint to ensure every restorepoint has a different xmin
-- start_ignore
select txid_current();
-- end_ignore
select gp_create_restore_point_and_wait('rp2', ARRAY[-1,0,1,2]);

insert into rp_snap_cleanup select i, 'before_rp3' from generate_series(1,5) i;
-- start_ignore
select txid_current();
-- end_ignore
select gp_create_restore_point_and_wait('rp3', ARRAY[-1,0,1,2]);

insert into rp_snap_cleanup select i, 'before_rp4' from generate_series(1,5) i;
-- start_ignore
select txid_current();
-- end_ignore
select gp_create_restore_point_and_wait('rp4', ARRAY[-1,0,1,2]);

-- Set the RP to use at system-level
!\retcode gpconfig -c gp_hot_standby_snapshot_restore_point_name -v rp3;
!\retcode gpstop -u;

-- standby sees expected result
-1S: select * from rp_snap_cleanup;

-- Run the UDF function to clear snapshots.
-- Should delete snapshots only for rp1 and rp2. Snapshot for rp4 and rp3
-- should not be deleted as rp4 is inuse and rp3 is set by
-- GUC gp_hot_standby_snapshot_restore_point_name
-1S: select gp_cleanup_unused_rp_snapshots();

-1S: select gp_segment_id, pg_ls_dir('pg_snapshots') from gp_dist_random('gp_id');
-1S: select pg_ls_dir('pg_snapshots');

--------------------------------------------
-- Test with large number of restore points
--------------------------------------------
-- start_ignore
select txid_current();
-- end_ignore
-- create 20 restore points (63 chars each) to exceed the initial
-- 1024-bytes buffer used for storing inuse restore point names
select create_multiple_restore_points(20, 63);
-1S: select wait_for_snapshot_creation(
		'gp_snapshot_for_restorepoint_ttttttttttttttttttttttttttttttttttttttttttttttttttttttttttttttt');

!\retcode gpconfig -c gp_hot_standby_snapshot_restore_point_name -v rp4;
!\retcode gpstop -u;

-- only restore-point 'rp3' should get deleted as rest all are inuse
-1S: select gp_cleanup_unused_rp_snapshots();
-1S: select pg_ls_dir('pg_snapshots');

--------------------------------------------
-- Test with snapshot mode as inconsistent
--------------------------------------------
!\retcode gpconfig -c gp_hot_standby_snapshot_mode -v inconsistent;
!\retcode gpstop -u;

-- insert data and create couple of restore points
insert into rp_snap_cleanup select i, 'before_rp5' from generate_series(1,5) i;
select sum(1) from gp_create_restore_point('rp5');
insert into rp_snap_cleanup select i, 'before_rp6' from generate_series(1,5) i;
select sum(1) from gp_create_restore_point('rp6');

-- start_ignore
select txid_current();
-- end_ignore

-- set the RP to use at system-level
!\retcode gpconfig -c gp_hot_standby_snapshot_restore_point_name -v rp6;
!\retcode gpstop -u;

-- standby sees expected result
-1S: select * from rp_snap_cleanup;

-- As snapshot mode is inconsistent, so snapshots for rp5 and rp6 would not be created.
-- run the UDF function to clear snapshots, should delete snapshots for rp3 and rp4
-1S: select gp_cleanup_unused_rp_snapshots();

-- it should have cleared all snapshots, namely rp3 and rp4's snapshot
-1S: select gp_segment_id, pg_ls_dir('pg_snapshots') from gp_dist_random('gp_id');
-1S: select pg_ls_dir('pg_snapshots');

!\retcode gpconfig -r default_transaction_isolation;
!\retcode gpstop -u;
