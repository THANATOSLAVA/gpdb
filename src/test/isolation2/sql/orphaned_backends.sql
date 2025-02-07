-- Test for gp_orphaned_backends view that lists all orphaned backends in the system

CREATE EXTENSION IF NOT EXISTS gp_check_functions;

1: CREATE temp TABLE tt_orphaned_backend(a int);

-- expected to not have any orphaned backends
SELECT * from gp_orphaned_backends WHERE
		query='CREATE temp TABLE tt_orphaned_backend(a int);';

-- suspend process exit for QEs, so they appear as orphaned
SELECT gp_inject_fault_infinite('PostgresMain_front_end_finished', 'suspend', dbid) FROM
	gp_segment_configuration WHERE role = 'p' and content >= 0;

SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE
		query='CREATE temp TABLE tt_orphaned_backend(a int);';

-- This fault is expected to be hit twice: once by the gp_inject_fault_infinite
-- backend, and once by the CREATE temp TABLE backend. We need to wait until
-- the latter backend hits it.
SELECT gp_wait_until_triggered_fault('PostgresMain_front_end_finished', 2, dbid) FROM
	gp_segment_configuration WHERE content >= 0 AND role = 'p';

SELECT segment_id, datname, query from gp_orphaned_backends
WHERE query='CREATE temp TABLE tt_orphaned_backend(a int);'
ORDER BY segment_id;

-- expected to have entries of all primary segments as their
-- backend processes didn't terminate due to suspend fault
SELECT count(*) from gp_orphaned_backends WHERE
		query='CREATE temp TABLE tt_orphaned_backend(a int);';

-- resume and reset fault
SELECT gp_inject_fault('PostgresMain_front_end_finished', 'resume', dbid) FROM
	gp_segment_configuration WHERE role = 'p' and content >= 0;
SELECT gp_inject_fault('PostgresMain_front_end_finished', 'reset', dbid) FROM
	gp_segment_configuration WHERE role = 'p' and content >= 0;
