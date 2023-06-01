-- complain if script is sourced in psql, rather than via CREATE EXTENSION
\echo Use "CREATE EXTENSION advanced_password_check" to load this file. \quit

CREATE SCHEMA advanced_password_check;

-- manage_exception_list(action text, role_name text, restriction_type text)
-- action: 'add', 'remove', 'show'
-- restriction_type: 'password_max_age', 'password_reuse', 'password_login_attempts'
CREATE FUNCTION advanced_password_check.manage_exception_list(
    IN action TEXT,
    IN role_name TEXT,
    IN exception_type TEXT,
    OUT role_id OID,
    OUT role_name TEXT,
    OUT exception_type TEXT)
  RETURNS SETOF record AS '$libdir/advanced_password_check.so' LANGUAGE C STRICT;

CREATE FUNCTION advanced_password_check.allow_user_latest_password(text)
  RETURNS void strict AS '$libdir/advanced_password_check.so' LANGUAGE C;

CREATE FUNCTION advanced_password_check.deny_user_latest_password(text)
  RETURNS void strict AS '$libdir/advanced_password_check.so' LANGUAGE C;

CREATE FUNCTION advanced_password_check.unblock_account(text, text, int4)
  RETURNS void STRICT AS '$libdir/advanced_password_check.so' LANGUAGE C;
