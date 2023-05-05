CREATE extension advanced_password_check;

-- NOTE: these UDFs are only used for test
CREATE FUNCTION advanced_password_check.change_expiration_for_user(text, integer)
  RETURNS void strict AS '$libdir/advanced_password_check.so' LANGUAGE C;

CREATE FUNCTION advanced_password_check.change_user_pass_history(text, integer)
  RETURNS void strict AS '$libdir/advanced_password_check.so' LANGUAGE C;

CREATE FUNCTION advanced_password_check.change_block_until_for_user(text, text, integer, integer)
  RETURNS void strict AS '$libdir/advanced_password_check.so' LANGUAGE C;
