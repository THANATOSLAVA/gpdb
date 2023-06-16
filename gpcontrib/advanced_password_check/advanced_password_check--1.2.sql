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
  OUT special_chars TEXT,
  OUT restrict_lower BOOLEAN,
  OUT restrict_upper BOOLEAN,
  OUT restrict_numbers BOOLEAN,
  OUT restrict_special BOOLEAN,
  OUT minimum_length INT4,
  OUT maximum_length INT4,
  OUT password_max_age INT4,
  OUT password_reuse_days INT4,
  OUT password_reuse_history INT4,
  OUT password_login_attempts INT4,
  OUT lockout_duration INT4
) RETURNS SETOF record AS '$libdir/advanced_password_check.so' LANGUAGE C STRICT;
