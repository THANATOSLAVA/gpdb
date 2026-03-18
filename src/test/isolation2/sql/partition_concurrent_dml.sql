-- Test concurrent DML on child partitions when parent partition has a dropped column
--
-- When a partitioned table has a dropped column and a new partition is added
-- with no dropped column placeholder the tuple descriptors differ between the
-- parent and child. INSERT calls slot_get_partition() and UPDATE calls
-- checkPartitionUpdate() which both open the parent partition with
-- AccessShareLock to compare tuple descriptors. Verify that the AccessShareLock
-- does not block or deadlock between concurrent sessions operating on different
-- child partitions.

-- Create a partitioned table
DROP TABLE IF EXISTS part_dropped_col;
CREATE TABLE part_dropped_col (a int, to_drop text, part_key int, c text)
    DISTRIBUTED BY (a)
    PARTITION BY RANGE (part_key)
    (
        PARTITION p1 START (1) END (10),
        PARTITION p2 START (10) END (20)
    );
-- Drop a column "before" the partition key to create an attisdropped=true
-- placeholder in pg_attribute.
ALTER TABLE part_dropped_col DROP COLUMN to_drop;
-- Add a new partition "after" the column was dropped which lacks an
-- attisdropped=true placeholder in pg_attribute. The parent and child tuple
-- descriptor differ.
ALTER TABLE part_dropped_col ADD PARTITION p3 START (20) END (30);

-- Verify the child partition has a different number of physical columns
-- than the parent partition ensuring the parent-child attribute remapping
-- occurs.
SELECT c.relname,
       c.relnatts AS physical_cols
FROM pg_class c
WHERE c.relname IN ('part_dropped_col', 'part_dropped_col_1_prt_p3')
ORDER BY c.relname;

-- Insert into p1 some data for the below UPDATE to modify
INSERT INTO part_dropped_col_1_prt_p1 VALUES (1, 1, 'inserted_prt_p1');

-- Concurrently INSERT and UPDATE into different partitions to ensure neither
-- session blocks the other.
1: BEGIN;
1: INSERT INTO part_dropped_col_1_prt_p3 VALUES (2, 20, 'inserted_prt_p3');

2: BEGIN;
2: UPDATE part_dropped_col_1_prt_p1 SET c = 'updated_prt_p1' WHERE a = 1;

-- Both sessions should hold granted write locks on their respective partitions.
-- INSERT acquires RowExclusiveLock. UPDATE acquires ExclusiveLock when
-- gp_enable_global_deadlock_detector is off which is the default, or
-- RowExclusiveLock when GDD is on.
SELECT relation::regclass, mode, granted
FROM pg_locks
WHERE relation IN ('part_dropped_col_1_prt_p1'::regclass,
                   'part_dropped_col_1_prt_p3'::regclass)
  AND gp_segment_id = -1
  AND locktype = 'relation'
  AND mode IN ('RowExclusiveLock', 'ExclusiveLock')
ORDER BY relation::regclass::text;

-- Verify no lock should be waiting with granted = false
SELECT count(*) AS waiting_locks
FROM pg_locks
WHERE relation IN ('part_dropped_col_1_prt_p1'::regclass,
                   'part_dropped_col_1_prt_p3'::regclass)
  AND gp_segment_id = -1
  AND locktype = 'relation'
  AND granted = false;

1: COMMIT;
2: COMMIT;

-- Ensure INSERT and UPDATE effected the correct partitions
SELECT * FROM part_dropped_col_1_prt_p1 ORDER BY a;
SELECT * FROM part_dropped_col_1_prt_p2 ORDER BY a;
SELECT * FROM part_dropped_col_1_prt_p3 ORDER BY a;

-- Cleanup
DROP TABLE part_dropped_col;
