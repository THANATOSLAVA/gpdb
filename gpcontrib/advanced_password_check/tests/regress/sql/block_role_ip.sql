-- block user by role_name and IP

\i ./sql/common.sql
SET advanced_password_check.enable_max_exp_days TO OFF;

SET advanced_password_check.enable_check_latest_password TO OFF;
SET advanced_password_check.enable_check_used_within_days TO OFF;

-- allow user to login with password locally
\! ./scripts/change_hba.sh advanced_password_check_test_block_user

--start_ignore
\! gpconfig -c advanced_password_check.enable_max_login_attempts -v ON
\! gpconfig -c advanced_password_check.max_login_attempts -v 3
\! gpconfig -c advanced_password_check.enable_max_login_attempts_role_only -v OFF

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
\! PGPASSWORD=b psql -X -U advanced_password_check_test_block_user -d contrib_regression

-- unblock user
SELECT advanced_password_check.unblock_account('advanced_password_check_test_block_user', '[local]', 1);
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
