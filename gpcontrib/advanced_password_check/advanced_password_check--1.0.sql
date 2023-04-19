-- complain if script is sourced in psql, rather than via CREATE EXTENSION
\echo Use "CREATE EXTENSION advanced_password_check" to load this file. \quit

CREATE SCHEMA advanced_password_check;

CREATE FUNCTION advanced_password_check.allow_user_password_expiration(text)
  RETURNS void strict AS '$libdir/advanced_password_check.so' LANGUAGE C;

CREATE FUNCTION advanced_password_check.deny_user_password_expiration(text)
  RETURNS void strict AS '$libdir/advanced_password_check.so' LANGUAGE C;

CREATE FUNCTION advanced_password_check.allow_user_latest_password(text)
  RETURNS void strict AS '$libdir/advanced_password_check.so' LANGUAGE C;

CREATE FUNCTION advanced_password_check.deny_user_latest_password(text)
  RETURNS void strict AS '$libdir/advanced_password_check.so' LANGUAGE C;

CREATE FUNCTION advanced_password_check.allow_user_password_within_days(text)
  RETURNS void strict AS '$libdir/advanced_password_check.so' LANGUAGE C;

CREATE FUNCTION advanced_password_check.deny_user_password_within_days(text)
  RETURNS void strict AS '$libdir/advanced_password_check.so' LANGUAGE C;

CREATE FUNCTION advanced_password_check.allow_user_block_role(text)
  RETURNS void strict AS '$libdir/advanced_password_check.so' LANGUAGE C;

CREATE FUNCTION advanced_password_check.deny_user_block_role(text)
  RETURNS void strict AS '$libdir/advanced_password_check.so' LANGUAGE C;

CREATE FUNCTION advanced_password_check.unblock_account(text, text, int4)
  RETURNS void STRICT AS '$libdir/advanced_password_check.so' LANGUAGE C;
