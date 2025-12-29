-- The file tests/t/003_allow_list.pl with the same test cases is used
-- for postgres and can also be ran with gpdb

-- allow list for specific features are tested in other test files

\i ./sql/common.sql
SET advanced_password_check.password_max_age TO 0;
SET advanced_password_check.password_reuse_history TO 1;

CREATE ROLE dev_user WITH login password 'aaa';

-- expect feature_key not found error
SELECT advanced_password_check.manage_exception_list('remove', 'dev_user', 'unknown');

-- expect 0 row for dev_user
select role_name, exception_type from advanced_password_check.manage_exception_list('show', 'dev_user', 'password_reuse_history');
select advanced_password_check.manage_exception_list('add', 'dev_user', 'password_reuse_history');
-- expect 1 row for dev_user
select role_name, exception_type from advanced_password_check.manage_exception_list('show', 'dev_user', 'password_reuse_history');
select advanced_password_check.manage_exception_list('remove', 'dev_user', 'password_reuse_history');
select advanced_password_check.manage_exception_list('add', 'dev_user', 'password_reuse_history');
select advanced_password_check.manage_exception_list('add', 'dev_user', 'password_reuse_days');
-- expect 2 rows for dev_user
select role_name, exception_type from advanced_password_check.manage_exception_list('show', 'dev_user', '') order by exception_type;

-- create a new user
CREATE ROLE dev_user2 WITH login password 'aaa';
select advanced_password_check.manage_exception_list('add', 'dev_user2', 'password_max_age');
select advanced_password_check.manage_exception_list('add', 'dev_user2', 'password_login_attempts');
select advanced_password_check.manage_exception_list('add', 'dev_user2', 'password_reuse_days');

-- expect 2 rows for dev_user, 3 rows for dev_user2
select role_name, exception_type from advanced_password_check.manage_exception_list('show', '', '') order by role_name, exception_type;
-- expect 2 rows for dev_user, 3 rows for dev_user2
select role_name, exception_type from advanced_password_check.manage_exception_list('show', '', '') order by role_name, exception_type;

-- expect 1 row for each user
select role_name, exception_type from advanced_password_check.manage_exception_list('show', '', 'password_reuse_days');

-- expect error
select * from advanced_password_check.manage_exception_list('add', '', 'password_reuse_days');
-- expect error
select * from advanced_password_check.manage_exception_list('remove', '', 'password_reuse_days');

DROP ROLE if EXISTS dev_user;
DROP ROLE if EXISTS dev_user2;

-- expect empty
select role_name, exception_type from advanced_password_check.manage_exception_list('show', '', '');
