-- allow list for specific features are tested in other test files

\i ./sql/common.sql
SET advanced_password_check.password_max_age TO 0;
SET advanced_password_check.enable_check_latest_password TO ON;

CREATE ROLE dev_user WITH login password 'aaa';

-- Add 2 times to allow list for a user, remove once
SELECT advanced_password_check.allow_user_latest_password('dev_user');

\! cat $(psql -d postgres -X -t -c "show data_directory")/pg_pass_allowlist.json

-- expect to succeed, but there will not add duplicate user to allow list
SELECT advanced_password_check.allow_user_latest_password('dev_user');

-- expect to be the same as above
\! cat $(psql -d postgres -X -t -c "show data_directory")/pg_pass_allowlist.json

SELECT advanced_password_check.deny_user_latest_password('dev_user');

-- expect empty
\! cat $(psql -d postgres -X -t -c "show data_directory")/pg_pass_allowlist.json

-- Add a user to allow list, remove twice
SELECT advanced_password_check.allow_user_latest_password('dev_user');

-- expect 1 role_id in allow list
\! cat $(psql -d postgres -X -t -c "show data_directory")/pg_pass_allowlist.json

SELECT advanced_password_check.deny_user_latest_password('dev_user');

-- expect empty
\! cat $(psql -d postgres -X -t -c "show data_directory")/pg_pass_allowlist.json

SELECT advanced_password_check.deny_user_latest_password('dev_user');

-- expect empty
\! echo "$(cat $(psql -d postgres -X -t -c 'show data_directory')/pg_pass_allowlist.json)"

-- expect feature_key not found error
SELECT advanced_password_check.alter_allow_list('remove', 'dev_user', 'unknown');

DROP ROLE if EXISTS dev_user;
