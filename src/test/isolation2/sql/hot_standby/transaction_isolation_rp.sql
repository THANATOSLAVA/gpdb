-- Tests for restore point (RP) based transaction isolation for hot standby
include: helpers/server_helpers.sql;
create extension if not exists gp_pitr;

!\retcode gpconfig -c gp_hot_standby_snapshot_mode -v restorepoint;
!\retcode gpconfig -c default_transaction_isolation -v "'repeatable read'";
-- we will smoke testing the related logging under Debug_print_snapshot_dtm too
!\retcode gpconfig -c debug_print_snapshot_dtm -v true --skipvalidation;
-- turn off autostats since it causes unexpected conflicts on the standby by
-- creating update/delete like xlog records for pg_statistic which are then
-- "cleaned" using the clean record. This clean record causes the conflict
!\retcode gpconfig -c gp_autostats_mode -v none;
!\retcode gpstop -u;

----------------------------------------------------------------
-- Basic transaction isolation test
----------------------------------------------------------------

1: create table hs_rp_basic(a int, b text);

-- in-progress transaction won't be visible
2: begin;
2: insert into hs_rp_basic select i,'in_progress' from generate_series(1,5) i;
-- transactions completed before the RP: all would be visible on standby, including 1PC and 2PC
1: insert into hs_rp_basic select i,'complete_before_rp1_2pc' from generate_series(1,5) i;
1: insert into hs_rp_basic values(1, 'complete_before_rp1_1pc');

-- take the RP, ignore return value which includes LSN
1: select gp_create_restore_point_and_wait('rp1', ARRAY[-1,0,1,2]);
-- set the RP to use at system-level, this is what would typically be done in real life (e.g. in GPDR)
!\retcode gpconfig -c gp_hot_standby_snapshot_restore_point_name -v rp1;
!\retcode gpstop -u;

-- transactions after the RP: won't be visible on standby
1: insert into hs_rp_basic select i,'complete_after_rp1_2pc' from generate_series(1,5) i;
1: insert into hs_rp_basic values(1, 'complete_after_rp1_1pc');

-- standby sees expected result
-1S: select * from hs_rp_basic order by 1,2;

-- more completed transactions, including completing the in-progress one
1: insert into hs_rp_basic select i,'complete_after_rp1' from generate_series(1,5) i;
2: update hs_rp_basic set b = 'in_progress_at_rp1_complete_after_rp1' where b = 'in_progress';
2: end;
-- still won't be seen on the standby
-1S: select * from hs_rp_basic order by 1,2;

-- a new RP is created
1: select gp_create_restore_point_and_wait('rp2', ARRAY[-1,0,1,2]);
1: insert into hs_rp_basic select i,'complete_after_rp2_2pc' from generate_series(1,5) i;
1: insert into hs_rp_basic select i,'complete_after_rp2_1pc' from generate_series(1,5) i;

-- the standby uses it, and sees all that completed before 'rp2';
-- also testing that we can set the GUC over the session.
-1S: set gp_hot_standby_snapshot_restore_point_name = 'rp2';
-1S: select * from hs_rp_basic order by 1,2;

-- using an earlier RP, and sees result according to that
-1S: set gp_hot_standby_snapshot_restore_point_name = 'rp1';
-1S: select * from hs_rp_basic order by 1,2;

-- smoke test to verify functions that do not need snapshot
-- with snapshot mode as restorepoint
-1S: show gp_hot_standby_snapshot_mode;
-1S: select gp_dist_wait_status();

-- session snapshot mode 'inconsistent' should work with multi-slice
-- planned queries (represented here with a motion join and a cursor)
1: create table hs_rp_multi_slice1(a int, b int);
1: create table hs_rp_multi_slice2(a int, b int);
1: insert into hs_rp_multi_slice1 select i, i+1 from generate_series(1,5)i;
1: insert into hs_rp_multi_slice2 select i, i+2 from generate_series(1,5)i;
-1S: set gp_hot_standby_snapshot_mode = 'inconsistent';
-1S: select s1.a, s1.b, s2.a from hs_rp_multi_slice1 s1, hs_rp_multi_slice2 s2 where s1.a = s2.b order by 1,2,3;
-1S: begin;
-1S: declare hs_curs1 cursor for select * from hs_rp_basic order by 1,2;
-1S: fetch all from hs_curs1;
-1S: close hs_curs1;
-1S: end;
-1S: set gp_hot_standby_snapshot_mode = 'restorepoint';

----------------------------------------------------------------
-- Coverage for incorrect transaction isolation level
----------------------------------------------------------------

!\retcode gpconfig -c default_transaction_isolation -v "'read committed'";
!\retcode gpstop -u;

-- error out
-1S: select * from hs_rp_basic order by 1,2;

!\retcode gpconfig -c default_transaction_isolation -v "'repeatable read'";
!\retcode gpstop -u;

