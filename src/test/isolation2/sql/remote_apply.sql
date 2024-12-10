-- This tests synchronous_commit = remote_apply

-- Inject the replay_request_walreceiver_wakeup fault into the mirror to test 2 things:
-- i) are we waiting until replay is done for the commit prepared record?
-- ii) are we scheduling an early walreceiver wake up?

1: SET synchronous_commit TO remote_apply;

---------------------------------------
-- Test DDL
---------------------------------------
SELECT gp_inject_fault('replay_request_walreceiver_wakeup', 'suspend', dbid) FROM
    gp_segment_configuration WHERE role = 'm';
1&: CREATE TABLE wait_for_replay(i int);

-- Wait for XLOG_XACT_DISTRIBUTED_COMMIT
SELECT gp_wait_until_triggered_fault('replay_request_walreceiver_wakeup', 1, dbid) FROM
    gp_segment_configuration WHERE role = 'm' AND content = -1;
SELECT gp_inject_fault('replay_request_walreceiver_wakeup', 'reset', dbid) FROM
    gp_segment_configuration WHERE role = 'm' AND content = -1;

-- Wait for XLOG_XACT_COMMIT_PREPARED
SELECT gp_wait_until_triggered_fault('replay_request_walreceiver_wakeup', 1, dbid) FROM
    gp_segment_configuration WHERE role = 'm' AND content >= 0;
SELECT gp_inject_fault('replay_request_walreceiver_wakeup', 'reset', dbid) FROM
    gp_segment_configuration WHERE role = 'm' AND content >= 0;

1<:

---------------------------------------
-- Test DML (2PC)
---------------------------------------
SELECT gp_inject_fault('replay_request_walreceiver_wakeup', 'suspend', dbid) FROM
    gp_segment_configuration WHERE role = 'm';
1&: INSERT INTO wait_for_replay SELECT generate_series(1, 10);

-- Wait for XLOG_XACT_DISTRIBUTED_COMMIT
SELECT gp_wait_until_triggered_fault('replay_request_walreceiver_wakeup', 1, dbid) FROM
    gp_segment_configuration WHERE role = 'm' AND content = -1;
SELECT gp_inject_fault('replay_request_walreceiver_wakeup', 'reset', dbid) FROM
    gp_segment_configuration WHERE role = 'm' AND content = -1;

-- Wait for XLOG_XACT_COMMIT_PREPARED
SELECT gp_wait_until_triggered_fault('replay_request_walreceiver_wakeup', 1, dbid) FROM
    gp_segment_configuration WHERE role = 'm' AND content >= 0;
SELECT gp_inject_fault('replay_request_walreceiver_wakeup', 'reset', dbid) FROM
    gp_segment_configuration WHERE role = 'm' AND content >= 0;

1<:

---------------------------------------
-- Test DML (1PC)
---------------------------------------

-- gp_autostats_mode is on_no_stats by default, which can mess with 1PC (prevent
-- 1PC by assigning xids). So turn it off.
1: SET gp_autostats_mode TO NONE;

SELECT gp_inject_fault('replay_request_walreceiver_wakeup', 'suspend', dbid) FROM
    gp_segment_configuration WHERE role = 'm' AND content = 1;
1&: INSERT INTO wait_for_replay SELECT 1;

-- Wait for XLOG_XACT_COMMIT on the primary
SELECT gp_wait_until_triggered_fault('replay_request_walreceiver_wakeup', 1, dbid) FROM
    gp_segment_configuration WHERE role = 'm' AND content = 1;
SELECT gp_inject_fault('replay_request_walreceiver_wakeup', 'reset', dbid) FROM
    gp_segment_configuration WHERE role = 'm' AND content = 1;

1<:

---------------------------------------
-- Test commit in utility mode
---------------------------------------

1U: SET synchronous_commit TO remote_apply;

SELECT gp_inject_fault('replay_request_walreceiver_wakeup', 'suspend', dbid) FROM
    gp_segment_configuration WHERE role = 'm' AND content = 1;

1U&: INSERT INTO wait_for_replay SELECT 1;

-- Wait for XLOG_XACT_COMMIT
SELECT gp_wait_until_triggered_fault('replay_request_walreceiver_wakeup', 1, dbid) FROM
    gp_segment_configuration WHERE role = 'm' AND content = 1;
SELECT gp_inject_fault('replay_request_walreceiver_wakeup', 'reset', dbid) FROM
    gp_segment_configuration WHERE role = 'm' AND content = 1;

1U<:
