-- This test ensures that the COPY optimization to skip WAL generation does
-- not blow up, and that we take steps to sync the table relfiles to disk. An
-- easy way to trigger the optimization is to create the table and then COPY
-- FROM in the same transaction.

-- Heap

SELECT gp_inject_fault('heap_sync_heap_table', 'skip', dbid)
    FROM gp_segment_configuration WHERE role = 'p' and content != -1;
BEGIN;
CREATE TABLE copy_minimal_heap(i int) DISTRIBUTED REPLICATED;
COPY copy_minimal_heap FROM PROGRAM 'seq 1 3';
COMMIT;
SELECT gp_wait_until_triggered_fault('heap_sync_heap_table', 1, dbid)
    FROM gp_segment_configuration where role='p' and content != -1;
SELECT gp_inject_fault('heap_sync_heap_table', 'reset', dbid)
    FROM gp_segment_configuration WHERE role = 'p' and content != -1;

-- AO

SELECT gp_inject_fault('AppendOnlyStorageWrite_FlushAndCloseFile', 'skip', dbid)
    FROM gp_segment_configuration WHERE role = 'p' and content != -1;
BEGIN;
CREATE TABLE copy_minimal_ao(i int) WITH (appendonly = true) DISTRIBUTED REPLICATED;
COPY copy_minimal_ao FROM PROGRAM 'seq 1 3';
COMMIT;
SELECT gp_wait_until_triggered_fault('AppendOnlyStorageWrite_FlushAndCloseFile', 1, dbid)
    FROM gp_segment_configuration where role='p' and content != -1;
SELECT gp_inject_fault('AppendOnlyStorageWrite_FlushAndCloseFile', 'reset', dbid)
    FROM gp_segment_configuration WHERE role = 'p' and content != -1;

-- CO

SELECT gp_inject_fault('AppendOnlyStorageWrite_FlushAndCloseFile', 'skip', dbid)
    FROM gp_segment_configuration WHERE role = 'p' and content != -1;
BEGIN;
CREATE TABLE copy_minimal_co(i int) WITH (appendonly = true, orientation = column) DISTRIBUTED REPLICATED;
COPY copy_minimal_co FROM PROGRAM 'seq 1 3';
COMMIT;
SELECT gp_wait_until_triggered_fault('AppendOnlyStorageWrite_FlushAndCloseFile', 1, dbid)
    FROM gp_segment_configuration where role='p' and content != -1;
SELECT gp_inject_fault('AppendOnlyStorageWrite_FlushAndCloseFile', 'reset', dbid)
    FROM gp_segment_configuration WHERE role = 'p' and content != -1;
