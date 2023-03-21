CREATE extension advanced_password_check;

-- NOTE: this UDF is only used for test
CREATE FUNCTION advanced_password_check.change_expiration_for_user(text, integer)
  RETURNS void strict AS '$libdir/advanced_password_check.so' LANGUAGE C;
