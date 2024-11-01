-- Test ensuring that we perform a timed wait inside the TCP interconnect
-- teardown on the motion sender side, for the final response from the motion
-- receiver(s).

CREATE TABLE tcp_ic_teardown(i int);
INSERT INTO tcp_ic_teardown SELECT generate_series(1, 5);

SELECT gp_inject_fault('waitOnOutbound', 'suspend', dbid)
    FROM gp_segment_configuration WHERE role = 'p' AND content = 0;
SELECT gp_inject_fault('doSendStopMessageTCP', 'suspend', dbid)
    FROM gp_segment_configuration WHERE role = 'p' AND content = -1;

1: SET gp_interconnect_transmit_timeout TO '3s';
-- Use a LIMIT to squelch the motion node in order to send a 'stop' message.
1&: SELECT * FROM tcp_ic_teardown LIMIT 1;

-- Ensure that we have suspended the QD's gather motion receiver at the point
-- before it sends out the 'stop' message and have reached the point just prior
-- to starting the timed wait during TCP teardown on one of the motion senders.
SELECT gp_wait_until_triggered_fault('waitOnOutbound', 1, dbid)
    FROM gp_segment_configuration WHERE role = 'p' AND content = 0;
SELECT gp_wait_until_triggered_fault('doSendStopMessageTCP', 1, dbid)
    FROM gp_segment_configuration WHERE role = 'p' AND content = -1;

-- Let the timed wait proceed on the sender side.
SELECT gp_inject_fault('waitOnOutbound', 'reset', dbid)
    FROM gp_segment_configuration WHERE role = 'p' AND content = 0;

!\retcode sleep 6;

SELECT gp_inject_fault('doSendStopMessageTCP', 'reset', dbid)
    FROM gp_segment_configuration WHERE role = 'p' AND content = -1;
-- After 6s have elapsed (enough to have covered the timed wait of 3s, we should
-- have consequently ERRORed out on the motion sender side)
1<:

-- Test that an ERROR during TCP teardown should at least not trigger more 
-- severe fault like PANIC. Previously, if an ERROR happened on a slice that
-- has cleaned up its receiving motion nodes' transport state, the slice would
-- teardown interconnect again during ABORT, and ERROR again. That would loop
-- forever until ERRORDATA_STACK_SIZE is reached.
create table tcp_ic_teardown2(a int, b int, c int);
-- On a segment, suspend a slice that's going to cleanup the transport state of
-- its receiving motion nodes.
select gp_inject_fault('cleanup_receiving_motion_nodes', 'suspend',dbid) from gp_segment_configuration where content=0 and role='p';
select gp_inject_fault('waitOnOutbound', 'skip',dbid) from gp_segment_configuration where content=0 and role='p';
-- The declare cursor command would launch 4 slices: 1 parent and 3 children.
-- The parent slice would be suspended at 'cleanup_receiving_motion_nodes'.
1: begin;
1: declare c1 cursor for select * from tcp_ic_teardown2 a join tcp_ic_teardown2 b using(b) join tcp_ic_teardown2 c using (b);
-- Wait until the 3 children have finished calling waitOnOutbound().
-- Then, inject an ERROR for the parent slice.
select gp_wait_until_triggered_fault('waitOnOutbound', 3, dbid) FROM gp_segment_configuration where content=0 and role='p';
select gp_inject_fault('waitOnOutbound', 'reset',dbid) from gp_segment_configuration where content=0 and role='p';
select gp_inject_fault('waitOnOutbound', 'error',dbid) from gp_segment_configuration where content=0 and role='p';
-- Resume the parent slice. The transaction should just error out normally.
select gp_inject_fault('cleanup_receiving_motion_nodes', 'reset',dbid) from gp_segment_configuration where content=0 and role='p';
1: fetch 1 from c1;
1: end;
select gp_inject_fault('waitOnOutbound', 'reset',dbid) from gp_segment_configuration where content=0 and role='p';
