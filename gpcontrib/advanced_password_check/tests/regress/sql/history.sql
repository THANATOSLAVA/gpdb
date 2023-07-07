\i ./sql/common.sql
SET advanced_password_check.password_max_age TO 0;

SET advanced_password_check.special_chars to "!@#$%^&*()_+{}|<>?= ,;";
SET advanced_password_check.password_reuse_history TO 1;
SET advanced_password_check.password_reuse_days TO 10;

----------------------------------------------------------------------
-- MD5

-- CREATE ROLE with password will insert a new record to password_history
CREATE ROLE dev_user WITH login password 'aaa';

-- ALTER ROLE will also insert to password_history
ALTER ROLE dev_user WITH password 'bbb';

-- CREATE ROLE without password will NOT insert new record to password_history
CREATE ROLE dev_user1;

-- DROP ROLE will remove the corresponding password_history
-- In this case, removal won't happen. Because the user does not have password
DROP ROLE if EXISTS dev_user1;

-- expect to fail: use the same password as the most recently used password
ALTER ROLE dev_user WITH password 'bbb';

-- expect to succeed
ALTER ROLE dev_user WITH password 'ccc';

-- test for reuse_history feature
-- disable reuse_days
SET advanced_password_check.password_reuse_days TO 0;
SET advanced_password_check.password_reuse_history TO 3;
-- expect to succeed
ALTER ROLE dev_user WITH password 'ddd';
-- expect to fail. Cannot use the last 3 used passwords
ALTER ROLE dev_user WITH password 'bbb';
-- expect to fail. Cannot use the last 3 used passwords
ALTER ROLE dev_user WITH password 'ccc';
-- expect to succeed
ALTER ROLE dev_user WITH password 'aaa';

-- restore settings
SET advanced_password_check.password_reuse_history TO 1;
SET advanced_password_check.password_reuse_days TO 10;

-- expect to fail: cannot use the same password as the password used in the last 10 days
ALTER ROLE dev_user WITH password 'ddd';

SELECT advanced_password_check.change_user_pass_history('dev_user', 11);
-- expect to succeed
ALTER ROLE dev_user WITH password 'ddd';

-- DROP ROLE will remove the corresponding password_history
DROP ROLE if EXISTS dev_user;

-- Test Injection
-- expect to succeed
CREATE ROLE "SELECT * FROM pg_authid;" WITH PASSWORD 'select * from pg_authid;';

SET ROLE "SELECT * FROM pg_authid;";

-- expect to succeed
ALTER ROLE "SELECT * FROM pg_authid;" WITH password 'table pg_authid;';

RESET ROLE;
DROP ROLE "SELECT * FROM pg_authid;";

-- remove password history json file
\! echo $(basename $(ls -1 $(psql -d postgres -X -t -c "show data_directory")/gp_extensions/advanced_password_check/gp_password_history.json))
\! rm $(psql -d postgres -X -t -c "show data_directory")/gp_extensions/advanced_password_check/gp_password_history.json

CREATE ROLE dev_user WITH LOGIN PASSWORD 'aaa';
-- password history file will be created automatically
\! echo $(basename $(ls -1 $(psql -d postgres -X -t -c "show data_directory")/gp_extensions/advanced_password_check/gp_password_history.json))

-- JSON file is corrupted. User can still login if authentication passed
select pg_file_write('gp_extensions/advanced_password_check/gp_password_history.json', '{xxx', true);

-- expect succeed. User can still change password even if JSON file is corrupted. But there will be warning
ALTER ROLE dev_user WITH PASSWORD 'bbb';
-- clean file
\! rm $(psql -d postgres -X -t -c 'show data_directory')/gp_extensions/advanced_password_check/gp_password_history.json 

DROP ROLE if EXISTS dev_user;
----------------------------------------
-- test allowlist for feature_key_history_n
CREATE ROLE dev_user WITH login password 'bbb';

-- expect to fail: use the same password as the most recently used password
ALTER ROLE dev_user WITH password 'bbb';

-- add user to allowlist
SELECT advanced_password_check.manage_exception_list('add', 'dev_user', 'password_reuse_history');
SET advanced_password_check.password_reuse_days TO 0;

-- expect to succeed: user is in allowlist, so the check does not happen
ALTER ROLE dev_user WITH password 'bbb';

-- remove user from allowlist
SELECT advanced_password_check.manage_exception_list('remove', 'dev_user', 'password_reuse_history');
SET advanced_password_check.password_reuse_days TO 10;

-- expect to fail: use the same password as the most recently used password
ALTER ROLE dev_user WITH password 'bbb';

-- allow list file is corrupted.
select pg_file_write('gp_extensions/advanced_password_check/gp_password_allowlist.json', '{xxx', true);
-- expect failed since JSON file is corrupted
SELECT advanced_password_check.manage_exception_list('show', '', '');
-- clean file
\! rm $(psql -d postgres -X -t -c 'show data_directory')/gp_extensions/advanced_password_check/gp_password_allowlist.json 

DROP ROLE if EXISTS dev_user;

----------------------------------------
-- test allowlist for feature_key_password_reuse_days
CREATE ROLE dev_user WITH login password 'aaa';

-- expect to succeed
ALTER ROLE dev_user WITH password 'bbb';

-- expect to fail: cannot use the same password as the password used in the last 10 days
ALTER ROLE dev_user WITH password 'aaa';

-- add user to allowlist
SELECT advanced_password_check.manage_exception_list('add', 'dev_user', 'password_reuse_days');

-- expect to succeed: user is in allowlist, so the check does not happen
ALTER ROLE dev_user WITH password 'aaa';

-- remove user from allowlist
SELECT advanced_password_check.manage_exception_list('remove', 'dev_user', 'password_reuse_days');

-- expect to fail: cannot use the same password as the password used in the last 10 days
ALTER ROLE dev_user WITH password 'bbb';

DROP ROLE if EXISTS dev_user;
