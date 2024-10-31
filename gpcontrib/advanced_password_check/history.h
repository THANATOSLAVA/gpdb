#ifndef PASSWORD_CHECK_HISTORY_H
#define PASSWORD_CHECK_HISTORY_H

#include "common.h"
#include "model.h"
#include "allowlist.h"

void check_password_history(const char *username, Oid roleid, const char *shadow_pass, const char *plain_pass);

#endif // PASSWORD_CHECK_HISTORY_H
