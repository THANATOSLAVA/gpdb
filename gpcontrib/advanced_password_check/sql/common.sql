-- common GUC settings used for several test file

SET advanced_password_check.restrict_lower TO false;
SET advanced_password_check.restrict_upper TO false;
SET advanced_password_check.restrict_numbers TO false;
SET advanced_password_check.minimum_length TO 1;
SET advanced_password_check.maximum_length TO 100;
SET advanced_password_check.restrict_special TO FALSE;
