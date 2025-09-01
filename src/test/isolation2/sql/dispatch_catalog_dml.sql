-- start_matchsubs
-- m/\(cost=.*\)/
-- s/\(cost=.*\)//
--
-- m/localoid = '\d+'::oid/
-- s/localoid = '\d+'::oid/localoid = '<OID>'::oid/
-- end_matchsubs
-- turn off autostats so we don't run auto analyze
SET gp_autostats_mode = None;
-- Test catalog table modification across different scenarios
------------------------------------------------------------------------------
-- Scenario 1:
-- allow_system_table_mods = OFF, gp_dispatch_system_table_mods = OFF
-- Catalog modification should fail as `allow_system_table_mods` is disabled
------------------------------------------------------------------------------
CREATE TABLE catalog_dml_table(a int, b int, c int) DISTRIBUTED BY (a);
UPDATE gp_distribution_policy SET numsegments=2 WHERE localoid='catalog_dml_table'::regclass;

------------------------------------------------------------------------------
-- Scenario 2:
-- allow_system_table_mods = OFF, gp_dispatch_system_table_mods = ON
-- Catalog modification should fail as `allow_system_table_mods` is disabled
------------------------------------------------------------------------------
SET gp_dispatch_system_table_mods TO ON;
UPDATE gp_distribution_policy SET numsegments=2 WHERE localoid='catalog_dml_table'::regclass;

------------------------------------------------------------------------------------------------------
-- Scenario 3:
-- allow_system_table_mods = ON, gp_dispatch_system_table_mods = OFF - set on QD/QE in Utility mode
-- In Utility mode, catalog table updates should only occur on the specific segment
-- where the DML is executed
------------------------------------------------------------------------------------------------------
-1U: SET allow_system_table_mods TO ON;
-1U: BEGIN;
-1U: DELETE FROM gp_distribution_policy WHERE localoid = 'catalog_dml_table'::regclass;
-1U: SELECT policytype, numsegments FROM gp_distribution_policy WHERE localoid='catalog_dml_table'::regclass;
0U: SELECT policytype, numsegments FROM gp_distribution_policy WHERE localoid='catalog_dml_table'::regclass;
-1U: ROLLBACK;

0U: SET allow_system_table_mods TO ON;
0U: BEGIN;
0U: DELETE FROM gp_distribution_policy WHERE localoid = 'catalog_dml_table'::regclass;
0U: SELECT policytype, numsegments FROM gp_distribution_policy WHERE localoid='catalog_dml_table'::regclass;
-1U: SELECT policytype, numsegments FROM gp_distribution_policy WHERE localoid='catalog_dml_table'::regclass;
0U: ROLLBACK;

------------------------------------------------------------------------------------------------------
-- Scenario 4:
-- allow_system_table_mods = ON, gp_dispatch_system_table_mods = ON - set on QD/QE in Utility mode
-- In Utility mode, catalog table updates should only occur on the specific segment
-- where the DML is executed
------------------------------------------------------------------------------------------------------
-1U: SET gp_dispatch_system_table_mods TO ON;
-1U: BEGIN;
-1U: DELETE FROM gp_distribution_policy WHERE localoid = 'catalog_dml_table'::regclass;
-1U: SELECT policytype, numsegments FROM gp_distribution_policy WHERE localoid='catalog_dml_table'::regclass;
0U: SELECT policytype, numsegments FROM gp_distribution_policy WHERE localoid='catalog_dml_table'::regclass;
-1U: ROLLBACK;

0U: SET allow_system_table_mods TO ON;
0U: SET gp_dispatch_system_table_mods TO ON;
0U: BEGIN;
0U: DELETE FROM gp_distribution_policy WHERE localoid = 'catalog_dml_table'::regclass;
0U: SELECT policytype, numsegments FROM gp_distribution_policy WHERE localoid='catalog_dml_table'::regclass;
-1U: SELECT policytype, numsegments FROM gp_distribution_policy WHERE localoid='catalog_dml_table'::regclass;
0U: ROLLBACK;

