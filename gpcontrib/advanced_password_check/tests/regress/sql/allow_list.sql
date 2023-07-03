-- allow list for specific features are tested in other test files

\i ./sql/common.sql
SET advanced_password_check.password_max_age TO 0;
SET advanced_password_check.password_reuse_history TO 1;

CREATE ROLE dev_user WITH login password 'aaa';

-- Add 2 times to allow list for a user, remove once
SELECT advanced_password_check.manage_exception_list('add', 'dev_user', 'password_reuse_history');

\! echo "$(cat $(psql -d postgres -X -t -c 'show data_directory')/gp_extensions/advanced_password_check/gp_password_allowlist.json)"

-- expect to succeed, but there will not add duplicate user to allow list
SELECT advanced_password_check.manage_exception_list('add', 'dev_user', 'password_reuse_history');

-- expect to be the same as above
\! echo "$(cat $(psql -d postgres -X -t -c 'show data_directory')/gp_extensions/advanced_password_check/gp_password_allowlist.json)"

SELECT advanced_password_check.manage_exception_list('remove', 'dev_user', 'password_reuse_history');

-- expect empty
\! echo "$(cat $(psql -d postgres -X -t -c 'show data_directory')/gp_extensions/advanced_password_check/gp_password_allowlist.json)"

-- Add a user to allow list, remove twice
SELECT advanced_password_check.manage_exception_list('add', 'dev_user', 'password_reuse_history');

-- expect 1 role_id in allow list
\! echo "$(cat $(psql -d postgres -X -t -c 'show data_directory')/gp_extensions/advanced_password_check/gp_password_allowlist.json)"

SELECT advanced_password_check.manage_exception_list('remove', 'dev_user', 'password_reuse_history');

-- expect empty
\! echo "$(cat $(psql -d postgres -X -t -c 'show data_directory')/gp_extensions/advanced_password_check/gp_password_allowlist.json)"

SELECT advanced_password_check.manage_exception_list('remove', 'dev_user', 'password_reuse_history');

-- expect empty
\! echo "$(cat $(psql -d postgres -X -t -c 'show data_directory')/gp_extensions/advanced_password_check/gp_password_allowlist.json)"

-- expect feature_key not found error
SELECT advanced_password_check.manage_exception_list('remove', 'dev_user', 'unknown');

-- expect 0 row for dev_user
select * from advanced_password_check.manage_exception_list('show', 'dev_user', 'password_reuse_history');
select advanced_password_check.manage_exception_list('add', 'dev_user', 'password_reuse_history');
-- expect 1 row for dev_user
select * from advanced_password_check.manage_exception_list('show', 'dev_user', 'password_reuse_history');
select advanced_password_check.manage_exception_list('remove', 'dev_user', 'password_reuse_history');
select advanced_password_check.manage_exception_list('add', 'dev_user', 'password_reuse_history');
select advanced_password_check.manage_exception_list('add', 'dev_user', 'password_reuse_days');
-- expect 2 rows for dev_user
select * from advanced_password_check.manage_exception_list('show', 'dev_user', '');

-- create a new user
CREATE ROLE dev_user2 WITH login password 'aaa';
select advanced_password_check.manage_exception_list('add', 'dev_user2', 'password_max_age');
select advanced_password_check.manage_exception_list('add', 'dev_user2', 'password_login_attempts');
select advanced_password_check.manage_exception_list('add', 'dev_user2', 'password_reuse_days');

-- expect 2 rows for dev_user, 3 rows for dev_user2
select * from advanced_password_check.manage_exception_list('show', '', '');
-- expect 2 rows for dev_user, 3 rows for dev_user2
select * from advanced_password_check.manage_exception_list('show', '', '');

-- expect 1 row for each user
select * from advanced_password_check.manage_exception_list('show', '', 'password_reuse_days');

-- expect error
select * from advanced_password_check.manage_exception_list('add', '', 'password_reuse_days');
-- expect error
select * from advanced_password_check.manage_exception_list('remove', '', 'password_reuse_days');

DROP ROLE if EXISTS dev_user;
DROP ROLE if EXISTS dev_user2;

-- expect empty
select * from advanced_password_check.manage_exception_list('show', '', '');
