-- helpers:
include: helpers/server_helpers.sql;

-- to make test deterministic and fast
!\retcode gpconfig -c gp_fts_mark_mirror_down_grace_period -v 0;
!\retcode gpconfig -c gp_fts_probe_retries -v 1;
-- Allow extra time for mirror promotion to complete recovery to avoid
-- gprecoverseg BEGIN failures due to gang creation failure as some primaries
-- are not up. Setting these increase the number of retries in gang creation in
-- case segment is in recovery. Approximately we want to wait 120 seconds.
!\retcode gpconfig -c gp_gang_creation_retry_count -v 127 --skipvalidation --masteronly;
!\retcode gpconfig -c gp_gang_creation_retry_timer -v 1000 --skipvalidation --masteronly;
!\retcode gpstop -u;

-- Get an entry into gp_conf_history for a segment
-- start_ignore
select pg_ctl((select datadir from gp_segment_configuration c
               where c.role='m' and c.content=0), 'stop');
select gp_request_fts_probe_scan();
select pg_ctl((select datadir from gp_segment_configuration c
               where c.role='p' and c.content=0), 'stop');
select gp_request_fts_probe_scan();
select pg_ctl_start(datadir, port, true) from gp_segment_configuration where role = 'p' and content = 0;
select gp_request_fts_probe_scan();
-- end_ignore

!\retcode gprecoverseg -a --no-progress;

-- loop while segments come in sync
1: SELECT wait_until_all_segments_synchronized();

!\retcode gprecoverseg -ar;

-- no segment down.
select count(*) from gp_segment_configuration where status = 'd';

select gp_request_fts_probe_scan();

-- note the last_timestamp in gp_configuration_history, we only need to check entries after this one
-1U: create table last_timestamp as select time from gp_configuration_history order by time desc limit 1;

-- stop primary in order to promote mirror for content 0
select pg_ctl((select datadir from gp_segment_configuration c
               where c.role='p' and c.content=0), 'stop');

-- primary is down, and mirror has now been promoted to primary. Verify
select wait_until_segment_status(0/*content*/, 'p'/*preferred_role*/, 'd'/*status*/);
-1U: select dbid, "desc" from gp_configuration_history where time > (select time from last_timestamp) order by time;

-- stop acting primary in order to trigger double fault for content 0
select pg_ctl((select datadir from gp_segment_configuration c
               where c.role='p' and c.content=0), 'stop');

-- trigger double fault on content 0 (FTS_PROBE_FAILED)
select wait_until_double_fault(0/*content*/, time) from last_timestamp;
-1U: select dbid, "desc" from gp_configuration_history where time > (select time from last_timestamp) order by time;

-- stop mirror for content 1
select pg_ctl((select datadir from gp_segment_configuration c
               where c.role='m' and c.content=1), 'stop');

select wait_until_segment_status(1/*content*/, 'm'/*preferred_role*/, 'd'/*status*/);
-1U: select dbid, "desc" from gp_configuration_history where time > (select time from last_timestamp) order by time;

-- stop primary in order to trigger double fault for content 1
select pg_ctl((select datadir from gp_segment_configuration c
               where c.role='p' and c.content=1), 'stop');

-- trigger double fault on content 1 (FTS_PROMOTE_FAILED)
select wait_until_double_fault(1/*content*/, time) from last_timestamp;
-1U: select dbid, "desc" from gp_configuration_history where time > (select time from last_timestamp) order by time;

select pg_ctl_start(datadir, port, true) from gp_segment_configuration where role = 'p' and content = 0;
select wait_until_out_of_double_fault(0/*content*/, time) from last_timestamp;
-1U: select dbid, "desc" from gp_configuration_history where time > (select time from last_timestamp) order by time;

select pg_ctl_start(datadir, port, true) from gp_segment_configuration where role = 'p' and content = 1;

select wait_until_out_of_double_fault(1/*content*/, time) from last_timestamp;
-1U: select dbid, "desc" from gp_configuration_history where time > (select time from last_timestamp) order by time;

-- recover the failed primary as new mirror
!\retcode gprecoverseg -a --no-progress;

-- loop while segments come in sync
2: SELECT wait_until_all_segments_synchronized();

!\retcode gprecoverseg -ar;

-- Test for when ftsprobe process is killed

-1U: drop table last_timestamp;

select gp_request_fts_probe_scan();

