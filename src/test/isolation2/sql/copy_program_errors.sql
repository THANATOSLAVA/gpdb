-- ######################################################
-- Test COPY PROGRAM under error conditions
-- ######################################################

1:CREATE TABLE non_zero_exit_in_child(i int);

-- Take stock of pipes before operations, we will repeat this query to ensure
-- that we don't leak fds. We should see the same output after each test case.
1:SELECT count_child_pipes(pg_backend_pid(), -1);

--
-- Test copying from/to program, when the child exits with a non-zero exit code. We
-- should print the exit code, along with stderr.
--
1:COPY non_zero_exit_in_child FROM PROGRAM 'cat /file/does/not/exist';
-- Child PROGRAM (and any intermediate shell) should be gone
1:SELECT get_descendant_process_info(pg_backend_pid());
-- Pipe fds linking parent backend with PROGRAM (and any intermediate shell) should be gone.
1:SELECT count_child_pipes(pg_backend_pid(), -1);

1:COPY non_zero_exit_in_child TO PROGRAM 'cat /file/does/not/exist';
-- Child PROGRAM (and any intermediate shell) should be gone
1:SELECT get_descendant_process_info(pg_backend_pid());
-- Pipe fds linking parent backend with PROGRAM (and any intermediate shell) should be gone.
1:SELECT count_child_pipes(pg_backend_pid(), -1);

--
-- Test copying from/to program, when the child process is terminated by a signal.
-- We should report termination (of either the intermediate shell OR the
-- PROGRAM, depending on the platform)
--
1&:COPY non_zero_exit_in_child FROM PROGRAM 'sleep 8';
SELECT kill_children(pid, /* TERM */ 15) FROM pg_stat_activity
    WHERE query LIKE '%sleep 8%' AND query NOT LIKE '%pg_stat_activity%' AND state = 'active';
--start_ignore
1<:
--end_ignore
-- Child PROGRAM (and any intermediate shell) should be gone
1:SELECT get_descendant_process_info(pg_backend_pid());
-- Pipe fds linking parent backend with PROGRAM (and any intermediate shell) should be gone.
1:SELECT count_child_pipes(pg_backend_pid(), -1);

1&:COPY non_zero_exit_in_child TO PROGRAM 'sleep 8';
SELECT kill_children(pid, /* TERM */ 15) FROM pg_stat_activity
WHERE query LIKE '%sleep 8%' AND query NOT LIKE '%pg_stat_activity%' AND state = 'active';
--start_ignore
1<:
--end_ignore
-- Child PROGRAM (and any intermediate shell) should be gone
1:SELECT get_descendant_process_info(pg_backend_pid());
-- Pipe fds linking parent backend with PROGRAM (and any intermediate shell) should be gone.
1:SELECT count_child_pipes(pg_backend_pid(), -1);

-- Now do SIGPIPE. Since we do SIG_DFL for descendants of the Postgres backend,
-- the Postgres backend should report that the child was terminated.

1&:COPY non_zero_exit_in_child FROM PROGRAM 'sleep 8';
SELECT kill_children(pid, /* PIPE */ 13) FROM pg_stat_activity
WHERE query LIKE '%sleep 8%' AND query NOT LIKE '%pg_stat_activity%' AND state = 'active';
--start_ignore
1<:
--end_ignore
-- Child PROGRAM (and any intermediate shell) should be gone
1:SELECT get_descendant_process_info(pg_backend_pid());
-- Pipe fds linking parent backend with PROGRAM (and any intermediate shell) should be gone.
1:SELECT count_child_pipes(pg_backend_pid(), -1);

1&:COPY non_zero_exit_in_child TO PROGRAM 'sleep 9';
SELECT kill_children(pid, /* PIPE */ 13) FROM pg_stat_activity
WHERE query LIKE '%sleep 9%' AND query NOT LIKE '%pg_stat_activity%' AND state = 'active';
--start_ignore
1<:
--end_ignore
-- Child PROGRAM (and any intermediate shell) should be gone
1:SELECT get_descendant_process_info(pg_backend_pid());
-- Pipe fds linking parent backend with PROGRAM (and any intermediate shell) should be gone.
1:SELECT count_child_pipes(pg_backend_pid(), -1);

