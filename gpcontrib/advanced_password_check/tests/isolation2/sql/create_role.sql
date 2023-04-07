1: SET advanced_password_check.restrict_lower TO false;
1: SET advanced_password_check.restrict_upper TO false;
1: SET advanced_password_check.restrict_numbers TO false;
1: SET advanced_password_check.minimum_length TO 1;
1: SET advanced_password_check.maximum_length TO 100;
1: SET advanced_password_check.restrict_special TO FALSE;
1: SET advanced_password_check.enable_max_exp_days TO OFF;
1: SET advanced_password_check.enable_check_latest_password TO ON;
1: SET advanced_password_check.enable_check_used_within_days TO ON;
1: SET advanced_password_check.used_within_days TO 10;

2: SET advanced_password_check.restrict_lower TO false;
2: SET advanced_password_check.restrict_upper TO false;
2: SET advanced_password_check.restrict_numbers TO false;
2: SET advanced_password_check.minimum_length TO 1;
2: SET advanced_password_check.maximum_length TO 100;
2: SET advanced_password_check.restrict_special TO FALSE;
2: SET advanced_password_check.enable_max_exp_days TO OFF;
2: SET advanced_password_check.enable_check_latest_password TO ON;
2: SET advanced_password_check.enable_check_used_within_days TO ON;
2: SET advanced_password_check.used_within_days TO 10;

SELECT gp_inject_fault_infinite('object_access_hook_authid', 'suspend', dbid)
  FROM gp_segment_configuration WHERE role='p' AND content=-1;

1: BEGIN;
1&: CREATE ROLE apc_usr1 WITH LOGIN PASSWORD 'aaa';

SELECT gp_wait_until_triggered_fault('object_access_hook_authid', 1, dbid)
  FROM gp_segment_configuration WHERE role='p' AND content=-1;

2: BEGIN;

2&: CREATE ROLE apc_usr2 WITH LOGIN PASSWORD 'bbb';

SELECT gp_inject_fault_infinite('object_access_hook_authid', 'reset', dbid)
  FROM gp_segment_configuration WHERE role='p' AND content=-1;

1<:
2<:

-- there should be only 1 record for apc_usr1
2: COMMIT;
1: COMMIT;

-- 2 records for apc_usr1 and apc_usr2

DROP ROLE apc_usr1;

-- apc_usr2 left

DROP ROLE apc_usr2;

SET advanced_password_check.restrict_lower TO false;
SET advanced_password_check.restrict_upper TO false;
SET advanced_password_check.restrict_numbers TO false;
SET advanced_password_check.minimum_length TO 1;
SET advanced_password_check.maximum_length TO 100;
SET advanced_password_check.restrict_special TO FALSE;
SET advanced_password_check.enable_max_exp_days TO OFF;
SET advanced_password_check.enable_check_latest_password TO ON;
SET advanced_password_check.enable_check_used_within_days TO ON;
SET advanced_password_check.used_within_days TO 10;

-- make sure rolpassword for apc_usr1 and apc_usr2 are the same as above
CREATE ROLE apc_usr1 WITH LOGIN PASSWORD 'aaa';
DROP ROLE apc_usr1;

CREATE ROLE apc_usr2 WITH LOGIN PASSWORD 'bbb';
DROP ROLE apc_usr2;