-- note the last_timestamp in gp_configuration_history, we only need to check entries after this one
-1U: create table last_timestamp as select time from gp_configuration_history order by time desc limit 1;

-- stop primary in order to promote mirror for content 0
select pg_ctl((select datadir from gp_segment_configuration c
               where c.role='p' and c.content=0), 'stop');

-- primary is down, and mirror has now been promoted to primary. Verify
select wait_until_segment_status(0/*content*/, 'p'/*preferred_role*/, 'd'/*status*/);
-1U: select dbid, "desc" from gp_configuration_history where time > (select time from last_timestamp) order by time;

-- stop acting primary in order to trigger double fault for content 0
select pg_ctl((select datadir from gp_segment_configuration c
               where c.role='p' and c.content=0), 'stop');

-- trigger double fault on content 0 (FTS_PROBE_FAILED)
select wait_until_double_fault(0/*content*/, time) from last_timestamp;
-1U: select dbid, "desc" from gp_configuration_history where time > (select time from last_timestamp) order by time;

-- kill the ftsprobe process.
!\retcode pkill -f ftsprobe;

-- restarts ftsprobe, we should not see another entry for content 0 doublefault into gp_configuration_history,
-- because FTS will detect the status of each content based on the last entry of the content, and won't insert
-- repetitive entry.
select gp_request_fts_probe_scan();
-1U: select dbid, "desc" from gp_configuration_history where time > (select time from last_timestamp) order by time;

select pg_ctl_start(datadir, port, true) from gp_segment_configuration where role = 'p' and content = 0;
select wait_until_out_of_double_fault(0/*content*/, time) from last_timestamp;
-1U: select dbid, "desc" from gp_configuration_history where time > (select time from last_timestamp) order by time;

-- recover the failed primary as new mirror
!\retcode gprecoverseg -a --no-progress;

-- loop while segments come in sync
3: SELECT wait_until_all_segments_synchronized();

!\retcode gprecoverseg -ar;

-1U: drop table last_timestamp;

select gp_request_fts_probe_scan();

-- Validate if gp_configuration_history table is updated correctly when
-- segments in double fault are out of double fault after restart.
-1U: create table last_timestamp as select time from gp_configuration_history order by time desc limit 1;

-- trigger double fault on content 0 by stopping mirror, then stopping primary
select pg_ctl((select datadir from gp_segment_configuration c
               where c.role='m' and c.content=0), 'stop');
select wait_until_segment_status(0/*content*/, 'm'/*preferred_role*/, 'd'/*status*/);
-1U: select dbid, "desc" from gp_configuration_history where time > (select time from last_timestamp) order by time;
select pg_ctl((select datadir from gp_segment_configuration c
			   where c.role='p' and c.content=0), 'stop');
select wait_until_double_fault(0/*content*/, time) from last_timestamp;
-1U: select dbid, "desc" from gp_configuration_history where time > (select time from last_timestamp) order by time;

-- trigger double fault on content 1 by stopping mirror, then stopping primary
select pg_ctl((select datadir from gp_segment_configuration c
               where c.role='m' and c.content=1), 'stop');
select wait_until_segment_status(1/*content*/, 'm'/*preferred_role*/, 'd'/*status*/);
-1U: select dbid, "desc" from gp_configuration_history where time > (select time from last_timestamp) order by time;
select pg_ctl((select datadir from gp_segment_configuration c
			   where c.role='p' and c.content=1), 'stop');
select wait_until_double_fault(1/*content*/, time) from last_timestamp;
-1U: select dbid, "desc" from gp_configuration_history where time > (select time from last_timestamp) order by time;

-1Uq:
-- restart the cluster
!\retcode gpstop -arM fast;

-1U: select dbid, "desc" from gp_configuration_history where time > (select time from last_timestamp) and "desc" like '%up' order by dbid;

-- recover the failed primary as new mirror
!\retcode gprecoverseg -a --no-progress;
!\retcode gprecoverseg -ar;

-1U: drop table last_timestamp;

!\retcode gpconfig -r gp_fts_mark_mirror_down_grace_period;
!\retcode gpconfig -r gp_fts_probe_retries;
!\retcode gpconfig -r gp_gang_creation_retry_count --skipvalidation --masteronly;
!\retcode gpconfig -r gp_gang_creation_retry_timer --skipvalidation --masteronly;
!\retcode gpstop -u;
