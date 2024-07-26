CREATE FUNCTION advanced_password_check.role_password_status(
	IN role_name TEXT,
	OUT password_created_time TimestampTz,
	OUT password_expire_time TimestampTz,
	OUT role_valid_until TimestampTz
) RETURNS SETOF record AS '$libdir/advanced_password_check.so' LANGUAGE C STRICT;
