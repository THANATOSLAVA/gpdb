-- setup for hot standby tests
!\retcode gpconfig -c wal_level -v hot_standby --skipvalidation;
-- restart so that the control file can be updated with the updated wal_level. We can't set hot_standby to 'on' without this
!\retcode gpstop -ar;
!\retcode gpconfig -c hot_standby -v on --skipvalidation;
-- let primary wait for standby to apply changes, make test less flaky
!\retcode gpconfig -c synchronous_commit -v remote_apply --skipvalidation;
-- make it faster to handle query conflict
!\retcode gpconfig -c max_standby_streaming_delay -v 1000 --skipvalidation;
-- disable autovacuum, to not affect the manual VACUUM in the tests
!\retcode gpconfig -c autovacuum -v off --skipvalidation;
-- disable default restore point snapshot mode so that most of the tests can run
!\retcode gpconfig -c gp_hot_standby_snapshot_mode -v inconsistent;
!\retcode gpstop -ar;