----------------------------------------------------------------
-- Coverage for incorrect usage of the gp_hot_standby_snapshot_restore_point_name GUC
----------------------------------------------------------------

-- no RP name is given, should error out.
!\retcode gpconfig -r gp_hot_standby_snapshot_restore_point_name;
!\retcode gpstop -u;
-1S: reset gp_hot_standby_snapshot_restore_point_name;
-1S: select * from hs_rp_basic order by 1,2;

-- standby uses an invalid RP name, should complain
-1S: set gp_hot_standby_snapshot_restore_point_name = 'rp-non-exist';
-1S: select * from hs_rp_basic order by 1,2;

-- primary creates a same-name RP, standby won't create snapshot for it,
-- and still use the old snapshot
1: select gp_create_restore_point_and_wait('rp1', '{}'::int[]);
-1S: set gp_hot_standby_snapshot_restore_point_name = 'rp1';
-1S: select * from hs_rp_basic order by 1,2;

----------------------------------------------------------------
-- Coverage for gp_max_restore_point_snapshots
----------------------------------------------------------------

1q:
2q:
-1Sq:

-- set the GUC to 1
!\retcode gpconfig -c gp_max_restore_point_snapshots -v 1;
!\retcode gpstop -ar -M fast;

-- primary creates more RP, but standby won't create snapshot for it
1: select gp_create_restore_point_and_wait('rp-good', ARRAY[-1,0,1,2]);
1: select gp_create_restore_point_and_wait('rp-bad', '{}'::int[]);

-1S: set gp_hot_standby_snapshot_restore_point_name = 'rp-good';
-1S: select * from hs_rp_basic order by 1,2;

-1S: set gp_hot_standby_snapshot_restore_point_name = 'rp-bad';
-1S: select * from hs_rp_basic order by 1,2;

1q:
-1Sq:

!\retcode gpconfig -r gp_max_restore_point_snapshots;
!\retcode gpstop -ar;

----------------------------------------------------------------
-- Tests that simulates out-of-sync WAL replays on standby coordinator and segments
----------------------------------------------------------------
-- syncrep needs to be turned off for these tests
1: set synchronous_commit = off;

1: select gp_create_restore_point_and_wait('rp3', ARRAY[-1,0,1,2]);
!\retcode gpconfig -c gp_hot_standby_snapshot_restore_point_name -v rp3;
!\retcode gpstop -u;

--
-- Case 1: standby coordinator WAL replay is delayed
--
-1S: select pg_xlog_replay_pause();
1: select gp_create_restore_point_and_wait('rp-qe-only', ARRAY[0,1,2]);

-- This RP is only replayed on (some) QEs so far, so the query will fail.
-1S: set gp_hot_standby_snapshot_restore_point_name = 'rp-qe-only';
-1S: select * from hs_rp_basic order by 1,2;
-- And if we use 'rp3', it should work.
-1S: set gp_hot_standby_snapshot_restore_point_name = 'rp3';
-1S: select * from hs_rp_basic order by 1,2;

-- resume replay on QD
-1S: select pg_xlog_replay_resume();

--
-- Case 2: standby segment WAL replay is delayed
--
-1S: select pg_xlog_replay_pause() from gp_dist_random('gp_id');
1: select gp_create_restore_point_and_wait('rp-qd-only', ARRAY[-1]);

-- This RP is only replayed on QD so far, so the query will fail.
-1S: set gp_hot_standby_snapshot_restore_point_name = 'rp-qd-only';
-1S: select * from hs_rp_basic order by 1,2;
-- And if we use 'rp3', it should work.
-1S: set gp_hot_standby_snapshot_restore_point_name = 'rp3';
-1S: select * from hs_rp_basic order by 1,2;

--resume
-1S: select pg_xlog_replay_resume() from gp_dist_random('gp_id');

-- reset for the rest of tests
1: reset synchronous_commit;

----------------------------------------------------------------
-- Crash recovery test
----------------------------------------------------------------

1: create table hs_rp_crash(a int, b text);

--
-- Case 1: standby coordinator/segment restart, and replay from a checkpoint 
-- that's behind the RP which they are going to use.
--

-- completed tx before RP, will be seen
1: insert into hs_rp_crash select i,'complete_before_rp' from generate_series(1,5)i;
-- in-progress tx on RP, won't be seen
2: begin;
2: insert into hs_rp_crash select i,'in_progress_at_rp' from generate_series(1,5)i;

