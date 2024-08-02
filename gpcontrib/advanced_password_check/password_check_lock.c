#include "password_check_lock.h"

/*
 * Required locks: login_block_lock
 */
void
check_consecutive_failing_login(Port *port, int status)
{
	Oid                roleid;
	password_check_err err = {0, NULL};

	/* roleid must exist for login users */
	roleid = get_role_oid(port->user_name, false);

	LWLockAcquire(login_block_lock, LW_EXCLUSIVE);

	if (user_is_blocked_json(roleid, port->remote_host, &err))
	{
		LWLockRelease(login_block_lock);

		ereport(ERROR, (errcode(ERRCODE_INVALID_PASSWORD),
		                errmsg("user is blocked since consecutive failed logins for %s", port->user_name)));
	}
	else
	{
		warn_if_file_err(err, block_list_file, login_block_lock);

		if (status == STATUS_ERROR)
		{
			/* current authentication failed */
			append_failed_login_events_json(roleid, port->remote_host, &err);
			warn_if_file_err(err, login_events_file, login_block_lock);

			if (count_failed_login_json(roleid, port->remote_host, &err))
			{
				append_block_list_json(roleid, port->remote_host, &err);
				warn_if_file_err(err, block_list_file, login_block_lock);
			}
			else
				warn_if_file_err(err, login_events_file, login_block_lock);
		}
		else if (status == STATUS_OK)
		{
			/* user login succeed, we need to delete the failed login events for it */
			delete_failed_login_events_json(roleid, port->remote_host, false, &err);
			warn_if_file_err(err, login_events_file, login_block_lock);

			/* user login succeed, remove the expired block object in the block list */
			BlockUserType btype = BLOCK_BY_ROLE_IP;

			if (enable_password_login_attempts_role_only) btype = BLOCK_BY_ROLE;

			unblock_user_json(roleid, port->remote_host, btype, &err);
			warn_if_file_err(err, block_list_file, login_block_lock);
		}
		else
		{
			if (status != STATUS_EOF)
			{
				// Log a warning message if there are other types of status
				ereport(WARNING, (errmsg("Unexpected auth status %d in check_consecutive_failing_login", status)));
			}
			// There is no need to do anything if status == STATUS_EOF
		}
	}

	LWLockRelease(login_block_lock);
}
