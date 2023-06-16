SELECT * FROM advanced_password_check.status();

SELECT * FROM advanced_password_check.status() order by guc;

SET advanced_password_check.password_reuse_history TO 1;
SET advanced_password_check.password_reuse_days TO 10;

SELECT * FROM advanced_password_check.status() order by guc;
