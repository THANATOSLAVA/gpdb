#ifndef PASSWORD_CHECK_HISTORY_H
#define PASSWORD_CHECK_HISTORY_H

#include "password_check_common.h"
#include "password_check_model.h"
#include "password_check_allowlist.h"

void check_password_history(const char *username, Oid roleid, const char *shadow_pass, const char *plain_pass);

#endif // PASSWORD_CHECK_HISTORY_H
