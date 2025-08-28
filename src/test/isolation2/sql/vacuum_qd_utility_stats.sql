-- Test that VACUUM and ANALYZE in QD utility mode won't zero out the user
-- table stats i.e. relpages and reltuples

-- Disable autovacuum so that it doesn't interfere with our manual VACUUM and
-- ANALYZE COMMANDS
-- start_ignore
\! gpconfig -c autovacuum -v off;
\! gpstop -au;
-- end_ignore

-- user table stats should NOT be updated in QD utility mode
DROP TABLE IF EXISTS test_vacuum_qd_stats;
CREATE TABLE test_vacuum_qd_stats as SELECT generate_series(1,10);
ANALYZE test_vacuum_qd_stats;
DELETE FROM test_vacuum_qd_stats;
SELECT relpages, reltuples FROM pg_class WHERE relname='test_vacuum_qd_stats';
-1U: VACUUM test_vacuum_qd_stats;
SELECT relpages, reltuples FROM pg_class WHERE relname='test_vacuum_qd_stats';
-1U: ANALYZE test_vacuum_qd_stats;
SELECT relpages, reltuples FROM pg_class WHERE relname='test_vacuum_qd_stats';
VACUUM test_vacuum_qd_stats;
SELECT relpages, reltuples FROM pg_class WHERE relname='test_vacuum_qd_stats';

-- catalog table stats should be updated in QD utility mode
1: SET allow_system_table_mods='on';
1: UPDATE pg_class SET relpages=1, reltuples=1 WHERE relname='pg_attribute';
SELECT relpages, reltuples FROM pg_class WHERE relname='pg_attribute';
-1U: VACUUM pg_attribute;
SELECT relpages > 1, reltuples > 1 FROM pg_class WHERE relname='pg_attribute';
1: UPDATE pg_class SET relpages=1, reltuples=1 WHERE relname='pg_attribute';
SELECT relpages, reltuples FROM pg_class WHERE relname='pg_attribute';
-1U: ANALYZE pg_attribute;
SELECT relpages > 1, reltuples > 1 FROM pg_class WHERE relname='pg_attribute';

-- start_ignore
\! gpconfig -r autovacuum;
\! gpstop -au;
-- end_ignore
