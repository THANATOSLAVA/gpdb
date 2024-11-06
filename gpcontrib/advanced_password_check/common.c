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
LWLock *password_policy_lock;

const char *const feature_key_history_n               = "password_reuse_history";
const char *const feature_key_password_reuse_days     = "password_reuse_days";
const char *const feature_key_valid_until             = "password_max_age";
const char *const feature_key_password_login_attempts = "password_login_attempts";

pcheck_saved at_create_role;

password_check_policy password_check_policy_role;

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

void
init_password_check_policy(password_check_policy *policy)
{
	policy->special_chars = password_special_chars;
	policy->lower_case    = password_lower_case;
	policy->upper_case    = password_upper_case;
	policy->numbers       = password_numbers;
	policy->special       = password_special;
	policy->min_len       = password_min_len;
	policy->max_len       = password_max_len;

	policy->max_age          = password_max_age;
	policy->reuse_days       = password_reuse_days;
	policy->reuse_history    = password_reuse_history;
	policy->login_attempts   = password_login_attempts;
	policy->lockout_duration = lockout_duration;
}

bool
array_contains(const char *arr[], int size, const char *str)
{
	for (int i = 0; i < size; i++)
	{
		if (strcmp(arr[i], str) == 0)
		{
			return true;
		}
	}
	return false;
}

const char *policy_name_strs[1] = {
        "special_chars",
};
const char *policy_name_ints[7] = {
        "minimum_length",         "maximum_length",          "password_max_age", "password_reuse_days",
        "password_reuse_history", "password_login_attempts", "lockout_duration",
};
const char *policy_name_bools[4] = {
        "restrict_lower",
        "restrict_upper",
        "restrict_numbers",
        "restrict_special",
};

PolicyValueType
get_policy_type(const char *name)
{
	if (array_contains(policy_name_strs, sizeof(policy_name_strs) / sizeof(policy_name_strs[0]), name))
	{
		return POLICY_TYPE_STRING;
	}
	else if (array_contains(policy_name_ints, sizeof(policy_name_ints) / sizeof(policy_name_ints[0]), name))
	{
		return POLICY_TYPE_INTEGER;
	}
	else if (array_contains(policy_name_bools, sizeof(policy_name_bools) / sizeof(policy_name_bools[0]), name))
	{
		return POLICY_TYPE_BOOLEAN;
	}
	else
	{
		return POLICY_TYPE_INVALID;
	}
}

bool
is_valid_policy_name(const char *name)
{
	return get_policy_type(name) != POLICY_TYPE_INVALID;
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
