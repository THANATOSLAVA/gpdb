-- use a small max_appendonly_tables so that we need less tables to populate
-- the hash table
!\retcode gpconfig -c max_appendonly_tables -v 2;
!\retcode gpstop -ar;

CREATE OR REPLACE FUNCTION count_valid_ao_cache_entry(n_tables integer)
RETURNS integer AS $$
DECLARE  /* in func */
    i int;  /* in func */
    tbl text;  /* in func */
    sql text;  /* in func */
    count int := 0;  /* in func */
BEGIN  /* in func */
    FOR i IN 1..n_tables LOOP  /* in func */
        tbl := format('aohash%s', i);  /* in func */
        sql := format('SELECT count(*) FROM gp_toolkit.__gp_get_ao_entry_from_cache(%L::regclass)', tbl);  /* in func */
        BEGIN  /* in func */
            EXECUTE sql;  /* in func */
            count := count + 1;  /* in func */
        EXCEPTION  /* in func */
            WHEN others THEN  /* in func */
                CONTINUE;  /* in func */
        END;  /* in func */
    END LOOP;  /* in func */
    RETURN count;  /* in func */
END;  /* in func */
$$ LANGUAGE plpgsql;

1: create table aohash1(a int) with (appendonly);
1: create table aohash2(a int) with (appendonly);
1: create table aohash3(a int) with (appendonly);
1: create table aohash4(a int) with (appendonly);

--
-- Test 1: skip AORelRemoveHashEntryForDB() and return false.
-- This simulates the situation where a hash entry cannot be found via its hash key.
--
-- the next two tables will populate two unused entries in the hash table, reaching max capacity.
1: insert into aohash1 values(1);
1: insert into aohash2 values(1);
-- the two AO tables should exist in the hash table.
1: select count_valid_ao_cache_entry(2);
-- inject fault to fail the next eviction, so we have more max_appendonly_tables
-- entries in the hash table
1: select gp_inject_fault('AORelRemoveHashEntryForDB_ReturnFalse', 'skip', 1);
-- even we couldn't remove the first entry in the hashtable to make room for aohash3,
-- we should continue to remove the next one, hence we should still only have two entries.
1: insert into aohash3 values(1);
1: select count_valid_ao_cache_entry(3);
-- we'll remove another one to make room for aohash4.
1: insert into aohash4 values(1);
1: select count_valid_ao_cache_entry(4);

1: select gp_inject_fault('AORelRemoveHashEntryForDB_ReturnFalse', 'reset', 1);

-- restart with a fresh hashtable for the next test
1q:
!\retcode gpstop -ari;

--
-- Test 2: skip AORelRemoveHashEntryForDB() and return true.
-- This simulates the situation where a hash entry is found but does not get removed.
--
-- the next two tables will populate two unused entries in the hash table, reaching max capacity.
1: insert into aohash1 values(1);
1: insert into aohash2 values(1);
-- the two AO tables should exist in the hash table.
1: select count_valid_ao_cache_entry(2);
-- inject fault to fail the next eviction, so we have more max_appendonly_tables
-- entries in the hash table
1: select gp_inject_fault('AORelRemoveHashEntryForDB_ReturnTrue', 'skip', 1);
1: select gp_inject_fault('AppendOnlyHash_CleanupUnusedEntries', 'skip', 1);
-- Different than Test 1, here we won't try to remove the next unused entry, so
-- all three entries will exist, exceeding max capacity.
1: insert into aohash3 values(1);
1: select count_valid_ao_cache_entry(3);
-- But upon inserting more entries, we'll do a batch cleanup of all the previous entries
1: insert into aohash4 values(1);
1: select count_valid_ao_cache_entry(4);
-- check that the cleanup function is called
1: select gp_inject_fault('AppendOnlyHash_CleanupUnusedEntries', 'status', 1);

1: select gp_inject_fault('AORelRemoveHashEntryForDB_ReturnTrue', 'reset', 1);
1: select gp_inject_fault('AppendOnlyHash_CleanupUnusedEntries', 'reset', 1);

-- these simple tables are not interesting for use in gpcheckcat or gpupgrade etc.
1: drop table aohash1;
1: drop table aohash2;
1: drop table aohash3;
1: drop table aohash4;

1q:
!\retcode gpconfig -r max_appendonly_tables;
!\retcode gpstop -ar;
