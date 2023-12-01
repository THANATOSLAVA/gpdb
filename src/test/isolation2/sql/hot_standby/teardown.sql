-- reset the setup for hot standby tests
!\retcode gpconfig -r wal_level --skipvalidation;
!\retcode gpconfig -r hot_standby --skipvalidation;
!\retcode gpconfig -r synchronous_commit --skipvalidation;
!\retcode gpstop -ar;
