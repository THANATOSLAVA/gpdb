---
title: Managing Bloat in a Database 
---

Database bloat occurs in heap tables, append-optimized tables, indexes, and system catalogs and affects database performance and disk usage. You can detect database bloat and remove it from the database.

-   [About Bloat](#about_bloat)
-   [Detecting Bloat](#detect_bloat)
-   [Removing Bloat from Database Tables](#remove_bloat)
-   [Removing Bloat from Append-Optimized Tables](#bloat_ao_tables)
-   [Removing Bloat from Indexes](#index_bloat)
-   [Removing Bloat from System Catalogs](#bloat_catalog)

## <a id="about_bloat"></a>About Bloat 

Bloat is disk space that was used by a table or index, is no longer needed, and has not been returned to the operating system. Bloat is created when tables and indexes see tuple deletes and updates.

Because Greenplum Database tables use the PostgreSQL Multiversion Concurrency Control \(MVCC\) storage implementation, a deleted or updated row is logically deleted from the database. A non-visible image of the row remains in the table. Moreover, if the table has an index, index entries to these non-visible rows also remain. These lingering images are termed "dead" rows.

It is normal for tables that see frequent updates and deletes to have a small or moderate amount of dead rows. However, if a table frequently sees such workloads, the fraction of dead rows can cause table "bloat". Such tables require more disk storage, which in turn results in higher I/O and CPU overhead. This can have a profound impact on query performance. Data ingest can similarly suffer if a bloated table has a unique index, as uniqueness validation checks will encounter index entries to dead rows.

## <a id="detect_bloat"></a>Detecting Bloat 

The statistics collected by the `ANALYZE` statement can be used to calculate the expected number of disk pages required to store a table. The difference between the expected number of pages and the actual number of pages is a measure of bloat. The `gp_toolkit` schema provides the [gp\_bloat\_diag](../ref_guide/gp_toolkit.html) view that identifies table bloat by comparing the ratio of expected to actual pages. To use it, make sure statistics are up to date for all of the tables in the database, then run the following SQL:

```
gpadmin=# SELECT * FROM gp_toolkit.gp_bloat_diag;
 bdirelid | bdinspname | bdirelname | bdirelpages | bdiexppages |                bdidiag                
----------+------------+------------+-------------+-------------+---------------------------------------
    21488 | public     | t1         |          97 |           1 | significant amount of bloat suspected
(1 row)
```

The results include only tables with moderate or significant bloat. Moderate bloat is reported when the ratio of actual to expected pages is greater than four and less than ten. Significant bloat is reported when the ratio is greater than ten. For non-opinionated reporting, use [gp\_bloat\_estimates](../ref_guide/gp_toolkit.html). `gp_bloat_estimates` also provides insight into the number of dead and live rows in the table.

The `btdrelid` is the object ID of the table. The `btdrelpages` column reports the number of pages the table uses; the `btdexppages` column is the number of pages expected. Again, the numbers reported are based on the table statistics, so be sure to run `ANALYZE` on tables that have changed.

> **Note:** For reporting bloat in append-optimized tables, please use the `gp_bloat_diag_appendoptimized` and `gp_bloat_estimates_appendoptimized` views instead, that are available with the `gp_check_functions` extension.

> **Caution** A table with a small `fillfactor` table option (e.g. 10) reserves more space than usual, so they are more likely to be reported as bloated than other tables. The `gp_toolkit.gp_bloat_estimates` view displays the table options which can be referenced.

## <a id="remove_bloat"></a>Removing Bloat from Database Tables 

Running `VACUUM` marks these "dead" rows as free space that is available for reuse by subsequent inserts, and removes their corresponding index entries. Although `VACUUM` makes the reclaimed space available for future tuple insertions, it does not return the space to the operating system. To return the freed space to the operating system, `VACUUM FULL` must be run, which is significantly more expensive than regular `VACUUM`. `VACUUM FULL` actively compacts tables by writing a complete new version of the table file with no dead rows. This minimizes the size of the table, but can take a long time. It also requires extra disk space for the new copy of the table, until the operation completes. While regular `VACUUM` can run in parallel with DML operations, `VACUUM FULL` requires an `ACCESS EXCLUSIVE` lock, which precludes any other concurrent operation on the subject table.

The usual goal of routine vacuuming is to do standard `VACUUMs` often enough to avoid needing `VACUUM FULL`. The idea is not to keep tables at their minimum size, but to maintain steady-state usage of disk space: each table occupies space equivalent to its minimum size plus however much space gets used up between vacuum runs. Although VACUUM FULL can be used to shrink a table back to its minimum size and return the disk space to the operating system, there is not much point in this if the table will just grow again in the future. Thus, moderately-frequent standard VACUUM runs are a better approach than infrequent VACUUM FULL runs for maintaining heavily-updated tables.

> **Caution:** Given its I/O intensive nature, schedule `VACUUM` (and more so `VACUUM FULL`) during off-peak hours, or during a maintenance window.

> **Tip:** Plain `VACUUM` may not be satisfactory when a table contains large numbers of dead row versions as a result of massive update or delete activity. If you have such a table and you need to reclaim the excess disk space it occupies, you will need to use VACUUM FULL, or alternatively CLUSTER or one of the table-rewriting variants of ALTER TABLE. These commands rewrite an entire new copy of the table and build new indexes for it. All these options require an ACCESS EXCLUSIVE lock. Note that they also temporarily use extra disk space approximately equal to the size of the table, since the old copies of the table and indexes can't be released until the new ones are complete.

> **Tip:** If you have a table whose entire contents are deleted on a periodic basis, consider doing it with `TRUNCATE` rather than using `DELETE` followed by `VACUUM`. `TRUNCATE` removes the entire content of the table immediately, without requiring a subsequent `VACUUM` or `VACUUM FULL` to reclaim the now-unused disk space. The disadvantage is that strict MVCC semantics are violated.

> **Caution** When a table is significantly bloated, it is better to run `VACUUM` before running `ANALYZE`. Analyzing a severely bloated table can generate poor statistics if the sample contains empty pages, so it is good practice to vacuum a bloated table before analyzing it.

## <a id="bloat_ao_tables"></a>Removing Bloat from Append-Optimized Tables 

Append-optimized tables are handled much differently than heap tables. Although append-optimized tables allow update, insert, and delete operations, these operations are not optimized and are not recommended with append-optimized tables. If you heed this advice and use append-optimized for *load-once/read-many* workloads, `VACUUM` on an append-optimized table runs almost instantaneously.

If you do run `UPDATE` or `DELETE` commands on an append-optimized table, dead rows are tracked in an auxiliary bitmap instead of the free space map. `VACUUM` is the only way to recover the space. Running `VACUUM` on an append-optimized table with dead rows compacts a table by rewriting the entire table without the dead rows. However, no action is performed if the percentage of dead rows in the table does not exceed the value of the `gp_appendonly_compaction_threshold` configuration parameter, which is 10 \(10%\) by default. The threshold is checked on each segment, so it is possible that a `VACUUM` statement will compact an append-only table on some segments and not others. Compacting append-only tables can be deactivated by setting the `gp_appendonly_compaction` parameter to `no`.

## <a id="index_bloat"></a>Removing Bloat from Indexes 

The `VACUUM` command only recovers space from tables. To recover the space from indexes, recreate them using the `REINDEX` command.

To rebuild all indexes on a table run `REINDEX *table_name*;`. To rebuild a particular index, run `REINDEX *index_name*;`. `REINDEX` sets the `reltuples` and `relpages` to 0 \(zero\) for the index, To update those statistics, run `ANALYZE` on the table after reindexing.

## <a id="bloat_catalog"></a>Removing Bloat from System Catalogs 

Greenplum Database system catalog tables are heap tables and can become bloated over time. As database objects are created, altered, or dropped, dead rows are left in the system catalogs. Using `gpload` to load data contributes to the bloat since `gpload` creates and drops external tables. \(Rather than use `gpload`, it is recommended to use `gpfdist` to load data.\)

Bloat in the system catalogs increases the time require to scan the tables, for example, when creating explain plans. System catalogs are scanned frequently and if they become bloated, overall system performance is degraded.

It is recommended to run `VACUUM` on system catalog tables nightly and at least weekly. At the same time, running `REINDEX SYSTEM` on system catalog tables removes bloat from the indexes. Alternatively, you can reindex system tables using the `reindexdb` utility with the `-s` \(`--system`\) option. After removing catalog bloat, run `ANALYZE` to update catalog table statistics.

These are Greenplum Database system catalog maintenance steps.

1.  Perform a `REINDEX` on the system catalog tables to rebuild the system catalog indexes. This removes bloat in the indexes and improves `VACUUM` performance.

    > **Note** When performing `REINDEX` on the system catalog tables, locking will occur on the tables and might have an impact on currently running queries. You can schedule the `REINDEX` operation during a period of low activity to avoid disrupting ongoing business operations.

2.  Perform a `VACUUM` on system catalog tables.
3.  Perform an `ANALYZE` on the system catalog tables to update the table statistics.

If you are performing system catalog maintenance during a maintenance period and you need to stop a process due to time constraints, run the Greenplum Database function `pg_cancel_backend(<PID>)` to safely stop a Greenplum Database process.

The following script runs `REINDEX`, `VACUUM`, and `ANALYZE` on the system catalogs.

```
#!/bin/bash
DBNAME="<database_name>"
SYSTABLES="' pg_catalog.' || relname || ';' from pg_class a, pg_namespace b \
where a.relnamespace=b.oid and b.nspname='pg_catalog' and a.relkind='r'"

reindexdb -s -d $DBNAME
psql -tc "SELECT 'VACUUM' || $SYSTABLES" $DBNAME | psql -a $DBNAME
analyzedb -a -s pg_catalog -d $DBNAME
```

If the system catalogs become significantly bloated, you must run `VACUUM FULL` during a scheduled downtime period. During this period, stop all catalog activity on the system; `VACUUM FULL` takes `ACCESS EXCLUSIVE` locks against the system catalog. Running `VACUUM` regularly on system catalog tables can prevent the need for this more costly procedure.

These are steps for intensive system catalog maintenance.

1.  Stop all catalog activity on the Greenplum Database system.
2.  Perform a `VACUUM FULL` on the system catalog tables. See the following Note.
3.  Perform an `ANALYZE` on the system catalog tables to update the catalog table statistics.

> **Note** The system catalog table `pg_attribute` is usually the largest catalog table. If the `pg_attribute` table is significantly bloated, a `VACUUM FULL` operation on the table might require a significant amount of time and might need to be performed separately. The presence of both of these conditions indicate a significantly bloated `pg_attribute` table that might require a long `VACUUM FULL` time:

-   The `pg_attribute` table contains a large number of records.
-   The diagnostic message for `pg_attribute` is `significant amount of bloat` in the `gp_toolkit.gp_bloat_diag` view.

**Parent topic:** [System Monitoring and Maintenance](maintenance.html)

