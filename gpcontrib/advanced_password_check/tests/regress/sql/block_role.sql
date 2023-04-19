-- block user only by rolename

\i ./sql/common.sql
SET advanced_password_check.enable_max_exp_days TO OFF;
SET advanced_password_check.enable_check_latest_password TO OFF;
SET advanced_password_check.enable_check_used_within_days TO OFF;

-- allow user to login with password locally
\! ./scripts/change_hba.sh advanced_password_check_test_block_user

--start_ignore
\! gpconfig -c advanced_password_check.enable_max_login_attempts -v ON
\! gpconfig -c advanced_password_check.max_login_attempts -v 3
\! gpconfig -c advanced_password_check.enable_max_login_attempts_role_only -v ON

\! gpstop -au
--end_ignore

CREATE ROLE advanced_password_check_test_block_user WITH login password 'a';

\! psql -X -c 'show advanced_password_check.max_login_attempts;' -d contrib_regression

-- expect to fail
\! PGPASSWORD=b psql -X -U advanced_password_check_test_block_user -d contrib_regression
\! PGPASSWORD=b psql -X -U advanced_password_check_test_block_user -d contrib_regression
-- expect to fail and user is blocked
\! PGPASSWORD=b psql -X -U advanced_password_check_test_block_user -d contrib_regression

-- expect to fail. error message: user is blocked
\! PGPASSWORD=a psql -X -U advanced_password_check_test_block_user -d contrib_regression

-- add user to allowlist
SELECT advanced_password_check.allow_user_block_role('advanced_password_check_test_block_user');
-- expect to succeed. User is in allowlist
\! PGPASSWORD=a psql -X -U advanced_password_check_test_block_user -d contrib_regression -c '\q'

-- remove user from allowlist
SELECT advanced_password_check.deny_user_block_role('advanced_password_check_test_block_user');
-- expect to fail. error message: user is blocked
\! PGPASSWORD=a psql -X -U advanced_password_check_test_block_user -d contrib_regression

-- turn off GUC enable_max_login_attempts
--start_ignore
\! gpconfig -c advanced_password_check.enable_max_login_attempts -v OFF
\! gpstop -au
--end_ignore

-- expect to succeed. Because GUC enable_max_login_attempts is off
\! PGPASSWORD=a psql -X -U advanced_password_check_test_block_user -d contrib_regression -c '\q'

-- turn on GUC enable_max_login_attempts
--start_ignore
\! gpconfig -c advanced_password_check.enable_max_login_attempts -v ON
\! gpstop -au
--end_ignore

-- expect to fail. error message: user is blocked
\! PGPASSWORD=a psql -X -U advanced_password_check_test_block_user -d contrib_regression

-- unblock user
SELECT advanced_password_check.unblock_account('advanced_password_check_test_block_user', '', 2);
-- expect to succeed
\! PGPASSWORD=a psql -X -U advanced_password_check_test_block_user -d contrib_regression -c '\q'

-- expect to fail
\! PGPASSWORD=b psql -X -U advanced_password_check_test_block_user -d contrib_regression
\! PGPASSWORD=b psql -X -U advanced_password_check_test_block_user -d contrib_regression
-- expect to have 2 records in the events array
\! cat $(psql -d postgres -X -t -c "show data_directory")/pg_login_events.json
-- expect to succeed
\! PGPASSWORD=a psql -X -U advanced_password_check_test_block_user -d contrib_regression -c '\q'
-- expect to be empty file
\! cat $(psql -d postgres -X -t -c "show data_directory")/pg_login_events.json

-- expect to fail
\! PGPASSWORD=b psql -X -U advanced_password_check_test_block_user -d contrib_regression
\! PGPASSWORD=b psql -X -U advanced_password_check_test_block_user -d contrib_regression

DROP ROLE if EXISTS advanced_password_check_test_block_user;

-- -- restore pb_hba.conf file
\! ./scripts/change_hba.sh advanced_password_check_test_block_user remove

--start_ignore
\! gpconfig -r advanced_password_check.enable_max_login_attempts
\! gpconfig -r advanced_password_check.max_login_attempts
\! gpconfig -r advanced_password_check.enable_max_login_attempts_role_only

\! gpstop -au
--end_ignore