-- create RP, and set it at system-level (so we won't clean the snapshot up during restart)
1: select gp_create_restore_point_and_wait('rptest_crash1', ARRAY[-1,0,1,2]);
!\retcode gpconfig -c gp_hot_standby_snapshot_restore_point_name -v rptest_crash1;
!\retcode gpstop -u;

-- completed tx after RP, won't be seen
1: insert into hs_rp_crash select i,'complete_after_rp' from generate_series(1,5)i;

2: end;

-- make sure that after restart, standby replays from a point *after* the RP
1: checkpoint;

-- standby coordinator restarts
1: SELECT pg_ctl(datadir, 'restart', 'immediate') FROM gp_segment_configuration WHERE role='m' AND content = -1;
-1Sq:

-- sees expected result corresponding to the RP
-1S: select * from hs_rp_crash order by 1,2;

-- standby segment restarts, and still can use previous RP too

-- seg0 restarts
1: SELECT pg_ctl(datadir, 'restart', 'immediate') FROM gp_segment_configuration WHERE role='m' AND content = 0;
-1Sq:

-- sees expected result corresponding to the RP
-1S: select * from hs_rp_crash order by 1,2;

--
-- Case 2: standby coordinator/segment restart, and replay from a checkpoint 
-- that's behind the RP which they are going to use.
-- The effect should be the same as Case 1.
--

1: truncate hs_rp_crash;

-- completed tx before RP, will be seen
1: insert into hs_rp_crash select i,'complete_before_rp' from generate_series(1,5)i;
-- in-progress tx on RP, won't be seen
2: begin;
2: insert into hs_rp_crash select i,'in_progress_at_rp' from generate_series(1,5)i;

-- make sure that after restart, standby replays from a point *before* the RP
1: checkpoint;

-- create RP, and set it at system-level (so we won't clean the snapshot up during restart)
1: select gp_create_restore_point_and_wait('rptest_crash2', ARRAY[-1,0,1,2]);
!\retcode gpconfig -c gp_hot_standby_snapshot_restore_point_name -v rptest_crash2;
!\retcode gpstop -u;

-- completed tx after RP, won't be seen
1: insert into hs_rp_crash select i,'complete_after_rp' from generate_series(1,5)i;

2: end;
2q:

-- standby coordinator restarts
1: SELECT pg_ctl(datadir, 'restart', 'immediate') FROM gp_segment_configuration WHERE role='m' AND content = -1;
-1Sq:

-- sees expected result corresponding to the RP
-1S: select * from hs_rp_crash order by 1,2;

-- standby segment restarts, and still can use previous RP too

-- seg0 restarts
1: SELECT pg_ctl(datadir, 'restart', 'immediate') FROM gp_segment_configuration WHERE role='m' AND content = 0;
-1Sq:

-- sees expected result corresponding to the RP
-1S: select * from hs_rp_crash order by 1,2;

----------------------------------------------------------------
-- Snapshot conflict test
----------------------------------------------------------------

1: create table hs_rp_conflict(a int);

-- The primary inserts some rows, creates an RP, then deletes & vacuums all the rows.
-- The standby query, using that RP, will conflict and be cancelled.
1: insert into hs_rp_conflict select * from generate_series(1,10);
1: select gp_create_restore_point_and_wait('rp_conflict1', ARRAY[-1,0,1,2]);
!\retcode gpconfig -c gp_hot_standby_snapshot_restore_point_name -v rp_conflict1;
!\retcode gpstop -u;
1: delete from hs_rp_conflict;
1: vacuum hs_rp_conflict;

-- The RP is invalidated and the snapshot deleted, the query will fail
-1S: select count(*) from hs_rp_conflict;
-1Sq:

-- Test that an ongoing standby transaction will see the conflict and error out
1: insert into hs_rp_conflict select * from generate_series(1,100);
1: select gp_create_restore_point_and_wait('rp_conflict2', ARRAY[-1,0,1,2]);
1: checkpoint;
-1S: set gp_hot_standby_snapshot_restore_point_name = 'rp_conflict2';
-1S: begin;
-1S: select count(*) from hs_rp_conflict;
1: delete from hs_rp_conflict where a > 90;
1: vacuum hs_rp_conflict;
1: checkpoint;
-- should error out
-1S: select count(*) from hs_rp_conflict;
-1S: end;
-1Sq:

-- Same as the previous case, but let the ongoing standby transaction use a
-- cached snapshot.
1: select gp_create_restore_point_and_wait('rp_conflict3', ARRAY[-1,0,1,2]);
-1S: set gp_hot_standby_snapshot_restore_point_name = 'rp_conflict3';
-1S: select count(*) from hs_rp_conflict;
-- this will use a cached snapshot
-1S: begin;
-1S: select count(*) from hs_rp_conflict;
1: delete from hs_rp_conflict where a > 80;
1: vacuum hs_rp_conflict;
1: checkpoint;
-- should error out
-1S: select count(*) from hs_rp_conflict;
-1S: end;

1q:
-1Sq:

-- Because the VACUUM invalidates the latest RP, it effectively also invalidated all
-- RPs prior to that. So segments shouldn't have any snapshots left on disk.
-- In order to run the pg_ls_dir, first set the snapshot mode to inconsistent (since all RPs/snapshots are gone).
!\retcode gpconfig -c gp_hot_standby_snapshot_mode -v inconsistent;
!\retcode gpstop -u;
-1S: select gp_segment_id, pg_ls_dir('pg_snapshots') from gp_dist_random('gp_id') order by 1;
-- On the coordinator, the result could vary depending on whether the table pruning
-- takes place in some unrelated queries. When it happens, some of the updated tuples
-- in the pg_stat_last_operation table (due to VACUUM) could be cleaned up, producing
-- CLEANUP wal record which might conflict with some rp snapshots. The only rp snapshot
-- that for sure won't conflict is the newest one. To make test stable, just verify
-- that the last snapshot still exists.
-1S: select * from pg_ls_dir('pg_snapshots') where pg_ls_dir = 'gp_snapshot_for_restorepoint_rp_conflict3';
-1Sq:
-- restart it should clean up all snapshots on coordinator.
!\retcode gpstop -ar;
-1S: select pg_ls_dir('pg_snapshots');
-1Sq:

----------------------------------------------------------------
-- gp_enable_gpperfmon on hot standby
----------------------------------------------------------------
!\retcode gpconfig -c gp_hot_standby_snapshot_mode -v restorepoint;
!\retcode gpconfig -c gp_enable_gpperfmon -v on;
!\retcode gpstop -ar;

1: create table hs_rp_gpperfmon(i int);
1: insert into hs_rp_gpperfmon select * from generate_series(1,5);
1: select gp_create_restore_point_and_wait('rp_gpperfmon', ARRAY[-1,0,1,2]);
-1S: show gp_enable_gpperfmon;
-1S: set gp_hot_standby_snapshot_restore_point_name = 'rp_gpperfmon';
-- even though the guc is turned on, queries shouldn't error out
-1S: select * from hs_rp_gpperfmon order by 1;

1q:
-1Sq:
!\retcode gpconfig -r gp_enable_gpperfmon;
!\retcode gpconfig -c gp_hot_standby_snapshot_mode -v inconsistent;
!\retcode gpstop -ar;

-- smoke test to verify functions that do not need snapshot
-- with snapshot mode as inconsistent
-1S: show gp_hot_standby_snapshot_mode;
-1S: select gp_dist_wait_status();

----------------------------------------------------------------
-- Coverage for cached snapshot
----------------------------------------------------------------
!\retcode gpconfig -c gp_hot_standby_snapshot_mode -v restorepoint;
!\retcode gpstop -u;
1: create table hs_cached_snap(a int);
1: insert into hs_cached_snap select * from generate_series(1,10);
1: select gp_create_restore_point_and_wait('rp_cached', ARRAY[-1,0,1,2]);

-1S: set gp_hot_standby_snapshot_restore_point_name = 'rp_cached';
-- first query on HS will cache the snapshot for above set restore-point
-1S: select * from hs_cached_snap order by 1;
-1S: select pg_ls_dir('pg_snapshots');

-- Function to remove snapshot from standby cordinator
-- start_ignore
1: CREATE OR REPLACE FUNCTION remove_rp_snapshot(datadir text)
	RETURNS BOOL LANGUAGE plpythonu AS $$
	import subprocess
	command = "find {}/pg_snapshots/gp_snapshot_for_restorepoint_rp_cached \
				-exec rm -f {{}} \;".format(datadir)

	# Run the find command using subprocess.Popen()
	result = subprocess.Popen(command, shell=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
	rc = result.wait()
	if rc == 0:
		plpy.info("Snapshot file removed successfully.")
		return True
	else:
		_, stderr = result.communicate()
		plpy.error("Snapshot removal failed with error: %s" % stderr)
		return False
$$;
-- end_ignore

-- remove snapshot from standby cordinator to verify cached snapshot is used for
-- subsequent query
1: SELECT remove_rp_snapshot(datadir) FROM
		gp_segment_configuration WHERE content = -1 and role = 'm';
-- this should report zero snapshots
-1S: select pg_ls_dir('pg_snapshots');

-- second query will use the cached snapshot
-1S: select * from hs_cached_snap order by 1;
1q:
-1Sq:

!\retcode gpconfig -c gp_hot_standby_snapshot_mode -v inconsistent;
!\retcode gpconfig -r default_transaction_isolation;
!\retcode gpconfig -r debug_print_snapshot_dtm --skipvalidation;
-- we can't simply reset gp_autostats_mode since it's default value(none) gets
-- overwritten(on_no_stats) in the postgresql.conf sample file. So we explicitly
-- set it to on_no_stats
!\retcode gpconfig -c gp_autostats_mode -v on_no_stats;
-- restart to remove snapshots from all segments
!\retcode gpstop -ar;
