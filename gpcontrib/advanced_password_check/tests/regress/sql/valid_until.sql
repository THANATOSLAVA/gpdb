-- allow user to login with password locally
\! ./scripts/change_hba.sh dev_user

--start_ignore
\! gpconfig -c advanced_password_check.max_exp_days -v 10
\! gpconfig -c advanced_password_check.enable_max_exp_days -v ON
\! gpstop -au
--end_ignore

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
	EXECUTE format('CREATE ROLE %I WITH login password ''a'' valid until %L', name, ts);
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
-- user will expire tomorrow
SELECT advanced_password_check.change_expiration_for_user('dev_user', -1);

-- expect login succeed
-- NOTE: "-c '\q'" is used to prevent psql to enter REPL
\! PGPASSWORD=a psql -X -d postgres -U dev_user -c '\q';

-- user expired yesterday
SELECT advanced_password_check.change_expiration_for_user('dev_user', 1);

-- expect login failed
\! PGPASSWORD=a psql -X -d postgres -U dev_user -c '\q'

-- Add to allowlist
SELECT advanced_password_check.allow_user_password_expiration('dev_user');

-- expect login succeed
\! PGPASSWORD=a psql -X -d postgres -U dev_user -c '\q'

-- remove from allowlist
SELECT advanced_password_check.deny_user_password_expiration('dev_user');

-- expect login failed
\! PGPASSWORD=a psql -X -d postgres -U dev_user -c '\q'

\! ./scripts/change_hba.sh dev_user 1

-- (1) 'valid until' is out of range. expect to fail
SELECT alter_valid_until('dev_user', 12, 'a');

-- (2) 'valid until' is within the required range. expect to succeed
SELECT alter_valid_until('dev_user', 9, 'a');

-- (3) without 'valid until'. expect to succeed
-- If user changes his password,  the 'valid until' will be changed automatically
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
CREATE ROLE dev_user WITH LOGIN PASSWORD 'a';

-- (1) 'valid until' is out of range, enable_max_exp_days is off. expect to succeed
SELECT alter_valid_until('dev_user', 12, 'a');

-- (2) 'valid until' is within the required range, enable_max_exp_days is off. expect to succeed
SELECT alter_valid_until('dev_user', 9, 'a');

-- (3) without 'valid until', enable_max_exp_days is off. expect to succeed
-- If user changes his password, 'valid until' will not be changed automatically
ALTER ROLE dev_user WITH PASSWORD 'bbb';

-- (4) Only change 'valid until'. Hook will not be run. expect to succeed
-- NOTE: Normal user does not have permission to change his 'valid until'
SELECT alter_valid_until('dev_user', 9, '');
SELECT alter_valid_until('dev_user', 12, '');

DROP ROLE IF EXISTS dev_user;
DROP ROLE IF EXISTS dev_user_fail;

--start_ignore
\! gpconfig -r advanced_password_check.max_exp_days
\! gpconfig -r advanced_password_check.enable_max_exp_days
--end_ignore
