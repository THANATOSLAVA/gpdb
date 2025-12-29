DROP FUNCTION IF EXISTS advanced_password_check.change_expiration_for_user(TEXT, INTEGER);
DROP FUNCTION IF EXISTS advanced_password_check.change_user_pass_history(TEXT, INTEGER);
DROP FUNCTION IF EXISTS advanced_password_check.change_block_until_for_user(TEXT, TEXT, INTEGER, INTEGER);

DROP EXTENSION advanced_password_check;
