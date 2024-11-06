\i ./sql/common.sql

DROP ROLE IF EXISTS dev_user;
DROP ROLE IF EXISTS dev_user1;

-- set password_max_age to 60 days
set advanced_password_check.password_max_age to 60;

create role dev_user with login password 'aaa';
create role dev_user1 with login password 'aaa';

-- should be 60 days for both of them. Result will be empty since the
-- UDF only returns the customized setting for a user
select * from advanced_password_check.show_password_policy('dev_user');
select * from advanced_password_check.show_password_policy('dev_user1');

select advanced_password_check.update_password_policy('password_max_age', 30, 'dev_user1');
-- should be 30 days for dev_user1
select * from advanced_password_check.show_password_policy('dev_user1');
-- empty result for dev_user
select * from advanced_password_check.show_password_policy('dev_user');

-- add number restriction to dev_user1
select advanced_password_check.update_password_policy('restrict_numbers', true, 'dev_user1');
select * from advanced_password_check.show_password_policy('dev_user1');
-- should fail since it does not contain numbers
alter role dev_user1 with password 'bbb';
-- should succeed since there is no restrict_numbers for dev_user
alter role dev_user with password 'ccc';
-- should succeed since it contains numbers
alter role dev_user1 with password 'bbb123';

-- remove policy for dev_user1
select advanced_password_check.remove_password_policy('restrict_numbers', 'dev_user1');
select advanced_password_check.remove_password_policy('password_max_age', 'dev_user1');
-- empty result for dev_user1
select * from advanced_password_check.show_password_policy('dev_user1');

select advanced_password_check.update_password_policy('password_max_age', 80, 'dev_user1');
-- succeed with a warning since it uses 80 as password_max_age
select alter_valid_until('dev_user1', 70, 'aaa');
-- no warning
select alter_valid_until('dev_user1', 90, 'aaa');

-- succeed without warning since it uses 60 as password_max_age
select alter_valid_until('dev_user', 70, 'aaa');

drop role if exists dev_user;
drop role if exists dev_user1;
