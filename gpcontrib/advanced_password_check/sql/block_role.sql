-- this file is only ran when testing gpdb
-- The file tests/t/002_block_role.pl with the same test cases is used
-- for postgres and can also be ran with gpdb

-- block user only by rolename

\i ./sql/common.sql
SET advanced_password_check.password_max_age TO 0;
SET advanced_password_check.password_reuse_history TO 0;

-- allow user to login with password locally
\! ./scripts/change_hba.sh advanced_password_check_test_block_user

--start_ignore
\! gpconfig -c advanced_password_check.password_login_attempts -v 3

\! gpstop -a -u
--end_ignore

DROP ROLE IF EXISTS advanced_password_check_test_block_user;
CREATE ROLE advanced_password_check_test_block_user WITH login password 'a';

\! psql -X -c 'show advanced_password_check.password_login_attempts;' -d contrib_regression

-- expect to fail
\! PGPASSWORD=b psql -X -U advanced_password_check_test_block_user -d contrib_regression
\! PGPASSWORD=b psql -X -U advanced_password_check_test_block_user -d contrib_regression
-- expect to fail and user is blocked
\! PGPASSWORD=b psql -X -U advanced_password_check_test_block_user -d contrib_regression

-- expect to fail. error message: user is blocked
\! PGPASSWORD=a psql -X -U advanced_password_check_test_block_user -d contrib_regression

-- add user to allowlist
SELECT advanced_password_check.manage_exception_list('add', 'advanced_password_check_test_block_user', 'password_login_attempts');
-- expect to succeed. User is in allowlist
\! PGPASSWORD=a psql -X -U advanced_password_check_test_block_user -d contrib_regression -c '\q'

-- remove user from allowlist
SELECT advanced_password_check.manage_exception_list('remove', 'advanced_password_check_test_block_user', 'password_login_attempts');
-- expect to fail. error message: user is blocked
\! PGPASSWORD=a psql -X -U advanced_password_check_test_block_user -d contrib_regression

-- turn off feature password_login_attempts
--start_ignore
\! gpconfig -c advanced_password_check.password_login_attempts -v 0
\! gpstop -a -u
--end_ignore

-- expect to succeed. Because feature password_login_attempts is off
\! PGPASSWORD=a psql -X -U advanced_password_check_test_block_user -d contrib_regression -c '\q'

-- turn on feature password_login_attempts
--start_ignore
\! gpconfig -c advanced_password_check.password_login_attempts -v 3
\! gpstop -a -u
--end_ignore

-- expect to fail. error message: user is blocked
\! PGPASSWORD=a psql -X -U advanced_password_check_test_block_user -d contrib_regression

-- unblock user
SELECT advanced_password_check.unblock_account('advanced_password_check_test_block_user');
-- expect to succeed
\! PGPASSWORD=a psql -X -U advanced_password_check_test_block_user -d contrib_regression -c '\q'

-- expect to fail
\! PGPASSWORD=b psql -X -U advanced_password_check_test_block_user -d contrib_regression
\! PGPASSWORD=b psql -X -U advanced_password_check_test_block_user -d contrib_regression
-- expect to have 2 records in the events array
\! echo "$(cat $(psql -d postgres -X -t -c 'show data_directory')/gp_extensions/advanced_password_check/gp_failed_login_events.json)"
-- expect to succeed
\! PGPASSWORD=a psql -X -U advanced_password_check_test_block_user -d contrib_regression -c '\q'
-- expect to be empty file
\! echo "$(cat $(psql -d postgres -X -t -c 'show data_directory')/gp_extensions/advanced_password_check/gp_failed_login_events.json)"

-- test GUC lockout_duration
--start_ignore
\! gpconfig -c advanced_password_check.lockout_duration -v 1
\! gpstop -a -u
--end_ignore

-- expect to fail
\! PGPASSWORD=b psql -X -U advanced_password_check_test_block_user -d contrib_regression
\! PGPASSWORD=b psql -X -U advanced_password_check_test_block_user -d contrib_regression
\! PGPASSWORD=b psql -X -U advanced_password_check_test_block_user -d contrib_regression

-- expect to fail. error message: user is blocked
\! PGPASSWORD=a psql -X -U advanced_password_check_test_block_user -d contrib_regression

-- set blocking for the user expired
SELECT advanced_password_check.change_block_until_for_user('advanced_password_check_test_block_user', '', 2, 1);

-- blocking is expired, the user should have another 3-1 attempts to try before succeed
-- expect to fail
\! PGPASSWORD=b psql -X -U advanced_password_check_test_block_user -d contrib_regression
-- expect to fail
\! PGPASSWORD=b psql -X -U advanced_password_check_test_block_user -d contrib_regression

-- blocking is expired, expect to succeed
\! PGPASSWORD=a psql -X -U advanced_password_check_test_block_user -d contrib_regression -c '\q'

-- expect to fail
\! PGPASSWORD=b psql -X -U advanced_password_check_test_block_user -d contrib_regression
\! PGPASSWORD=b psql -X -U advanced_password_check_test_block_user -d contrib_regression
\! PGPASSWORD=b psql -X -U advanced_password_check_test_block_user -d contrib_regression

-- expect to fail. error message: user is blocked
\! PGPASSWORD=a psql -X -U advanced_password_check_test_block_user -d contrib_regression

DROP ROLE if EXISTS advanced_password_check_test_block_user;

-- restore pb_hba.conf file
\! ./scripts/change_hba.sh advanced_password_check_test_block_user remove

--start_ignore
\! gpconfig -r advanced_password_check.password_login_attempts
\! gpconfig -r advanced_password_check.lockout_duration

\! gpstop -a -u
--end_ignore