-1Uq:
0Uq:
------------------------------------------------------------------------
-- Scenario 5	:
-- allow_system_table_mods = ON, gp_dispatch_system_table_mods = OFF
-- Catalog table should be updated on QD but not on QEs as the dispatch
-- GUC is disabled
------------------------------------------------------------------------
CREATE OR REPLACE VIEW gp_distribution_policy_all AS
SELECT gp_segment_id, numsegments FROM (
							SELECT -1 as gp_segment_id, numsegments, localoid
							FROM gp_distribution_policy
							UNION ALL
							SELECT gp_segment_id, numsegments, localoid
							FROM gp_dist_random('gp_distribution_policy')
						) AS all_segments
WHERE localoid = 'catalog_dml_table'::regclass ORDER BY gp_segment_id;

SET allow_system_table_mods TO ON;
SET gp_dispatch_system_table_mods TO OFF;
BEGIN;
-- Check plan with slice information
EXPLAIN ANALYZE UPDATE gp_distribution_policy SET numsegments=4 WHERE
		localoid='catalog_dml_table'::regclass;
UPDATE gp_distribution_policy SET numsegments=4 WHERE localoid='catalog_dml_table'::regclass;
SELECT * FROM gp_distribution_policy_all;
-- targeted update on segments shouldn't update segment's entry as dispatch guc is off
EXPLAIN ANALYZE UPDATE gp_distribution_policy SET numsegments=5 WHERE
	localoid='catalog_dml_table'::regclass AND gp_segment_id in (0,1);
UPDATE gp_distribution_policy SET numsegments=5 WHERE localoid='catalog_dml_table'::regclass AND gp_segment_id in (0,1);
SELECT * FROM gp_distribution_policy_all;

DELETE FROM gp_distribution_policy WHERE localoid = 'catalog_dml_table'::regclass;
SELECT * FROM gp_distribution_policy_all;

INSERT INTO gp_distribution_policy (
	localoid,
	policytype,
	numsegments,
	distkey,
	distclass
) VALUES (
		'catalog_dml_table'::regclass,
		'p',
		3,
		'1'::int2vector,
		'10054'::oidvector
);
SELECT * FROM gp_distribution_policy_all;
ROLLBACK;

------------------------------------------------------------------------
-- Scenario 6:
-- allow_system_table_mods = ON, gp_dispatch_system_table_mods = ON
-- Catalog table should be updated only on QEs as the dispatch
-- GUC is enabled
------------------------------------------------------------------------
SET gp_dispatch_system_table_mods TO ON;
BEGIN;
-- Check plan with slice information
EXPLAIN ANALYZE UPDATE gp_distribution_policy SET numsegments=6 WHERE
			localoid='catalog_dml_table'::regclass;
UPDATE gp_distribution_policy SET numsegments=6 WHERE localoid='catalog_dml_table'::regclass;
SELECT * FROM gp_distribution_policy_all;
EXPLAIN ANALYZE UPDATE gp_distribution_policy SET numsegments=7 WHERE
		localoid='catalog_dml_table'::regclass AND gp_segment_id in (0,1);
UPDATE gp_distribution_policy SET numsegments=7 WHERE localoid='catalog_dml_table'::regclass AND gp_segment_id in (0,1);
SELECT * FROM gp_distribution_policy_all;

DELETE FROM gp_distribution_policy WHERE localoid = 'catalog_dml_table'::regclass AND gp_segment_id = 0;
SELECT * FROM gp_distribution_policy_all;
DELETE FROM gp_distribution_policy WHERE localoid = 'catalog_dml_table'::regclass;
SELECT * FROM gp_distribution_policy_all;

INSERT INTO gp_distribution_policy (
	localoid,
	policytype,
	numsegments,
	distkey,
	distclass
) VALUES (
		'catalog_dml_table'::regclass,
		'p',
		3,
		'1'::int2vector,
		'10054'::oidvector
);
SELECT * FROM gp_distribution_policy_all;
ROLLBACK;
RESET gp_autostats_mode;
