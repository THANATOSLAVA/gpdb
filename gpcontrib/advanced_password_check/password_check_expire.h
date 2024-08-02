#ifndef PASSWORD_CHECK_EXPIRE
#define PASSWORD_CHECK_EXPIRE

#include "password_check_common.h"
#include "password_check_model.h"

void check_valid_until(Oid roleid, Datum validuntil_time, bool validuntil_null);
void validate_valid_until(Datum validuntil_time, bool validuntil_null);

#endif // PASSWORD_CHECK_EXPIRE
