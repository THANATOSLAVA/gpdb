SELECT * FROM advanced_password_check.status();

SELECT special_chars,
	restrict_lower,
	restrict_upper,
	restrict_numbers,
	restrict_special,
	minimum_length,
	maximum_length
FROM advanced_password_check.status();

SELECT password_max_age,
	password_reuse_days,
	password_reuse_history,
	password_login_attempts,
	lockout_duration
FROM advanced_password_check.status();

SET advanced_password_check.password_reuse_history TO 1;
SET advanced_password_check.password_reuse_days TO 10;

SELECT password_max_age,
	password_reuse_days,
	password_reuse_history,
	password_login_attempts,
	lockout_duration
FROM advanced_password_check.status();
