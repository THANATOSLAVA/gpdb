-- This test verifies that FTS shouldn't issue failover to mirror when
-- the primary is taking long in the RESET state.

-- start_matchsubs
-- m/seg0 [0-9.]+:\d+/
-- s/seg0 [0-9.]+:\d+/seg0 IP:PORT/
-- end_matchsubs

-- Let FTS detect/declare failure sooner 
!\retcode gpconfig -c gp_fts_probe_interval -v 10 --masteronly;
-- Because after RESET, it still takes a little while for the primary
-- to restart, and potentially makes FTS think it's in "recovery not
-- in progress" stage and promote the mirror, we would need the FTS
-- to make that decision a bit less frequently.
!\retcode gpconfig -c gp_fts_probe_retries -v 15 --masteronly;
!\retcode gpconfig -c  gp_log_fts -v debug  --skipvalidation --masteronly;
!\retcode gpstop -u;

select gp_inject_fault('fault_in_background_writer_quickdie', 'sleep', '', '', '', 1, 1, 17, dbid) 
from gp_segment_configuration where role = 'p' and content = 0;

-- Do not let the postmaster send SIGKILL to the bgwriter
select gp_inject_fault_infinite('postmaster_server_loop_no_sigkill', 'skip', dbid) 
from gp_segment_configuration where role = 'p' and content = 0;

-- Will launch 3 sessions below:
-- The 1st one will trip a PANIC and bring down segment 0.
-- The 2nd one will fail due to segment 0 is being RESET.
-- The 3rd one with larger gang_creation timeout will wait until the segment gets out of the RESET state.

select gp_inject_fault_infinite('postgres_main_exception_begin', 'skip', dbid)  from gp_segment_configuration where role = 'p' and content = -1;

-- Store the test start timestamp, so that the required logs can be searched from
-- this interval onwards
1:CREATE TABLE start_timestamp AS
SELECT logtime::timestamp AS timestamp FROM gp_toolkit.__gp_log_master_ext ORDER BY logtime DESC LIMIT 1;

-- Now bring down primary of seg0. There're a lot of ways to do that, in order
-- to better emulate a real-world scnarios we're injecting a PANIC to do that.
1:select gp_inject_fault('start_prepare', 'panic', dbid) 
from gp_segment_configuration where role = 'p' AND content = 0;
1&:create table fts_reset_t(a int);

-- Make sure the PANIC has been tripped before running the other sessions.
-- The way to do that is to make sure the coordinator has seen query exception.
select gp_wait_until_triggered_fault('postgres_main_exception_begin', 1, dbid) from gp_segment_configuration where role = 'p' and content = -1;
select gp_inject_fault('postgres_main_exception_begin', 'reset', dbid)  from gp_segment_configuration where role = 'p' and content = -1;

-- This should fail due to the seg0 in reset mode
2&:create table fts_reset_t2(a int);

-- Try another one but let the gang creation retry for longer.
-- The total gang creation timeout is (gp_gang_creation_retry_timer) * (gp_gang_creation_retry_count).
-- The default of that is 2000ms * 5 = 10s.
-- Now make the former guc 8000ms, so the total timeout is 40s which is well longer
-- than the delay we inserted before, so it can succeed.
3:set gp_gang_creation_retry_timer = 8000;
3:create table fts_reset_t3(a int);

1<:
2<:

-- We shouldn't see failover to mirror
select gp_request_fts_probe_scan();
select dbid, role, preferred_role, status from gp_segment_configuration where content = 0 AND role='p' AND preferred_role='p';

select gp_inject_fault('postmaster_server_loop_no_sigkill', 'reset', dbid) from gp_segment_configuration where role = 'p' and content = 0;
select gp_inject_fault('fault_in_background_writer_quickdie', 'reset', dbid) from gp_segment_configuration where role = 'p' and content = 0;

-- This should return true, since during resetting state fts skips current probe cycle
SELECT COUNT(*) >= 1 AS results FROM gp_toolkit.__gp_log_master_ext
WHERE logtime > (SELECT timestamp FROM start_timestamp LIMIT 1)
AND logmessage LIKE 'FTS: probe failure ignored since segment is in resetting state%';

-- The only table that should have been created successfully
drop table fts_reset_t3;

-- Clean up
drop table start_timestamp;

-- In case anything goes wrong, we don't want to affect other tests. So rebalance the cluster anyway.
!\retcode gprecoverseg -aF;

 -- loop while segments come in sync
SELECT wait_until_all_segments_synchronized();

!\retcode gprecoverseg -ar;

-- restore parameters
!\retcode gpconfig -r gp_fts_probe_interval --masteronly;
!\retcode gpconfig -r gp_fts_probe_retries --masteronly;
!\retcode gpconfig -r gp_log_fts --masteronly --skipvalidation;
!\retcode gpstop -u;
