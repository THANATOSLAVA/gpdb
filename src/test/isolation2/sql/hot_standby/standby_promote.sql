-- Tests for scenario during a hot standby server being promoted.
include: helpers/server_helpers.sql;
-- start_ignore
create extension if not exists gp_pitr;
-- end_ignore

----------------------------------------------------------------
-- Test that in RP snapshot mode, we cleanup all entries in RP snapshot hash (on QD)
-- and delete all exported snapshots (on both QD and QE).
----------------------------------------------------------------

-- config necessary for RP snapshot mode
!\retcode gpconfig -c gp_hot_standby_snapshot_mode -v restorepoint;
!\retcode gpconfig -c default_transaction_isolation -v "'repeatable read'";
!\retcode gpstop -u;

-- create a couple of restore points
select gp_create_restore_point_and_wait('standby_promote_rp1', ARRAY[-1,0,1,2]);
select gp_create_restore_point_and_wait('standby_promote_rp2', ARRAY[-1,0,1,2]);
select gp_create_restore_point_and_wait('standby_promote_rp3', ARRAY[-1,0,1,2]);

-- firstly, make sure that the RP is valid and there's exported snapshots
-1S: set gp_hot_standby_snapshot_restore_point_name = 'standby_promote_rp3';
-1S: select pg_ls_dir('pg_snapshots');

--
-- 1. On QD
--

-- Inject fault to check if we have run the hash table cleanup routine.
select gp_inject_fault_infinite('cleanup_restore_point_snapshot_hash', 'skip', dbid) from gp_segment_configuration where content = -1 and role = 'm';

-- promote the standby QD
select pg_ctl(datadir, 'promote') from gp_segment_configuration where content = -1 and role = 'm';
-- We need to wait here until promotion is past the point of deleting all the
-- snapshot files. Checking for the 'in production' state in pg_control should
-- be good enough
select wait_for_promotion(datadir) from gp_segment_configuration where content = -1 and role = 'm';

-- check if exported snapshot is cleaned up
-1S: select pg_ls_dir('pg_snapshots');

-- check if this has been hit
select gp_inject_fault('cleanup_restore_point_snapshot_hash', 'status', dbid) from gp_segment_configuration where content = -1 and role = 'm';
select gp_inject_fault('cleanup_restore_point_snapshot_hash', 'reset', dbid) from gp_segment_configuration where content = -1 and role = 'm';

-- Re-initialize the standby. This is the same method as test segwalrep/dtm_recovery_on_standby.
select pg_ctl(datadir, 'stop', 'immediate') from gp_segment_configuration where content = -1 and role = 'm';
-- start_ignore
create table expect_to_fail(a int);
-- end_ignore
create table standby_config as (select hostname, datadir, port, role from gp_segment_configuration where content = -1) distributed by (hostname);
select reinitialize_standby();
drop table standby_config;
select wait_until_standby_in_state('streaming');

--
-- 2. On QEs
--

-- firstly check the exported snapshots are still there
0M: select pg_ls_dir('pg_snapshots');
1M: select pg_ls_dir('pg_snapshots');
2M: select pg_ls_dir('pg_snapshots');
0Mq:
1Mq:
2Mq:

-- failover primaries which will promote mirrors
select gp_inject_fault_infinite('fts_handle_message', 'error', dbid) from gp_segment_configuration where content != -1 and role = 'p';
select gp_request_fts_probe_scan();
select content, role, preferred_role from gp_segment_configuration where content != -1;
0M: select pg_ls_dir('pg_snapshots');
1M: select pg_ls_dir('pg_snapshots');
2M: select pg_ls_dir('pg_snapshots');

-- restore the cluster
!\retcode gprecoverseg -aF;
select wait_until_all_segments_synchronized();
!\retcode gprecoverseg -ar;
select wait_until_all_segments_synchronized();

-- restore for other non-RP mode tests
!\retcode gpconfig -c gp_hot_standby_snapshot_mode -v inconsistent;
!\retcode gpconfig -r default_transaction_isolation;
!\retcode gpstop -u;
