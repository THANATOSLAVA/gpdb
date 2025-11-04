\i ./sql/common.sql
SET advanced_password_check.password_max_age TO 0;

SET advanced_password_check.password_reuse_history TO 1;
SET advanced_password_check.password_reuse_days TO 10;

--- test for normal user
--- current_user should be restored

-- CREATE ROLE with password will insert a new record to password_history
CREATE ROLE normal_user WITH login password 'aaa';

SET ROLE normal_user;

-- current_user should be normal_user
SELECT CURRENT_USER;

-- expect to succeed: user can change his own password
ALTER ROLE normal_user WITH password 'bbb';

-- current_user should be normal_user
SELECT CURRENT_USER;

-- expect to fail: use the same password as the most recently used password
ALTER ROLE normal_user WITH password 'bbb';

-- current_user should be normal_user
SELECT CURRENT_USER;

-- expect to succeed
ALTER ROLE normal_user WITH password 'ccc';

-- expect to fail: cannot use the same password as the password used in the last 10 days
ALTER ROLE normal_user WITH password 'bbb';

-- expect to succeed: skip verify when password is not a plaintext
ALTER ROLE normal_user WITH password 'md53a8985f656e94086b9dcabdcb3e30239';
ALTER ROLE normal_user WITH password 'md53a8985f656e94086b9dcabdcb3e30239';

-- current_user should be normal_user
SELECT CURRENT_USER;

RESET ROLE;

-- DROP ROLE will remove the corresponding password_history
DROP ROLE IF EXISTS normal_user;
