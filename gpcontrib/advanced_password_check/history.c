#include "history.h"

/*
 * Compare the supplied password with the password used in history for the user
 *
 * User cannot use the same password as the most recently used password.
 * User cannot use the same password as the password used in the last N days.
 *
 * Required locks: password_history_lock
 */
void
check_password_history(const char *username, Oid roleid, const char *shadow_pass, const char *plain_pass)
{
	TimestampTz current_ts;
	bool        enable_password_reuse_days    = (password_check_policy_role.reuse_days > 0);
	bool        enable_password_reuse_history = (password_check_policy_role.reuse_history > 0);

	current_ts = GetCurrentTimestamp();

	if (roleid == InvalidOid)
	{
		/* CREATE ROLE, insert password history in object_access_hook */
		at_create_role.created_at = current_ts;

		return;
	}

	password_check_err err = {0, NULL};

	LWLockAcquire(password_history_lock, LW_EXCLUSIVE);

	bool in_allowlist = false;

	if (enable_password_reuse_history)
	{
		in_allowlist = roleid_in_allowlist(roleid, feature_key_history_n, &err);

		warn_if_file_err(err, password_allowlist_file, password_history_lock);

		if (!in_allowlist)
		{
			/* perform further check */
			bool check_last_n = check_last_n_password_json(username, roleid, plain_pass, &err);

			if (!check_last_n)
			{
				LWLockRelease(password_history_lock);

				warn_if_file_err(err, password_history_file, NULL);

				/* check does not pass */
				ereport(ERROR,
					(errcode(ERRCODE_INVALID_PARAMETER_VALUE),
					 errmsg("Cannot use the last %d used passwords", password_check_policy_role.reuse_history)));
			}
		}
	}

	if (enable_password_reuse_days)
	{
		in_allowlist = roleid_in_allowlist(roleid, feature_key_password_reuse_days, &err);

		warn_if_file_err(err, password_allowlist_file, password_history_lock);

		if (!in_allowlist)
		{
			bool check_within_days = check_password_within_days_json(username, roleid, plain_pass, &err);

			if (!check_within_days)
			{
				LWLockRelease(password_history_lock);

				warn_if_file_err(err, password_history_file, NULL);

				/* check does not pass */
				ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
				                errmsg("Cannot use the same password as the password used in the last %d days",
				                       password_check_policy_role.reuse_days)));
			}
		}
	}

	/* Always insert password history */
	append_password_history_json(roleid, shadow_pass, current_ts, &err);

	warn_if_file_err(err, password_history_file, password_history_lock);

	LWLockRelease(password_history_lock);
}
