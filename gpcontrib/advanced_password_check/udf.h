#ifndef PASSWORD_CHECK_UDF_H
#define PASSWORD_CHECK_UDF_H

#include "common.h"
#include "model.h"
#include "allowlist.h"

Datum change_expiration_for_user(PG_FUNCTION_ARGS);
Datum change_user_pass_history(PG_FUNCTION_ARGS);
Datum manage_exception_list(PG_FUNCTION_ARGS);
Datum unblock_account(PG_FUNCTION_ARGS);
Datum role_password_status(PG_FUNCTION_ARGS);
Datum change_block_until_for_user(PG_FUNCTION_ARGS);
Datum update_password_policy(PG_FUNCTION_ARGS);
Datum remove_password_policy(PG_FUNCTION_ARGS);
Datum show_password_policy(PG_FUNCTION_ARGS);

PG_FUNCTION_INFO_V1(change_expiration_for_user);
PG_FUNCTION_INFO_V1(change_user_pass_history);
PG_FUNCTION_INFO_V1(change_block_until_for_user);
PG_FUNCTION_INFO_V1(manage_exception_list);
PG_FUNCTION_INFO_V1(unblock_account);
PG_FUNCTION_INFO_V1(status);
PG_FUNCTION_INFO_V1(role_password_status);
PG_FUNCTION_INFO_V1(update_password_policy);
PG_FUNCTION_INFO_V1(remove_password_policy);
PG_FUNCTION_INFO_V1(show_password_policy);

#endif // PASSWORD_CHECK_UDF_H