--
-- Test copying from program, in the face of data loading errors. Check for fd leaks
-- and zombies. Sample output of a zombie:
-- postgres=# COPY data_load_error FROM PROGRAM 'cat /tmp/data_load_error_fifo';
-- ERROR:  new row for relation "data_load_error" violates check constraint "data_load_error_i_check"
-- DETAIL:  Failing row contains (10).
-- CONTEXT:  COPY data_load_error, line 10: "10"
-- postgres=# select get_descendant_process_info(pg_backend_pid());
--  content  | pg_backend_pid |                              descendant_proc
-- ----------+----------------+----------------------------------------------------------------------------
--        -1 |         743075 | psutil.Process(pid=743159, name='sh', status='zombie', started='14:36:37')
-- (1 row)
--
!\retcode mkfifo /tmp/data_load_error_fifo;
1U:CREATE TABLE data_load_error(i int CHECK (i < 10));
1U&:COPY data_load_error FROM PROGRAM 'cat /tmp/data_load_error_fifo';
-- Violate the check constraint by writing to one of the named pipes.
!\retcode seq 1 10 > /tmp/data_load_error_fifo;
1U<:
-- Child PROGRAM (and any intermediate shell) should be gone
1U:SELECT get_descendant_process_info(pg_backend_pid());
-- Pipe fds linking parent backend with PROGRAM (and any intermediate shell) should be gone.
1U:SELECT count_child_pipes(pg_backend_pid(), -1);
!\retcode rm /tmp/data_load_error_fifo;
1U:DROP TABLE data_load_error;
--
-- Test copying from program, in the face of data loading errors with more data.
-- This is different from the previous case, as with enough data, the child
-- shell and PROGRAM would keep running, even though the COPY errored out. Our
-- code now ensures that such a situation doesn't arise. Example bad output:
-- postgres=# COPY data_load_error FROM PROGRAM 'cat /tmp/data_load_error_fifo';
-- ERROR:  new row for relation "data_load_error" violates check constraint "data_load_error_i_check"
-- DETAIL:  Failing row contains (100000).

