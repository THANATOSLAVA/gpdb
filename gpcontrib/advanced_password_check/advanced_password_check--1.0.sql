-- complain if script is sourced in psql, rather than via CREATE EXTENSION
\echo Use "CREATE EXTENSION advanced_password_check" to load this file. \quit

CREATE SCHEMA advanced_password_check;

-- alter_allow_list(action text, role_name text, restriction_type text)
-- action: 'add', 'remove'
-- restriction_type: 'password_exp', 'password_reuse', 'password_login_attempts'
CREATE FUNCTION advanced_password_check.alter_allow_list(text, text, text)
  RETURNS void strict AS '$libdir/advanced_password_check.so' LANGUAGE C;

CREATE FUNCTION advanced_password_check.allow_user_latest_password(text)
  RETURNS void strict AS '$libdir/advanced_password_check.so' LANGUAGE C;

CREATE FUNCTION advanced_password_check.deny_user_latest_password(text)
  RETURNS void strict AS '$libdir/advanced_password_check.so' LANGUAGE C;

CREATE FUNCTION advanced_password_check.unblock_account(text, text, int4)
  RETURNS void STRICT AS '$libdir/advanced_password_check.so' LANGUAGE C;
