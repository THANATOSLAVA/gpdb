-- Tests for distributed log in hot standby

-------------------------------------------------------------------------------
-- Once a hot standby server is promoted, it will try
-- to advance its oldestXmin value like the primary server. And similar
-- to the primary, it should tolerate no distributed log files being
-- present on disk (see comments in DistributedLog_InitOldestXmin).
-- Previously, the hot standby had wrongfully initialized its oldestXmin to 3. This
-- is unexpected to DistributedLog_InitOldestXmin and there is no guaranttee
-- that the distributed log file for xid 3 still exists. When the file does not
-- exist, the standby could throw ERROR. This test checks that it won't happen.
--
-- NB1: this test is meaningful only if the standby would actually read physical
-- distributed log file for xid 3, which is "pg_distributedlog/0000". But
-- during the standby startup, the standby would try to read the distributed
-- log page for "nextXid". The "SimpleLru" framework makes sure that we don't
-- ERROR out for missing page during crash recovery (see SlruPhysicalReadPage).
-- Instead, SimpleLru initializes that page to 0. So, if the page for "nextXid"
-- happens to be the same the page for xid 3, then the standby would have the
-- page zero-initialized. As a result, the standby won't try to read physical
-- dlog file for xid 3. Therefore, we need to bump "nextXid" to at least 4096,
-- which is the first xid on the second page in file "0000". We already did that
-- in "hot_standby/setup" test.

-- NB2: The hot standby server won't fail with the dlog error unless it is
-- promoted. This is because the snapshot mode is never set to 'DISTRIBUTED'
-- (it is always LOCAL instead) and hence DistributedLog_AdvanceOldestXmin never
-- gets called while in recovery(read hot standby). But it does get called once
-- the hot standby server is promoted
-------------------------------------------------------------------------------

include: helpers/server_helpers.sql;

-- function to remove all pg_distributedlog files of a segment
CREATE OR REPLACE FUNCTION remove_distributedlog_files(dbid int)
RETURNS void AS $$
  import os
  content = bytearray()
  query = "select (select datadir from gp_segment_configuration where dbid = " + str(dbid) + ") || '/pg_distributedlog/' as path"
  rv = plpy.execute(query)
  abs_path = rv[0]['path']
  if not os.path.isdir(abs_path):
    return {
      'status': 'error',
      'message': 'Path {abs_path} is not a valid directory'
    }

  for filename in os.listdir(abs_path):
    file_path = os.path.join(abs_path, filename)
    if os.path.isfile(file_path):
      try:
        os.remove(file_path)
      except Exception as e:
        plpy.warning('Could not remove file {file_path}: {str(e)}')
  return
$$ LANGUAGE plpythonu;

create table hs_dlog_t1(a int);
-- kill the current session as we need do a normal shutdown.
select pg_terminate_backend(pid) from pg_stat_activity where query like 'select pg_terminate_backend(pid) from pg_stat_activity%';

-------------------------------------------------------------------------------
-- Test that a hot standby getting promoted won't cause any problems given that
-- the distributed log files were deleted from the primary pre promotion
-------------------------------------------------------------------------------
--
-- Case 1: standby starts from a shutdown checkpoint
--
!\retcode gpstop -ar;

-- remove all distributed log files for mirror 0
1: select remove_distributedlog_files(dbid) from gp_segment_configuration where role = 'm' and content = 0;

-- crashing the same mirror, so that it is restarted.
1: select gp_inject_fault('exec_mpp_query_start', 'panic',dbid) from gp_segment_configuration where content=0 and role='m';
-1S: set gp_hot_standby_snapshot_mode = 'inconsistent';
-1S: select count(*) from hs_dlog_t1;

-1S: select count(*) from hs_dlog_t1;

1: insert into hs_dlog_t1 select * from generate_series(1, 10);
-1S: select count(*) from hs_dlog_t1;

1: select gp_inject_fault('exec_mpp_query_start', 'reset',dbid) from gp_segment_configuration where content=0 and role='m';

--
-- Case 2: standby starts from an online checkpoint
--
1: checkpoint;

-- there should still be no dlog files, but let's remove anyway to make
-- sure we have a valid test. 
1: select remove_distributedlog_files(dbid) from gp_segment_configuration where role = 'm' and content = 0;

-- crashing the same mirror, so that it is restarted.
1: select gp_inject_fault('exec_mpp_query_start', 'panic',dbid) from gp_segment_configuration where content=0 and role='m';
-1S: set gp_hot_standby_snapshot_mode = 'inconsistent';
-1S: select count(*) from hs_dlog_t1;

-- query should work
-1S: select count(*) from hs_dlog_t1;

1: insert into hs_dlog_t1 select * from generate_series(1, 10);
-1S: select count(*) from hs_dlog_t1;

1: select gp_inject_fault('exec_mpp_query_start', 'reset',dbid) from gp_segment_configuration where content=0 and role='m';

