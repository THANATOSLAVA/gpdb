SET advanced_password_check.restrict_lower TO false;
SET advanced_password_check.restrict_upper TO false;
SET advanced_password_check.restrict_numbers TO false;
SET advanced_password_check.minimum_length TO 1;
SET advanced_password_check.maximum_length TO 100;
SET advanced_password_check.restrict_special TO FALSE;

SET advanced_password_check.max_exp_days TO 10;
SET advanced_password_check.enable_max_exp_days TO on;

CREATE OR replace FUNCTION create_valid_until(name TEXT, n INTEGER)
  RETURNS void
  LANGUAGE plpgsql
AS
$$
  DECLARE
	ts TIMESTAMP := now() + format('%s days', n)::interval;
  BEGIN
	EXECUTE format('CREATE ROLE %I WITH login password ''aaa'' valid until %L', name, ts);
  END;
$$;

CREATE OR replace FUNCTION alter_valid_until(name TEXT, n INTEGER, pass TEXT)
  RETURNS void
  LANGUAGE plpgsql
AS
$$
  DECLARE
	stmt TEXT;
	ts TIMESTAMP := now() + format('%s days', n)::INTERVAL;
  BEGIN
	IF LENGTH(pass) > 0 THEN
	  stmt := format('ALTER ROLE %I WITH PASSWORD %L VALID UNTIL %L', name, pass, ts);
	ELSE
	  stmt := format('ALTER ROLE %I WITH VALID UNTIL %L', name, ts);
	END IF;
	EXECUTE stmt;
  END;
$$;

DROP ROLE IF EXISTS dev_user_fail;
DROP ROLE IF EXISTS dev_user;

-- (1) 'valid until' is out of range. expect to fail
SELECT create_valid_until('dev_user_fail', 12);

-- (2) 'valid until' is within the required range. expect to succeed
SELECT create_valid_until('dev_user', 9);

-- (3) without 'valid until'. expect to fail
CREATE ROLE dev_user_fail WITH LOGIN PASSWORD 'aaa';

-- (1) 'valid until' is out of range. expect to fail
SELECT alter_valid_until('dev_user', 12, 'aaa');

-- (2) 'valid until' is within the required range. expect to succeed
SELECT alter_valid_until('dev_user', 9, 'aaa');

-- (3) without 'valid until'. expect to succeed
-- TODO If user changes his password, should the 'valid until' be changed automatically?
-- This is ok for now. Only changes password, but 'valid until' remains unchanged
ALTER ROLE dev_user WITH PASSWORD 'bbb';

-- (4) Only change 'valid until'. Hook will not be run. expect to succeed
-- NOTE: Normal user does not have permission to change his 'valid until'
SELECT alter_valid_until('dev_user', 9, '');
SELECT alter_valid_until('dev_user', 12, '');

DROP ROLE dev_user;

SET advanced_password_check.enable_max_exp_days TO off;

-- (1) 'valid until' is out of range, enable_max_exp_days is off. expect to succeed
SELECT create_valid_until('dev_user_fail', 12);

-- (2) 'valid until' is within the required range, enable_max_exp_days is off. expect to succeed
SELECT create_valid_until('dev_user', 9);
DROP ROLE dev_user;

-- (3) without 'valid until', enable_max_exp_days is off. expect to succeed
CREATE ROLE dev_user WITH LOGIN PASSWORD 'aaa';

-- (1) 'valid until' is out of range, enable_max_exp_days is off. expect to succeed
SELECT alter_valid_until('dev_user', 12, 'aaa');

-- (2) 'valid until' is within the required range, enable_max_exp_days is off. expect to succeed
SELECT alter_valid_until('dev_user', 9, 'aaa');

-- (3) without 'valid until', enable_max_exp_days is off. expect to succeed
-- TODO If user changes his password, does the 'valid until' be changed automatically?
-- This is ok for now. Only changes password, but 'valid until' remains unchanged
ALTER ROLE dev_user WITH PASSWORD 'bbb';

-- (4) Only change 'valid until'. Hook will not be run. expect to succeed
-- NOTE: Normal user does not have permission to change his 'valid until'
SELECT alter_valid_until('dev_user', 9, '');
SELECT alter_valid_until('dev_user', 12, '');

DROP ROLE IF EXISTS dev_user;
DROP ROLE IF EXISTS dev_user_fail;
