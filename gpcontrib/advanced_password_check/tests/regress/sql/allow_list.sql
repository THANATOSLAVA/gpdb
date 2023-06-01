-- allow list for specific features are tested in other test files

\i ./sql/common.sql
SET advanced_password_check.password_max_age TO 0;
SET advanced_password_check.password_reuse_history TO 1;

CREATE ROLE dev_user WITH login password 'aaa';

-- Add 2 times to allow list for a user, remove once
SELECT advanced_password_check.manage_exception_list('add', 'dev_user', 'password_reuse_history');

\! echo "$(cat $(psql -d postgres -X -t -c 'show data_directory')/gp_pass_allowlist.json)"

-- expect to succeed, but there will not add duplicate user to allow list
SELECT advanced_password_check.manage_exception_list('add', 'dev_user', 'password_reuse_history');

-- expect to be the same as above
\! echo "$(cat $(psql -d postgres -X -t -c 'show data_directory')/gp_pass_allowlist.json)"

SELECT advanced_password_check.manage_exception_list('remove', 'dev_user', 'password_reuse_history');

-- expect empty
\! echo "$(cat $(psql -d postgres -X -t -c 'show data_directory')/gp_pass_allowlist.json)"

-- Add a user to allow list, remove twice
SELECT advanced_password_check.manage_exception_list('add', 'dev_user', 'password_reuse_history');

-- expect 1 role_id in allow list
\! echo "$(cat $(psql -d postgres -X -t -c 'show data_directory')/gp_pass_allowlist.json)"

SELECT advanced_password_check.manage_exception_list('remove', 'dev_user', 'password_reuse_history');

-- expect empty
\! echo "$(cat $(psql -d postgres -X -t -c 'show data_directory')/gp_pass_allowlist.json)"

SELECT advanced_password_check.manage_exception_list('remove', 'dev_user', 'password_reuse_history');

-- expect empty
\! echo "$(cat $(psql -d postgres -X -t -c 'show data_directory')/gp_pass_allowlist.json)"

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
select * from advanced_password_check.manage_exception_list('show', 'dev_user', 'all');

DROP ROLE if EXISTS dev_user;
