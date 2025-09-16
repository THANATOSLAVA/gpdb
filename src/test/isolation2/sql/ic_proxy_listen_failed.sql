-- Test case for the scenario which ic-proxy peer listener port has been occupied

-- start_matchsubs
-- m/ic_tcp.c:\d+/
-- s/ic_tcp.c:\d+/ic_tcp.c:LINE/
-- end_matchsubs

1:create table PR_16438 (i int);
1:insert into PR_16438 select generate_series(1,100);
1q:

-- get one port and occupy it (start_py_httpserver.sh), then restart cluster
!\retcode ic_proxy_port=`psql postgres -Atc "show gp_interconnect_proxy_addresses;" | awk -F ',' '{print $1}' | awk -F ':' '{print $4}'` && gpstop -ai > /dev/null && ./script/start_py_httpserver.sh $ic_proxy_port;
!\retcode sleep 2 && gpstart -a > /dev/null;

-- this output is hard to match, let's ignore it
-- start_ignore
2&:select count(*) from PR_16438;
2<:
2q:
-- end_ignore

-- execute a query (should failed)
3:select count(*) from PR_16438;

-- kill the script to release port and execute query again (should successfully)
-- Note: different from 7x here, we have to restart cluster (no need in 7x)
-- because 6x's icproxy code doesn't align with 7x: https://github.com/greenplum-db/gpdb/issues/14485
!\retcode ps aux | grep SimpleHTTPServer | grep -v grep | awk '{print $2}' | xargs kill;
!\retcode sleep 2 && gpstop -ari > /dev/null;

4:select count(*) from PR_16438;
4:drop table PR_16438;

-- Test case for the scenario where ic-proxy peer listener address in not configured / partially configured
-- Store the current setting of gp_interconnect_proxy_addresses in a backup table
-1U:CREATE TABLE guc_backup (name text, value text);
-1U:INSERT INTO guc_backup (name, value) SELECT 'gp_interconnect_proxy_addresses', current_setting('gp_interconnect_proxy_addresses');

-- start_ignore
-1U:SELECT * FROM guc_backup;
-1U:SHOW gp_interconnect_proxy_addresses;
-- end_ignore

-- create a test table
4:create table foo (i int);
4:insert into foo select generate_series(1,100);
4q:

-- Set gp_interconnect_proxy_addresses to empty and restart cluster
!\retcode gpconfig --skipvalidation -c gp_interconnect_proxy_addresses -v "''" ;
!\retcode gpstop -u;

-- execute a query (should fail)
5:SHOW gp_interconnect_proxy_addresses;
5&:select count(*) from foo;
5<:

-- should fail with incomplete proxy address also
!\retcode gpconfig --skipvalidation -c gp_interconnect_proxy_addresses -v "'1:-1:127.0.0.1:8000'" ;
!\retcode gpstop -u;

-- execute a query (should also fail)
5:SHOW gp_interconnect_proxy_addresses;
5&:select count(*) from foo;
5<:

-- restore gp_interconnect_proxy_addresses and restart cluster
!\retcode old_value=`PGOPTIONS='-c gp_session_role=utility' psql -Xd isolation2test -Atc "SELECT value FROM guc_backup WHERE name='gp_interconnect_proxy_addresses';"` && echo $old_value && \
 gpconfig --skipvalidation -c gp_interconnect_proxy_addresses -v "'${old_value}'" ;
!\retcode gpstop -u;

-- should succeed now
6:select count(*) from foo;
6:drop table foo;
-- start_ignore
6:SHOW gp_interconnect_proxy_addresses;
-- end_ignore

