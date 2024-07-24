-- this file is only ran when testing gpdb
-- The file tests/t/001_valid_until.pl with the same test cases is used
-- for postgres and can also be ran with gpdb

-- allow user to login with password locally
\! ./scripts/change_hba.sh dev_user

--start_ignore
\! gpconfig -c advanced_password_check.password_max_age -v 192
\! gpstop -a -u
--end_ignore

\i ./sql/common.sql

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

DROP ROLE IF EXISTS dev_user1;
DROP ROLE IF EXISTS dev_user;

-- (1) 'valid until' > password_max_age. expect to succeed
SELECT create_valid_until('dev_user1', 199);

-- (2) 'valid until' > password_max_age. expect to succeed. Also works for 'infinity'
DROP ROLE IF EXISTS dev_user1;
CREATE ROLE dev_user1 WITH LOGIN PASSWORD 'a' VALID UNTIL 'infinity';

-- (3) 'valid until' is within the required range. expect to succeed with a warning message
SELECT create_valid_until('dev_user', 190);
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
SELECT advanced_password_check.manage_exception_list('add', 'dev_user', 'password_max_age');

-- expect login succeed
\! PGPASSWORD=a psql -X -d postgres -U dev_user -c '\q'

-- remove from allowlist
SELECT advanced_password_check.manage_exception_list('remove', 'dev_user', 'password_max_age');

-- expect login failed
\! PGPASSWORD=a psql -X -d postgres -U dev_user -c '\q'

-- JSON file is corrupted. User can still login if authentication passed
select pg_file_write('gp_extensions/advanced_password_check/gp_password_expiration.json', '{xxx', true);
-- Another way to corrupt the file:
-- \! echo '{xxx' > $(ls -1 $(psql -d postgres -X -t -c 'show data_directory')/gp_extensions/advanced_password_check/gp_password_expiration.json)

-- expect login succeed. User can still login if authentication passed even if JSON file is corrupted
-- there will be warning in pg_log
\! PGPASSWORD=a psql -X -d postgres -U dev_user -c '\q'
-- expect login failed. User cannot login if authentication failed even if JSON file is corrupted
\! PGPASSWORD=b psql -X -d postgres -U dev_user -c '\q'
-- clean file
\! rm $(psql -d postgres -X -t -c 'show data_directory')/gp_extensions/advanced_password_check/gp_password_expiration.json 

\! ./scripts/change_hba.sh dev_user 1

-- (1) 'valid until' > password_max_age. expect to succeed
SELECT alter_valid_until('dev_user', 199, 'a');

-- (2) 'valid until' > password_max_age. expect to succeed. Also works for 'infinity'
ALTER ROLE dev_user WITH PASSWORD 'a' VALID UNTIL 'infinity';

-- (3) 'valid until' is within the required range. expect to succeed with a warning message
SELECT alter_valid_until('dev_user', 190, 'a');

-- (4) without 'valid until'. expect to succeed
-- If user changes his password,  the 'valid until' will be changed automatically
ALTER ROLE dev_user WITH PASSWORD 'bbb';

-- (5) Only change 'valid until'. Hook will not be run. expect to succeed
-- NOTE: Normal user does not have permission to change his 'valid until'
SELECT alter_valid_until('dev_user', 190, '');
SELECT alter_valid_until('dev_user', 199, '');

DROP ROLE dev_user;

SET advanced_password_check.password_max_age TO 0;

-- (1) 'valid until' is out of range, password_max_age feature is off. expect to succeed
DROP ROLE IF EXISTS dev_user1;
SELECT create_valid_until('dev_user1', 199);

-- (2) 'valid until' is within the required range, password_max_age feature is off. expect to succeed
SELECT create_valid_until('dev_user', 190);
DROP ROLE dev_user;

-- (3) without 'valid until', password_max_age feature is off. expect to succeed
CREATE ROLE dev_user WITH LOGIN PASSWORD 'a';

-- (1) 'valid until' is out of range, password_max_age feature is off. expect to succeed
SELECT alter_valid_until('dev_user', 199, 'a');

-- (2) 'valid until' is within the required range, password_max_age feature is off. expect to succeed
SELECT alter_valid_until('dev_user', 190, 'a');

-- (3) without 'valid until', password_max_age feature is off. expect to succeed
-- If user changes his password, 'valid until' will not be changed automatically
ALTER ROLE dev_user WITH PASSWORD 'bbb';

-- (4) Only change 'valid until'. Hook will not be run. expect to succeed
-- NOTE: Normal user does not have permission to change his 'valid until'
SELECT alter_valid_until('dev_user', 190, '');
SELECT alter_valid_until('dev_user', 199, '');

DROP ROLE IF EXISTS dev_user;
DROP ROLE IF EXISTS dev_user1;

--start_ignore
\! gpconfig -r advanced_password_check.password_max_age
--end_ignore

-- When the feature is disabled, CREATE ROLE will not insert to expiration JSON file
DROP ROLE if EXISTS dev_user;
CREATE ROLE dev_user WITH login password 'a';
-- expect empty
\! echo "$(cat $(psql -d postgres -X -t -c 'show data_directory')/gp_extensions/advanced_password_check/gp_password_expiration.json)"

-- When the feature is disabled,  ALTER ROLE will not update/insert the file
ALTER ROLE dev_user WITH password 'b';
-- expect empty
\! echo "$(cat $(psql -d postgres -X -t -c 'show data_directory')/gp_extensions/advanced_password_check/gp_password_expiration.json)"

DROP ROLE if EXISTS dev_user;
