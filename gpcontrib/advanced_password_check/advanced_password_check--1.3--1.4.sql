CREATE FUNCTION advanced_password_check.update_role_policy(
	role_name TEXT,
	policy_name TEXT,
	policy_value BOOLEAN
) RETURNS void AS '$libdir/advanced_password_check.so' LANGUAGE C STRICT;

CREATE FUNCTION advanced_password_check.update_role_policy(
	role_name TEXT,
	policy_name TEXT,
	policy_value TEXT
) RETURNS void AS '$libdir/advanced_password_check.so' LANGUAGE C STRICT;

CREATE FUNCTION advanced_password_check.update_role_policy(
	role_name TEXT,
	policy_name TEXT,
	policy_value INTEGER
) RETURNS void AS '$libdir/advanced_password_check.so' LANGUAGE C STRICT;

CREATE FUNCTION advanced_password_check.remove_role_policy(
	role_name TEXT,
	policy_name TEXT
) RETURNS void AS '$libdir/advanced_password_check.so' LANGUAGE C STRICT;

CREATE FUNCTION advanced_password_check.show_role_policy(
	role_name TEXT,
	OUT role_name TEXT,
	OUT policy_name TEXT,
	OUT policy_value TEXT
) RETURNS SETOF record AS '$libdir/advanced_password_check.so' LANGUAGE C STRICT;
