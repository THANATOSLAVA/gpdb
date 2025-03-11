1:create table terminate_backend_t (a int) distributed by (a);

-- fault on seg1 to block insert command into terminate_backend_t table
select gp_inject_fault('heap_insert', 'infinite_loop', '', '',
   'terminate_backend_t', 1, 1, 0, dbid) from gp_segment_configuration
   where content = 1 and role = 'p';

-- expect this command to be terminated by 'test pg_terminate_backend'
1&: insert into terminate_backend_t values (1);

select gp_wait_until_triggered_fault('heap_insert', 1, dbid)
from gp_segment_configuration where content = 1 and role = 'p';

-- extract the pid for the previous query
SELECT pg_terminate_backend(pid,'test pg_terminate_backend')
FROM pg_stat_activity WHERE query like 'insert into terminate_backend_t%'
ORDER BY pid LIMIT 1;

-- EXPECT: session 1 terminated with 'test pg_terminate_backend'
1<:

-- query backend to ensure no PANIC on postmaster
select gp_inject_fault('heap_insert', 'reset', dbid)
   from gp_segment_configuration
   where content = 1 and role = 'p';

-- the table should be empty if insert was terminated
select * from terminate_backend_t;
1q:

-- Residual QE process test, which verifies whether the residual QE can exit normally after losing connection with the QD.
0: create table terminate_residual(a int, b int, c int) distributed by (a);
0: explain(costs off) insert into terminate_residual select oid, oid, generate_series(1, 10000000)i from pg_class;
0&:insert into terminate_residual select oid, oid, generate_series(1, 10000000)i from pg_class;
1: select gp_inject_fault('skip_send_signal', 'skip', '', '', '', 1, 4, 0, dbid) from gp_segment_configuration where role = 'p' and content = -1;

-- there an entryDB in the above SQL, so we need only pick the min pid which is QD
1: select pg_terminate_backend(pid) from (select min(pid) from pg_stat_activity where query like 'insert into terminate_residual%%') x(pid);
0<:
0q:

-- Currently, there is a QE process on seg0 that hangs at the MotionReceiver because the MotionSender has been terminated.
-- The receiver checks the existence of the libpq connection with the QD every 16 seconds. Therefore, we should sleep for
-- 20 seconds to ensure it performs the connection check with the QD and exits.
1: select pg_sleep(20);
1: select pid, query from gp_dist_random('pg_stat_activity') where query like 'insert into terminate_residual%%';
1: select gp_inject_fault('skip_send_signal', 'reset', '', '', '', 1, 4, 0, dbid) from gp_segment_configuration where role = 'p' and content = -1;
1q:
drop table terminate_residual;

-- Residual QE process test, which verifies if residual QE process
-- is terminated during dtx recovery.
-- fault on seg0 to mark the transaction as busy during prepare
SELECT gp_inject_fault('LockGXact', 'sleep', '', '', '', 1, 1, 7200, dbid)
			FROM gp_segment_configuration WHERE role = 'p' AND content = 0;

-- run a query that needs distributed transaction
1&: create table terminate_residual_qe_1 (a int) distributed by (a);
select gp_wait_until_triggered_fault('LockGXact', 1, dbid)
			from gp_segment_configuration where content = 0 and role = 'p';

select gp_inject_fault('exec_simple_query_start', 'panic',
					current_setting('gp_dbid')::smallint);
-- this will panic the database and start dtx recovery on database restart
create table terminate_residual_qe_2 (a int);

-- query the database to ensures that dtx recovery was successful
-- and residual seg0 process was terminated
2: select 1;

2: select gp_inject_fault('LockGXact', 'reset', dbid) from
	gp_segment_configuration where content = 0 and role = 'p';

1<:
1q:
2q:
