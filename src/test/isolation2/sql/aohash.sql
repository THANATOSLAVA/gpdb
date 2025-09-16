-- use a small max_appendonly_tables so that we need less tables to populate
-- the hash table
!\retcode gpconfig -c max_appendonly_tables -v 2;
!\retcode gpstop -ar;

1: create table aohash1(a int) with (appendonly);
1: create table aohash2(a int) with (appendonly);
1: create table aohash3(a int) with (appendonly);
1: create table aohash4(a int) with (appendonly);

--
-- Test 1: skip AORelRemoveHashEntryForDB() and return false.
-- This simulates the situation where a hash entry cannot be found via its hash key.
--
-- the next two tables will populate two unused entries in the hash table
1: insert into aohash1 values(1);
1: insert into aohash2 values(1);
-- inject fault to fail the next eviction, so we have more max_appendonly_tables
-- entries in the hash table
1: select gp_inject_fault('AORelRemoveHashEntryForDB_ReturnFalse', 'skip', 1);
1: insert into aohash3 values(1);
1: insert into aohash4 values(1);
1q:

1: select gp_inject_fault('AORelRemoveHashEntryForDB_ReturnFalse', 'reset', 1);

--
-- Test 2: skip AORelRemoveHashEntryForDB() and return true.
-- This simulates the situation where a hash entry is found but does not get removed.
--
-- the next two tables will populate two unused entries in the hash table
1: insert into aohash1 values(1);
1: insert into aohash2 values(1);
-- inject fault to fail the next eviction, so we have more max_appendonly_tables
-- entries in the hash table
1: select gp_inject_fault('AORelRemoveHashEntryForDB_ReturnTrue', 'skip', 1);
1: insert into aohash3 values(1);
1: insert into aohash4 values(1);
1q:

1: select gp_inject_fault('AORelRemoveHashEntryForDB_ReturnTrue', 'reset', 1);

1: drop table aohash1;
1: drop table aohash2;
1: drop table aohash3;
1: drop table aohash4;

!\retcode gpconfig -r max_appendonly_tables;
!\retcode gpstop -ar;
