-- allow list for specific features are tested in other test files

SET advanced_password_check.restrict_lower TO false;
SET advanced_password_check.restrict_upper TO false;
SET advanced_password_check.restrict_numbers TO false;
SET advanced_password_check.minimum_length TO 1;
SET advanced_password_check.maximum_length TO 100;
SET advanced_password_check.restrict_special TO FALSE;
SET advanced_password_check.enable_max_exp_days TO OFF;

SET advanced_password_check.enable_check_latest_password TO ON;\
SET advanced_password_check.special_chars to "!@#$%^&*()_+{}|<>?= ,;";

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
\! cat $(psql -d postgres -X -t -c "show data_directory")/pg_pass_allowlist.json

DROP ROLE if EXISTS dev_user;
