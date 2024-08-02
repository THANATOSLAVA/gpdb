#ifndef PASSWORD_CHECK_LOCK_H
#define PASSWORD_CHECK_LOCK_H

#include "password_check_common.h"
#include "password_check_model.h"

void check_consecutive_failing_login(Port *port, int status);

#endif // PASSWORD_CHECK_LOCK_H
