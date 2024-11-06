#include "expire.h"

/*
 * check_valid_until
 *
 * check 'VALID UNTIL' option in ALTER/CREATE role statements
 *
 * validuntil_time: password expiration time, as a timestamptz Datum
 * validuntil_null: true if password expiration time is NULL
 *
 * Required locks: password_expiration_lock
 */
void
check_valid_until(Oid roleid, Datum validuntil_time, bool validuntil_null)
{
	TimestampTz validuntil_ts;
	TimestampTz current_ts;
	bool        enable_password_max_age = (password_check_policy_role.max_age > 0);

	if (!enable_password_max_age)
	{
		/* do not do anything if the feature is disabled */
		return;
	}

	validate_valid_until(validuntil_time, validuntil_null);

	/* Default value for valid until */
	current_ts = GetCurrentTimestamp();
	validuntil_ts =
	        TimestampTzPlusMilliseconds(current_ts, (int64)password_check_policy_role.max_age * SECS_PER_DAY * 1000);

	/* CREATE ROLE */
	if (roleid == InvalidOid)
	{
		/* use these variables in object_access_hook */
		at_create_role.validuntil      = validuntil_ts;
		at_create_role.validuntil_null = false;

		return;
	}

	/* ALTER ROLE */
	password_check_err err = {0, NULL};

	LWLockAcquire(password_expiration_lock, LW_EXCLUSIVE);

	update_password_expiration_json(roleid, validuntil_ts, false, &err);

	warn_if_file_err(err, password_expiration_file, password_expiration_lock);

	LWLockRelease(password_expiration_lock);
}

void
validate_valid_until(Datum validuntil_time, bool validuntil_null)
{
	TimestampTz current_ts;
	TimestampTz validuntil_ts;
	long        secs;
	int         microsecs;
	bool        enable_password_max_age = (password_check_policy_role.max_age > 0);

	if (validuntil_null) return;

	current_ts = GetCurrentTimestamp();

	if (enable_password_max_age)
	{
		validuntil_ts = DatumGetTimestampTz(validuntil_time);
		TimestampDifference(current_ts, validuntil_ts, &secs, &microsecs);

		if (secs < (int64)password_check_policy_role.max_age * SECS_PER_DAY)
		{
			ereport(WARNING, (errmsg("The role expiration time is earlier than the password expiration time, please "
			                         "check if you need this extension")));
		}
	}
}