-- re-create distributed log file so that future tests won't be affected in any way.
-1S: checkpoint;

1q:
-1Sq:

-- Now promote the standby to ensure that the missing dlog files don't cause any issues
1: select pg_ctl(datadir, 'stop', 'immediate') from gp_segment_configuration where content=1 and role = 'p';
1: select gp_request_fts_probe_scan();
-- We need to wait until the mirror is promoted properly i.e. it is completely
-- out of recovery. Running fts probe may not be enough
1: select wait_for_standby_promote(datadir) from gp_segment_configuration where content = 1 and role = 'p';
1: select dbid, content, role, preferred_role, mode, status from gp_segment_configuration where content = 1;
1q:

-- Now run a query on the promoted standby. This used to fail with below error:
--   ERROR: could not access status of transaction 3
--   DETAIL:  Could not open file "pg_distributedlog/0000": No such file or directory.
-- because we wrongfully initialized oldestXmin to 3, which requires all dlog files
-- between 0000 and the one that contains latestCompletedXid to be present.
1: select count(*) from hs_dlog_t1;
1q:

-- bring the downed mirror up
!\retcode gprecoverseg -aF;
1: select wait_until_all_segments_synchronized();

-- mirror is up
1: select dbid, content, role, preferred_role, mode, status from gp_segment_configuration where content = 1;

-- query should succeed on the primary as well as the standby
1: select count(*) from hs_dlog_t1;
-1S: select count(*) from hs_dlog_t1;

-- re-balance, bring the segments to their preferred roles
!\retcode gprecoverseg -ar;
1: select wait_until_all_segments_synchronized();
-1S: select dbid, content, role, preferred_role, mode, status from gp_segment_configuration where content = 1;
1q:
-1Sq:

-------------------------------------------------------------------------------
-- Test that the primary truncating distributed log files won't cause a problem
-- on standby post promotion. 
-------------------------------------------------------------------------------

-- have to disable hot standby for now, because the hot standby would track the
-- missing xids (i.e. the ones being bumped w/o a commit record) as "running".
-- Too many such xids would make the hot standby error out with "too many KnownAssignedXids".
!\retcode gpconfig -c hot_standby -v off --skipvalidation;
!\retcode gpstop -ar;
-- Bump enough xids to create a new distributed log file on primary (one file
-- contains SLRU_PAGES_PER_SEGMENT * ENTRIES_PER_PAGE = 131072 xids).
1: select test_consume_xids(200000) from gp_dist_random('gp_id');
-- test_consume_xids just bumps the next xid to consume, so we have to commit
-- something to make the bump effective.
1: create temp table tt(a int);
1q:

-- re-enable hot_standby
!\retcode gpconfig -c hot_standby -v on --skipvalidation;
!\retcode gpstop -ar;

-- The next query on primary will advance oldestXmin to a much larger xid which
-- we bumped above. As part of that process, it will truncate the old distributed
-- log files that are no longer useful, which includes generating a DISTRIBUTEDLOG_TRUNCATE
-- WAL record. Since we are running with synchronous_commit=remote_apply, the
-- standby would have replayed the WAL and truncated the same logs by the end
-- of this query.
1: select count(*) from hs_dlog_t1;

-- Standby query should run just fine
-1S: select count(*) from hs_dlog_t1;
1q:
-1Sq:

-- Now promote the standby to ensure that the missing dlog files don't cause any issues
1: select pg_ctl(datadir, 'stop', 'immediate') from gp_segment_configuration where content=1 and role = 'p';
1: select gp_request_fts_probe_scan();
-- We need to wait until the mirror is promoted properly i.e. it is completely
-- out of recovery. Running fts probe may not be enough
1: select wait_for_standby_promote(datadir) from gp_segment_configuration where content = 1 and role = 'p';
1: select dbid, content, role, preferred_role, mode, status from gp_segment_configuration where content = 1;
1q:

-- Without the dlog truncate hot stanbdy code changes, this query could fail
-- with a similar error as before(txid would be much higher this time)
--   ERROR: could not access status of transaction 5111808
--   DETAIL:  Could not open file "pg_distributedlog/0027": No such file or directory.
1: select count(*) from hs_dlog_t1;
1q:

-- bring the downed mirror up
!\retcode gprecoverseg -aF;
1: select wait_until_all_segments_synchronized();

-- mirror is up
1: select dbid, content, role, preferred_role, mode, status from gp_segment_configuration where content = 1;

-- query should succeed on the primary as well as the standby
1: select count(*) from hs_dlog_t1;
-1S: select count(*) from hs_dlog_t1;

-- re-balance, bring the segments to their preferred roles
!\retcode gprecoverseg -ar;
1: select wait_until_all_segments_synchronized();
-1S: select dbid, content, role, preferred_role, mode, status from gp_segment_configuration where content = 1;
