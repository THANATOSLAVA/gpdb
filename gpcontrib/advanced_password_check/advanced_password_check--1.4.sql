-- complain if script is sourced in psql, rather than via CREATE EXTENSION
\echo Use "CREATE EXTENSION advanced_password_check" to load this file. \quit

CREATE SCHEMA advanced_password_check;

-- action: 'add', 'remove', 'show'
-- restriction_type: 'password_max_age', 'password_reuse_history', 'password_reuse_days', 'password_login_attempts'
CREATE FUNCTION advanced_password_check.manage_exception_list(
  IN action TEXT,
  IN role_name TEXT,
  IN exception_type TEXT,
  OUT role_id OID,
  OUT role_name TEXT,
  OUT exception_type TEXT
) RETURNS SETOF record AS '$libdir/advanced_password_check.so' LANGUAGE C STRICT;

CREATE FUNCTION advanced_password_check.unblock_account(text) RETURNS void STRICT AS '$libdir/advanced_password_check.so' LANGUAGE C;

CREATE FUNCTION advanced_password_check.status(
  OUT GUC TEXT,
  OUT Value TEXT
) RETURNS SETOF record AS '$libdir/advanced_password_check.so' LANGUAGE C STRICT;

CREATE FUNCTION advanced_password_check.role_password_status(
	IN role_name TEXT,
	OUT password_created_time TimestampTz,
	OUT password_expire_time TimestampTz,
	OUT role_valid_until TimestampTz
) RETURNS SETOF record AS '$libdir/advanced_password_check.so' LANGUAGE C STRICT;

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
