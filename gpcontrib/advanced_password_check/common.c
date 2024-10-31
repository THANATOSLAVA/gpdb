#include "common.h"

/* GUC variables */
int   password_min_len       = 8;
int   password_max_len       = 15;
bool  password_lower_case    = true;
bool  password_upper_case    = true;
bool  password_special       = true;
bool  password_numbers       = true;
char *password_special_chars = "!@#$%^&*()_+{}|<>?=";
/* password expiration */
int password_max_age = 0;
/* password history */
int password_reuse_days    = 0;
int password_reuse_history = 0;
/* block users */
int password_login_attempts = 0;
/* Enable this variable by default. Remove this GUC now and maybe we will add this GUC back in future */
bool enable_password_login_attempts_role_only = true;
/* specify the number of minutes the account will be locked after
   consecutive login failures. 0 indicates lock forever. */
int lockout_duration = 0;

const char *file_err_msg = "advanced_password_check: There are some errors in file %s (%u): %s";

LWLock *password_allowlist_lock;
LWLock *password_history_lock;
LWLock *password_expiration_lock;
LWLock *login_block_lock;

const char *const feature_key_history_n               = "password_reuse_history";
const char *const feature_key_password_reuse_days     = "password_reuse_days";
const char *const feature_key_valid_until             = "password_max_age";
const char *const feature_key_password_login_attempts = "password_login_attempts";

pcheck_saved at_create_role;

/*
 * Get user name from user oid
 *
 * We do not want this function ereport, so I copy the function
 * GetUserNameFromId from miscinit.c here
 */
char *
GetUserNameFromIdMisingOk(Oid roleid)
{
	HeapTuple tuple;
	char     *result;

	tuple = SearchSysCache1(AUTHOID, ObjectIdGetDatum(roleid));
	if (!HeapTupleIsValid(tuple)) return "";

	result = pstrdup(NameStr(((Form_pg_authid)GETSTRUCT(tuple))->rolname));

	ReleaseSysCache(tuple);
	return result;
}

Datum
_int_to_text_datum(int val)
{
	char int32_str[INT32_LENGTH];
	pg_ltoa(val, int32_str);
	return CStringGetTextDatum(int32_str);
}

Datum
_bool_to_text_datum(bool val)
{
	return CStringGetTextDatum(val ? "t" : "f");
}
