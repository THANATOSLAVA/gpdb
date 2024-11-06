CREATE FUNCTION advanced_password_check.update_password_policy(
	policy_name TEXT,
	policy_value BOOLEAN,
	role_name TEXT
) RETURNS void AS '$libdir/advanced_password_check.so' LANGUAGE C STRICT;

CREATE FUNCTION advanced_password_check.update_password_policy(
	policy_name TEXT,
	policy_value TEXT,
	role_name TEXT
) RETURNS void AS '$libdir/advanced_password_check.so' LANGUAGE C STRICT;

CREATE FUNCTION advanced_password_check.update_password_policy(
	policy_name TEXT,
	policy_value INTEGER,
	role_name TEXT
) RETURNS void AS '$libdir/advanced_password_check.so' LANGUAGE C STRICT;

CREATE FUNCTION advanced_password_check.remove_password_policy(
	policy_name TEXT,
	role_name TEXT
) RETURNS void AS '$libdir/advanced_password_check.so' LANGUAGE C STRICT;

CREATE FUNCTION advanced_password_check.show_password_policy(
	role_name TEXT,
	OUT role_name TEXT,
	OUT policy_name TEXT,
	OUT policy_value TEXT
) RETURNS SETOF record AS '$libdir/advanced_password_check.so' LANGUAGE C STRICT;
