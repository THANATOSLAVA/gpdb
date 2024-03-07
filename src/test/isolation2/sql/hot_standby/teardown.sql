-- reset the setup for hot standby tests
!\retcode gpconfig -r wal_level --skipvalidation;
!\retcode gpconfig -r hot_standby --skipvalidation;
!\retcode gpconfig -r synchronous_commit --skipvalidation;
!\retcode gpconfig -r max_standby_streaming_delay --skipvalidation;
!\retcode gpstop -ar;
