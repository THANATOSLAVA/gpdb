#include "password_check_allowlist.h"

/*
 * Check whether "roleid" is in allow list for feature "key"
 *
 * Required locks: password_allowlist_lock
 */
bool
roleid_in_allowlist(Oid roleid, const char *key, password_check_err *err)
{
	LWLockAcquire(password_allowlist_lock, LW_EXCLUSIVE);

	bool in_allowlist = check_password_allowlist_json(roleid, key, err);

	if (err->code)
	{
		LWLockRelease(password_allowlist_lock);

		return false;
	}

	LWLockRelease(password_allowlist_lock);

	return in_allowlist;
}

/*
 * Helper function for adding to allowlist function UDFs
 *
 * Required locks: password_allowlist_lock
 */
void
add_to_allowlist_user(Oid roleid, const char *key)
{
	LWLockAcquire(password_allowlist_lock, LW_EXCLUSIVE);

	password_check_err err = {0, NULL};
	append_password_allowlist_json(roleid, key, &err);

	warn_if_file_err(err, password_allowlist_file, password_allowlist_lock);

	LWLockRelease(password_allowlist_lock);
}

/*
 * Helper function for removing from allowlist function UDFs
 *
 * Required locks: password_allowlist_lock
 */
void
remove_from_allowlist_user(Oid roleid, const char *key)
{
	LWLockAcquire(password_allowlist_lock, LW_EXCLUSIVE);

	password_check_err err = {0, NULL};
	remove_password_allowlist_json(roleid, key, &err);

	warn_if_file_err(err, password_allowlist_file, password_allowlist_lock);

	LWLockRelease(password_allowlist_lock);
}