-- postgres=# SELECT get_descendant_process_info(pg_backend_pid());
--  content  | pg_backend_pid |                                descendant_proc
-- ----------+----------------+-------------------------------------------------------------------------------
--        -1 |         742816 | psutil.Process(pid=742824, name='sh', status='sleeping', started='14:34:23')
--        -1 |         742816 | psutil.Process(pid=742825, name='cat', status='sleeping', started='14:34:23')
-- (2 rows)
--
!\retcode mkfifo /tmp/data_load_error_fifo;
1U:CREATE TABLE data_load_error1(i int CHECK (i < 100000));
1U&:COPY data_load_error1 FROM PROGRAM 'cat /tmp/data_load_error_fifo';
-- Violate the check constraint by writing to one of the named pipes.
!\retcode seq 1 100000 > /tmp/data_load_error_fifo;
1U<:
-- Child PROGRAM (and any intermediate shell) should be gone
1U:SELECT get_descendant_process_info(pg_backend_pid());
-- Pipe fds linking parent backend with PROGRAM (and any intermediate shell) should be gone.
1U:SELECT count_child_pipes(pg_backend_pid(), -1);
!\retcode rm /tmp/data_load_error_fifo;
1U:DROP TABLE data_load_error1;
--
-- Test copying from program, in the face of data loading errors with even more
-- data. This is the same as the earlier case, except the writer has more work
-- to do, even after the constraint violation is encountered. Since this is
-- something that the server causes, we shouldn't report the child process'
-- resultant exit (and report the check constraint violation instead).
!\retcode mkfifo /tmp/data_load_error_fifo;
1U:CREATE TABLE data_load_error2(i int CHECK (i < 100000));
1U&:COPY data_load_error2 FROM PROGRAM 'cat /tmp/data_load_error_fifo';
-- Use an ignore matcher, as depending on who wins the race (SIGPIPE
-- being delivered to seq or seq's write() returning with EPIPE), the exit
-- code can vary.
-- start_matchignore
-- m/\(exited with code 1\d*\)/
-- end_matchignore
-- Violate the check constraint by writing to one of the named pipes.
!\retcode seq 1 200000 > /tmp/data_load_error_fifo;
1U<:
-- Child PROGRAM (and any intermediate shell) should be gone
1U:SELECT get_descendant_process_info(pg_backend_pid());
-- Pipe fds linking parent backend with PROGRAM (and any intermediate shell) should be gone.
1U:SELECT count_child_pipes(pg_backend_pid(), -1);
!\retcode rm /tmp/data_load_error_fifo;
1U:DROP TABLE data_load_error2;
--
-- Test copying from program on segment, in the face of data loading errors with even
-- more data. We do not have gp_backend_info() in GP6 to help examine child process pipes
-- and processes on the segments. However, we can check if we are bubbling up errors
-- correctly from the QEs to the QD.
!\retcode mkfifo /tmp/data_load_error_fifo0;
!\retcode mkfifo /tmp/data_load_error_fifo1;
!\retcode mkfifo /tmp/data_load_error_fifo2;
1:CREATE TABLE data_load_error3(i int CHECK (i < 100000)) DISTRIBUTED REPLICATED;
1&:COPY data_load_error3 FROM PROGRAM 'cat /tmp/data_load_error_fifo<SEGID>' ON SEGMENT;
-- Violate the check constraint by writing to one of the named pipes.
!\retcode seq 1 200000 > /tmp/data_load_error_fifo0;
1<:
1:DROP TABLE data_load_error3;
!\retcode rm /tmp/data_load_error_fifo*;

--
-- Test copying from program, in the face of errors encountered while reading
-- data. Check for fd leaks and zombies.
--
1U:CREATE TABLE scan_error1(i int) WITH (appendonly=true);
1U:INSERT INTO scan_error1 SELECT generate_series(1, 10);
-- Inject a random fault in the scan path.
SELECT gp_inject_fault('SetNextFileSegForRead', 'error', dbid)
    FROM gp_segment_configuration WHERE content = 1 AND role = 'p';

1U:COPY scan_error1 TO PROGRAM 'cat - > /tmp/scan_error1';

SELECT gp_inject_fault('SetNextFileSegForRead', 'reset', dbid)
  FROM gp_segment_configuration WHERE content = 1 AND role = 'p';
-- Child shell and grandchild PROGRAM should be gone
1U:SELECT get_descendant_process_info(pg_backend_pid());
-- Pipe fds linking parent backend with shell and PROGRAM should be gone.
1U:SELECT count_child_pipes(pg_backend_pid(), -1);
1U:DROP TABLE scan_error1;
!\retcode rm /tmp/scan_error1;

--
-- Test copying to program on segment, in the face of data read errors. We do
-- not have gp_backend_info() in GP6 to help examine child process pipes and
-- processes on the segments. However, we can check if we are bubbling up errors
-- correctly from the QEs to the QD.
--
1:CREATE TABLE scan_error2(i int) WITH (appendonly=true);
1:INSERT INTO scan_error2 SELECT generate_series(1, 10);
-- Inject a random fault in the scan path on one of the QEs.
1:SELECT gp_inject_fault('SetNextFileSegForRead', 'error', dbid)
   FROM gp_segment_configuration WHERE content = 1 AND role = 'p';
1:COPY scan_error2 TO PROGRAM 'cat - > /tmp/scan_error2_<SEGID>' ON SEGMENT;
1:SELECT gp_inject_fault('SetNextFileSegForRead', 'reset', dbid)
  FROM gp_segment_configuration WHERE content = 1 AND role = 'p';
!\retcode rm /tmp/scan_error2_*;
