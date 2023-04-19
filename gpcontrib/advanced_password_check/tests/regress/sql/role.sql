\i ./sql/common.sql

SET advanced_password_check.enable_check_latest_password TO ON;
SET advanced_password_check.enable_check_used_within_days TO ON;
SET advanced_password_check.used_within_days TO 10;

--- test for normal user
--- current_user should be restored

-- CREATE ROLE with password will insert a new record to password_history
CREATE ROLE normal_user WITH login password 'aaa';

SET ROLE normal_user;

-- current_user should be normal_user
SELECT SESSION_USER, CURRENT_USER;

-- current_user should be normal_user
SELECT SESSION_USER, CURRENT_USER;

-- expect to succeed: user can change his own password
ALTER ROLE normal_user WITH password 'bbb';

-- current_user should be normal_user
SELECT SESSION_USER, CURRENT_USER;

-- expect to fail: use the same password as the most recently used password
ALTER ROLE normal_user WITH password 'bbb';

-- current_user should be normal_user
SELECT SESSION_USER, CURRENT_USER;

-- expect to succeed
ALTER ROLE normal_user WITH password 'ccc';

-- expect to fail: cannot use the same password as the password used in the last 10 days
ALTER ROLE normal_user WITH password 'bbb';

-- current_user should be normal_user
SELECT SESSION_USER, CURRENT_USER;

RESET ROLE;

-- DROP ROLE will remove the corresponding password_history
DROP ROLE IF EXISTS normal_user;
