-- Test views that reference a table with dropped columns
--
-- In the parse query tree, a view may reference columns that are not explicity
-- referenced in the query. If those columns are deleted, the view should still
-- work correctly.
--
-- ORCA maintains a mapping of Postgres objects to its own internal object
-- representation. This involves translations between the object types. In
-- translation, dropped columns has been a source of ire when not handled
-- correctly. This test excercises scenarios that had previously failed.

SET optimizer_trace_fallback=on;
DROP SCHEMA IF EXISTS qp_dropped_cols_views CASCADE;
CREATE SCHEMA qp_dropped_cols_views;
SET search_path=qp_dropped_cols_views,public;

CREATE TABLE table_with_dropped_col(date_col date, dropped_col int);
INSERT INTO table_with_dropped_col VALUES (date('2025-01-01'), 1), (date('2025-01-02'), 2);

-- Note VIEW does not explicitly reference the dropped column (dropped_col).
CREATE OR REPLACE VIEW view_using_table_with_dropped_col AS
SELECT a.date_col AS ref_date FROM table_with_dropped_col a
                              JOIN (SELECT 1) q ON 1 = 1
                              JOIN table_with_dropped_col st ON 1 = 1;

-- Before the column is dropped everything should work normally.
EXPLAIN SELECT * FROM view_using_table_with_dropped_col;
SELECT * FROM view_using_table_with_dropped_col;

ALTER TABLE table_with_dropped_col DROP COLUMN dropped_col;

-- After the column is dropped everything should continue to work even though
-- the parse query tree may still hold references to the dropped column.
EXPLAIN SELECT * FROM view_using_table_with_dropped_col;
SELECT * FROM view_using_table_with_dropped_col;

CREATE OR REPLACE VIEW view_using_table_with_dropped_col AS
SELECT a.date_col AS ref_date FROM table_with_dropped_col a
                              JOIN (SELECT 1) q ON 1 = 1
                              JOIN table_with_dropped_col st ON 1 = 1;

-- After re-creating the view, everything should continue to work. The parse
-- query tree should not hold any references to the dropped column anymore.
EXPLAIN SELECT * FROM view_using_table_with_dropped_col;
SELECT * FROM view_using_table_with_dropped_col;

RESET optimizer_trace_fallback;
RESET search_path;
