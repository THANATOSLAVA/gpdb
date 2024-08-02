#ifndef PASSWORD_CHECK_ALLOWLIST_H
#define PASSWORD_CHECK_ALLOWLIST_H

#include "password_check_common.h"
#include "password_check_model.h"

bool roleid_in_allowlist(Oid roleid, const char *key, password_check_err *err);
void add_to_allowlist_user(Oid roleid, const char *key);
void remove_from_allowlist_user(Oid roleid, const char *key);

#endif // PASSWORD_CHECK_ALLOWLIST_H
