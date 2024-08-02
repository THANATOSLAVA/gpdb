/*-------------------------------------------------------------------------
 *
 * advanced_password_check.c
 *
 * Copyright (c) 2009-2020, PostgreSQL Global Development Group
 *
 * Author: Laurenz Albe <laurenz.albe@wien.gv.at>
 *
 * IDENTIFICATION
 *	advanced_password_check.c
 *
 *-------------------------------------------------------------------------
 */
#include "postgres.h"
#include "yyjson.h"

#ifdef GP_VERSION_NUM
#define _IS_GREENPLUM
#endif

#include <ctype.h>

#ifdef USE_CRACKLIB
#include <crack.h>
#endif

#include "access/xact.h"
#include "commands/user.h"
#include "catalog/pg_authid.h"
#include "catalog/objectaccess.h"
#ifdef _IS_GREENPLUM
#include "cdb/cdbvars.h"
#endif
#include "executor/spi.h"
#include "fmgr.h"
#include "funcapi.h"

#if GP_VERSION_NUM >= 70000 || PG_VERSION_NUM >= 120000
#include "common/md5.h"
#else
#include "libpq/md5.h"
#endif

#include "lib/stringinfo.h"
#include "libpq/auth.h"
#include "libpq/crypt.h"
#include "miscadmin.h"
#include "storage/fd.h"
#include "storage/ipc.h"
#include "storage/lwlock.h"
#include <unistd.h>
#include "utils/builtins.h"
#include "utils/acl.h"

#ifdef _IS_GREENPLUM
#include "utils/faultinjector.h"
#endif

#include "utils/guc.h"
#include "utils/syscache.h"
#include "utils/timestamp.h"

#include "password_check_model.h"
#include "password_check_common.h"
#include "password_check_allowlist.h"
#include "password_check_history.h"
#include "password_check_expire.h"
#include "password_check_lock.h"

PG_MODULE_MAGIC;

static const char *const feature_key_valid_until             = "password_max_age";
static const char *const feature_key_password_login_attempts = "password_login_attempts";

/*
 * Flags to check contents of plain text passwords, which allow tracking
 * of restrictions more easily.
 */
#define PASSWORD_HAS_LOWER 0x0001   /* Lower-case character */
#define PASSWORD_HAS_UPPER 0x0002   /* Upper-case character */
#define PASSWORD_HAS_SPECIAL 0x0004 /* Special character */
#define PASSWORD_HAS_NUMBER 0x0008  /* Number */

/* Original Hook */
static check_password_hook_type       original_check_password_hook = NULL;
static object_access_hook_type        original_object_access_hook  = NULL;
static shmem_startup_hook_type        original_shmem_startup_hook  = NULL;
static ClientAuthentication_hook_type original_client_auth_hook    = NULL;

#if PG_VERSION_NUM >= 150000
static shmem_request_hook_type prev_shmem_request_hook = NULL;
#endif

static void object_access_hook_authid(ObjectAccessType access, Oid classId, Oid objectId, int subId, void *arg);

/* password strength */
static void check_password_strength(const char *username, const char *password, PasswordType password_type);

/* password expiration */
static void custom_client_auth_hook(Port *port, int status);

static void apc_shmem_startup(void);

extern void _PG_init(void);

PG_FUNCTION_INFO_V1(change_expiration_for_user);
PG_FUNCTION_INFO_V1(change_user_pass_history);
PG_FUNCTION_INFO_V1(change_block_until_for_user);

PG_FUNCTION_INFO_V1(manage_exception_list);

PG_FUNCTION_INFO_V1(unblock_account);

PG_FUNCTION_INFO_V1(status);

PG_FUNCTION_INFO_V1(role_password_status);

/*
 * check_password
 *
 * performs checks on an encrypted or unencrypted password
 * ereport's if not acceptable
 *
 * username: name of role being created or changed
 * password: new password (possibly already encrypted)
 * password_type: PASSWORD_TYPE_PLAINTEXT or PASSWORD_TYPE_MD5 (there
 *			could be other encryption schemes in future)
 * validuntil_time: password expiration time, as a timestamptz Datum
 * validuntil_null: true if password expiration time is NULL
 */
static void
check_password(const char *username, const char *password, PasswordType password_type, Datum validuntil_time,
               bool validuntil_null)
{
	Oid         roleid;
	const char *shadow_pass;

	if (original_check_password_hook)
	{
		(*original_check_password_hook)(username, password, password_type, validuntil_time, validuntil_null);
	}

#ifdef _IS_GREENPLUM
	if (!IsUnderPostmaster || (Gp_role != GP_ROLE_DISPATCH && Gp_role != GP_ROLE_UTILITY)) return;
#else
	if (!IsUnderPostmaster) return;
#endif

	check_password_strength(username, password, password_type);

	/* When CREATE ROLE, roleid will be InvalidOid */
	roleid         = get_role_oid(username, true);
	at_create_role = (pcheck_saved){0};

#if GP_VERSION_NUM >= 70000 || PG_VERSION_NUM >= 120000
	shadow_pass = encrypt_password(Password_encryption, username, password);
#else
	shadow_pass = encrypt_password(password_hash_algorithm, username, password);
#endif

	if (roleid == InvalidOid)
	{
		at_create_role.txid        = GetCurrentTransactionId();
		at_create_role.shadow_pass = shadow_pass;
	}

	check_valid_until(roleid, validuntil_time, validuntil_null);
	check_password_history(username, roleid, shadow_pass, password);
}

/*
 * Entry point for parameter loading
 */
static void
passwordcheck_extra_load_params(void)
{
	/* Special character set */
	DefineCustomStringVariable("advanced_password_check.special_chars", "Special characters defined.",
	                           "Default value is \"!@#$%^&*()_+{}|<>?=\".", &password_special_chars,
	                           "!@#$%^&*()_+{}|<>?=", PGC_SUSET, 0, NULL, NULL, NULL);

	/* Restrict use of lower-case characters */
	DefineCustomBoolVariable("advanced_password_check.restrict_lower", "Enforce use of lower-case characters.", NULL,
	                         &password_lower_case, true, PGC_SUSET, 0, NULL, NULL, NULL);

	/* Restrict use of upper-case characters */
	DefineCustomBoolVariable("advanced_password_check.restrict_upper", "Enforce use of upper-case characters.", NULL,
	                         &password_upper_case, true, PGC_SUSET, 0, NULL, NULL, NULL);

	/* Restrict use of numbers */
	DefineCustomBoolVariable("advanced_password_check.restrict_numbers", "Enforce use of numbers.", NULL,
	                         &password_numbers, true, PGC_SUSET, 0, NULL, NULL, NULL);

	/* Restrict use of special characters */
	DefineCustomBoolVariable("advanced_password_check.restrict_special", "Enforce use of special characters.", NULL,
	                         &password_special, true, PGC_SUSET, 0, NULL, NULL, NULL);

	/* Minimum password length */
	DefineCustomIntVariable("advanced_password_check.minimum_length", "Minimum length of password allowed",
	                        "Default value set to 8.", &password_min_len, 8, 1, 10000, PGC_SUSET, 0, NULL, NULL, NULL);

	/* Maximum password length */
	DefineCustomIntVariable("advanced_password_check.maximum_length", "Maximum length of password allowed",
	                        "Default value set to 15.", &password_max_len, 15, 1, 10000, PGC_SUSET, 0, NULL, NULL,
	                        NULL);

	/* Maximum expiration days */
	DefineCustomIntVariable(
	        "advanced_password_check.password_max_age",
	        "Maximum number of days before the password expiration. When set to 0, it disables this feature.",
	        "Default value set to 0.", &password_max_age, 0, 0, 10000, PGC_SUSET, 0, NULL, NULL, NULL);

	/* User can not reuse the password that was used within X days */
	DefineCustomIntVariable(
	        "advanced_password_check.password_reuse_days",
	        "User can't reuse password that was used within N days. When set to 0, it disables this feature.",
	        "Default value set to 0.", &password_reuse_days, 0, 0, 10000, PGC_SUSET, 0, NULL, NULL, NULL);
	/* User can not use the last N used passwords */
	DefineCustomIntVariable("advanced_password_check.password_reuse_history",
	                        "User can not use the last N used passwords. When set to 0, it disables this feature.",
	                        "Default value set to 0.", &password_reuse_history, 0, 0, 24, PGC_SUSET, 0, NULL, NULL,
	                        NULL);

	/* block users */
	DefineCustomIntVariable(
	        "advanced_password_check.password_login_attempts",
	        "Block user if user failed to login for consecutive times. When set to 0, it disables this feature.",
	        "Default value set to 0.", &password_login_attempts, 0, 0, 10000, PGC_SUSET, 0, NULL, NULL, NULL);
	DefineCustomIntVariable("advanced_password_check.lockout_duration",
	                        "Specifies the number of minutes a user is locked after exceeding the maximum number of "
	                        "failed logins. When set to 0, it indicates lock the user forever.",
	                        "Default value set to 0.", &lockout_duration, 0, 0, 10000, PGC_SUSET, 0, NULL, NULL, NULL);
}

#if PG_VERSION_NUM >= 150000
/*
 * Request LWLock
 */
static void
shmem_request_lwlock_hook(void)
{
	if (prev_shmem_request_hook) prev_shmem_request_hook();

	RequestNamedLWLockTranche("AdvancedPasswordCheckLocks", 4);
}
#endif

/*
 * Module initialization function
 */
void
_PG_init(void)
{
	/* Load library parameters */
	passwordcheck_extra_load_params();

#ifdef _IS_GREENPLUM
	if (!IS_QUERY_DISPATCHER() && Gp_role != GP_ROLE_UTILITY) return;
#endif

	/* activate password checks when the module is loaded */
	original_check_password_hook = check_password_hook;
	check_password_hook          = check_password;

	original_object_access_hook = object_access_hook;
	object_access_hook          = object_access_hook_authid;

#if PG_VERSION_NUM < 150000
#if GP_VERSION_NUM >= 70000 || PG_VERSION_NUM >= 120000
	RequestNamedLWLockTranche("AdvancedPasswordCheckLocks", 4);
#else
	RequestAddinLWLocks(4);
#endif
#else
	prev_shmem_request_hook = shmem_request_hook;
	shmem_request_hook      = shmem_request_lwlock_hook;
#endif

	original_shmem_startup_hook = shmem_startup_hook;
	shmem_startup_hook          = apc_shmem_startup;

	original_client_auth_hook = ClientAuthentication_hook;
	ClientAuthentication_hook = custom_client_auth_hook;
}

/*
 * ========================================
 * Check password strength
 * ========================================
 */
static void
check_password_strength(const char *username, const char *password, PasswordType password_type)
{
	int  namelen       = strlen(username);
	int  pwdlen        = strlen(password);
	int  password_flag = 0;
	char encrypted[MD5_PASSWD_LEN + 1];
	int  i;

	switch (password_type)
	{
		case PASSWORD_TYPE_MD5: {
			/*
			 * Unfortunately we cannot perform exhaustive checks on encrypted
			 * passwords - we are restricted to guessing. (Alternatively, we
			 * could insist on the password being presented non-encrypted, but
			 * that has its own security disadvantages.)
			 *
			 * We only check for username = password.
			 */
#if PG_VERSION_NUM < 150000
			if (!pg_md5_encrypt(username, username, namelen, encrypted))
#else
			const char *errstr = NULL;
			if (!pg_md5_encrypt(username, username, namelen, encrypted, &errstr))
#endif
				elog(ERROR, "password encryption failed");

			if (strcmp(password, encrypted) == 0)
				ereport(ERROR,
				        (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("password must not contain user name")));
		}
		break;

		case PASSWORD_TYPE_PLAINTEXT: {
			StringInfoData buf;
			bool           set_comma = false;

			/*
			 * For unencrypted passwords we can perform better checks.
			 */

			/* enforce minimum length */
			if (pwdlen < password_min_len)
				ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("password is too short")));

			/* enforce maximum length */
			if (pwdlen > password_max_len)
				ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("password is too long")));

			/* check if the password contains the username */
			if (strstr(password, username))
				ereport(ERROR,
				        (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("password must not contain user name")));

			/* Scan password characters and check contents */
			for (i = 0; i < pwdlen; i++)
			{
				/* Check character validity */
				if (isupper((unsigned char)password[i]))
					password_flag |= PASSWORD_HAS_UPPER;
				else if (islower((unsigned char)password[i]))
					password_flag |= PASSWORD_HAS_LOWER;
				else if (isdigit((unsigned char)password[i]))
					password_flag |= PASSWORD_HAS_NUMBER;
				else if (strchr(password_special_chars, (unsigned char)password[i]) != NULL)
					password_flag |= PASSWORD_HAS_SPECIAL;
				else
					ereport(ERROR,
					        (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("password contains invalid characters")));
			}

			/* Initialize error message */
			initStringInfo(&buf);

			/* Lower-case character missing? */
			if (password_lower_case && (password_flag & PASSWORD_HAS_LOWER) == 0)
			{
				appendStringInfo(&buf, "lower-case character missing");
				set_comma = true;
			}

			/* Upper-case character missing? */
			if (password_upper_case && (password_flag & PASSWORD_HAS_UPPER) == 0)
			{
				if (set_comma) appendStringInfo(&buf, ", ");
				appendStringInfo(&buf, "upper-case character missing");
				set_comma = true;
			}

			/* Number missing? */
			if (password_numbers && (password_flag & PASSWORD_HAS_NUMBER) == 0)
			{
				if (set_comma) appendStringInfo(&buf, ", ");
				appendStringInfo(&buf, "number missing");
				set_comma = true;
			}

			/* Special character missing */
			if (password_special && (password_flag & PASSWORD_HAS_SPECIAL) == 0)
			{
				if (set_comma) appendStringInfo(&buf, ", ");
				appendStringInfo(&buf,
				                 "special character missing "
				                 "(needs to be one listed in \"%s\")",
				                 password_special_chars);
			}

			/*
			 * Complain with everything lacking if anything has been found.
			 */
			if (buf.len != 0)
				ereport(ERROR,
				        (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Incorrect password format: %s", buf.data)));

#ifdef USE_CRACKLIB
			/* call cracklib to check password */
			if (FascistCheck(password, CRACKLIB_DICTPATH))
				ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("password is easily cracked")));
#endif
		}
		break;

		default:
			elog(ERROR, "unrecognized password type: %d", password_type);
			break;
	}
}

/*
 * Required locks: password_expiration_lock
 */
static void
custom_client_auth_hook(Port *port, int status)
{
	Oid                roleid;
	bool               in_expiration_allowlist        = false;
	bool               in_block_role_allowlist        = false;
	password_check_err err                            = {0, NULL};
	bool               enable_password_max_age        = (password_max_age > 0);
	bool               enable_password_login_attempts = (password_login_attempts > 0);

	if (original_client_auth_hook) original_client_auth_hook(port, status);

	UserAuth auth_method = port->hba->auth_method;

	if (!(auth_method == uaMD5 || auth_method == uaSCRAM || auth_method == uaPassword))
	{
		// we'll only check the three types of auth methods above and ignore others
		return;
	}

	/* roleid must be valid when ClientAuthentication */
	roleid = get_role_oid(port->user_name, false);

	in_block_role_allowlist = roleid_in_allowlist(roleid, feature_key_password_login_attempts, &err);

	warn_if_file_err(err, password_allowlist_file, NULL);

	/*
	 * NOTE: If user is in allowlist, do not check the number of failed logins.
	 * If login succeed, the failed logins will not be cleared either.
	 */
	if (!in_block_role_allowlist && enable_password_login_attempts) check_consecutive_failing_login(port, status);

	if (!enable_password_max_age) return;

	/* check allow list for password expiration */
	in_expiration_allowlist = roleid_in_allowlist(roleid, feature_key_valid_until, &err);

	if (in_expiration_allowlist) return;

	warn_if_file_err(err, password_allowlist_file, NULL);

	/* check whether the password is expired */
	LWLockAcquire(password_expiration_lock, LW_EXCLUSIVE);

	bool expired = !check_password_expiration_json(roleid, &err);

	warn_if_file_err(err, password_expiration_file, password_expiration_lock);

	if (expired)
	{
		LWLockRelease(password_expiration_lock);
		ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
		                errmsg("advanced_password_check: your password has expired")));
	}

	LWLockRelease(password_expiration_lock);
}

/*
 * This function is used for test
 * Change the 'expired_at' field for user in gp_password_expiration.json
 * to (CURRENT_TIMESTAMP - days)
 *
 * Required locks: password_expiration_lock
 */
Datum
change_expiration_for_user(PG_FUNCTION_ARGS)
{
	const char *username = NULL;
	Oid         roleid;
	TimestampTz ts;
	int32       days;

	if (!superuser())
	{
		ereport(ERROR, (errcode(ERRCODE_INSUFFICIENT_PRIVILEGE), errmsg("Must be superuser to run this function")));
	}

	username = text_to_cstring(PG_GETARG_TEXT_PP(0));
	days     = PG_GETARG_INT32(1);

	ts     = GetCurrentTimestamp();
	ts     = TimestampTzPlusMilliseconds(ts, -(int64)days * SECS_PER_DAY * 1000);
	roleid = get_role_oid(username, false);

	_apc_free_text1(username);

	LWLockAcquire(password_expiration_lock, LW_EXCLUSIVE);

	password_check_err err = {0, NULL};
	update_password_expiration_json(roleid, ts, false, &err);

	if (err.code)
	{
		LWLockRelease(password_expiration_lock);

		ereport(ERROR,
		        (errcode(ERRCODE_INTERNAL_ERROR), errmsg(file_err_msg, password_expiration_file, err.code, err.msg)));
	}

	LWLockRelease(password_expiration_lock);

	PG_RETURN_VOID();
}

/*
 * ========================================
 * Resource Initialization
 * ========================================
 */
static void
apc_shmem_startup(void)
{
	if (original_shmem_startup_hook) original_shmem_startup_hook();

	LWLockAcquire(AddinShmemInitLock, LW_EXCLUSIVE);

#if GP_VERSION_NUM >= 70000 || PG_VERSION_NUM >= 120000
	LWLockPadded *lock_base  = GetNamedLWLockTranche("AdvancedPasswordCheckLocks");
	password_history_lock    = &lock_base[0].lock;
	password_expiration_lock = &lock_base[1].lock;
	password_allowlist_lock  = &lock_base[2].lock;
	login_block_lock         = &lock_base[3].lock;
#else
	password_history_lock    = LWLockAssign();
	password_expiration_lock = LWLockAssign();
	password_allowlist_lock  = LWLockAssign();
	login_block_lock         = LWLockAssign();
#endif

	LWLockRelease(AddinShmemInitLock);
}

/*
 * ========================================
 * Hooks
 * ========================================
 */

/*
 * This hook will be called when CREATE ROLE and DROP ROLE
 * For CREATE ROLE: we need to insert to password_history, update password_expiration
 * For DROP ROLE: we need to delete record for the role in password_history and password_expiration
 *
 * Required locks: password_history_lock, password_expiration_lock, password_allowlist_lock, login_block_lock
 */
static void
object_access_hook_authid(ObjectAccessType access, Oid classId, Oid objectId, int subId, void *arg)
{
	if (original_object_access_hook) (*original_object_access_hook)(access, classId, objectId, subId, arg);

#ifdef _IS_GREENPLUM
	if (classId != AuthIdRelationId || (Gp_role != GP_ROLE_DISPATCH && Gp_role != GP_ROLE_UTILITY)) return;
#else
	if (classId != AuthIdRelationId) return;
#endif

#define _err_release_lock(_err, _filename, _reset, _lock)                                 \
	do                                                                                    \
	{                                                                                     \
		if ((_err).code)                                                                  \
		{                                                                                 \
			LWLockRelease(_lock);                                                         \
			if (_reset) at_create_role = (pcheck_saved){0};                               \
			ereport(WARNING, (errmsg(file_err_msg, _filename, (_err).code, (_err).msg))); \
			return;                                                                       \
		}                                                                                 \
	} while (false)

	password_check_err err                     = {0, NULL};
	bool               enable_password_max_age = (password_max_age > 0);

	if (access == OAT_POST_CREATE && at_create_role.shadow_pass)
	{
		/*
		 * This check will assure 2 conditions:
		 *	 1) object_access_hook and check_password_hook are in the
		 *		same transaction
		 *	 2) object_access_hook are called after check_password_hook
		 *		so that the values of at_create_role.shadow_pass and
		 *		at_create_role.created_at are valid
		 */
		if (GetCurrentTransactionId() != at_create_role.txid)
		{
			ereport(WARNING,
			        (errmsg("TransactionId in object_access_hook and check_password_hook does not match: %d != %d",
			                GetCurrentTransactionId(), at_create_role.txid)));
			return;
		}

		/* Append to password history file */
		LWLockAcquire(password_history_lock, LW_EXCLUSIVE);

#ifdef _IS_GREENPLUM
		SIMPLE_FAULT_INJECTOR("object_access_hook_authid");
#endif

		append_password_history_json(objectId, at_create_role.shadow_pass, at_create_role.created_at, &err);
		_err_release_lock(err, password_history_file, true, password_history_lock);

		LWLockRelease(password_history_lock);

		if (enable_password_max_age)
		{
			/* Update password expiration */
			LWLockAcquire(password_expiration_lock, LW_EXCLUSIVE);

			update_password_expiration_json(objectId, at_create_role.validuntil, at_create_role.validuntil_null, &err);
			_err_release_lock(err, password_expiration_file, true, password_expiration_lock);

			LWLockRelease(password_expiration_lock);
		}

		at_create_role = (pcheck_saved){0};
	}
	else if (access == OAT_DROP)
	{
		/* delete password history for the user */
		LWLockAcquire(password_history_lock, LW_EXCLUSIVE);

		delete_roleid_json_file(objectId, password_history_file, &err);

		_err_release_lock(err, password_history_file, false, password_history_lock);

		LWLockRelease(password_history_lock);

		/* delete password expiration for the user */
		LWLockAcquire(password_expiration_lock, LW_EXCLUSIVE);

		delete_roleid_json_file(objectId, password_expiration_file, &err);

		_err_release_lock(err, password_expiration_file, false, password_expiration_lock);

		LWLockRelease(password_expiration_lock);

		/* remove the roleid from those allow list */
		LWLockAcquire(password_allowlist_lock, LW_EXCLUSIVE);

		remove_password_allowlist_json(objectId, feature_key_valid_until, &err);
		_err_release_lock(err, password_allowlist_file, false, password_allowlist_lock);

		remove_password_allowlist_json(objectId, feature_key_history_n, &err);
		_err_release_lock(err, password_allowlist_file, false, password_allowlist_lock);

		remove_password_allowlist_json(objectId, feature_key_password_reuse_days, &err);
		_err_release_lock(err, password_allowlist_file, false, password_allowlist_lock);

		remove_password_allowlist_json(objectId, feature_key_password_login_attempts, &err);
		_err_release_lock(err, password_allowlist_file, false, password_allowlist_lock);

		LWLockRelease(password_allowlist_lock);

		/* delete failed login events and unblock user */
		LWLockAcquire(login_block_lock, LW_EXCLUSIVE);

		delete_failed_login_events_json(objectId, NULL, true, &err);
		_err_release_lock(err, login_events_file, false, login_block_lock);

		unblock_user_json(objectId, NULL, BLOCK_BY_ROLE, &err);
		_err_release_lock(err, block_list_file, false, login_block_lock);

		LWLockRelease(login_block_lock);
	}
}

/*
 * ========================================
 * Password history related functions
 * ========================================
 */

/*
 * This function is used for test
 * Change the 'created_at' field for user in gp_password_history.json
 * to (CURRENT_TIMESTAMP - days)
 *
 * Required locks: password_history_lock
 */
Datum
change_user_pass_history(PG_FUNCTION_ARGS)
{
	const char *username = NULL;
	Oid         roleid;
	TimestampTz ts;
	int32       days;

	if (!superuser())
	{
		ereport(ERROR, (errcode(ERRCODE_INSUFFICIENT_PRIVILEGE), errmsg("Must be superuser to run this function")));
	}

	username = text_to_cstring(PG_GETARG_TEXT_PP(0));
	days     = PG_GETARG_INT32(1);

	ts     = GetCurrentTimestamp();
	ts     = TimestampTzPlusMilliseconds(ts, -(int64)days * SECS_PER_DAY * 1000);
	roleid = get_role_oid(username, false);

	LWLockAcquire(password_history_lock, LW_EXCLUSIVE);

	password_check_err err = {0, NULL};
	update_password_history_json(roleid, ts, &err);

	if (err.code)
	{
		LWLockRelease(password_history_lock);
		_apc_free_text1(username);

		ereport(ERROR,
		        (errcode(ERRCODE_INTERNAL_ERROR), errmsg(file_err_msg, password_history_file, err.code, err.msg)));
	}

	LWLockRelease(password_history_lock);
	_apc_free_text1(username);

	PG_RETURN_VOID();
}

/*
 * Remove user from allow list for checking check_password_expiration_json
 */
Datum
manage_exception_list(PG_FUNCTION_ARGS)
{
	const char       *username    = NULL;
	const char       *op          = NULL;
	const char       *feature_key = NULL;
	Oid               roleid      = InvalidOid;
	const char       *add_op      = "add";
	const char       *remove_op   = "remove";
	const char       *show_op     = "show";
	const char *const features[]  = {feature_key_valid_until, feature_key_history_n, feature_key_password_reuse_days,
	                                 feature_key_password_login_attempts};
	bool              found       = false;
	size_t            len         = 0;
	ReturnSetInfo    *rsinfo      = (ReturnSetInfo *)fcinfo->resultinfo;
	TupleDesc         tupdesc;
	Tuplestorestate  *tupstore;
	MemoryContext     per_query_ctx;
	MemoryContext     oldcontext;

	if (!superuser())
	{
		ereport(ERROR, (errcode(ERRCODE_INSUFFICIENT_PRIVILEGE), errmsg("Must be superuser to manage exception list")));
	}

	/* check to see if caller supports us returning a tuplestore */
	if (rsinfo == NULL || !IsA(rsinfo, ReturnSetInfo))
		ereport(ERROR, (errcode(ERRCODE_FEATURE_NOT_SUPPORTED),
		                errmsg("manage_exception_list function called in context that cannot accept a set")));
	if (!(rsinfo->allowedModes & SFRM_Materialize))
		ereport(ERROR, (errcode(ERRCODE_FEATURE_NOT_SUPPORTED), errmsg("materialize mode required, but it is not "
		                                                               "allowed in this context")));

	per_query_ctx = rsinfo->econtext->ecxt_per_query_memory;
	oldcontext    = MemoryContextSwitchTo(per_query_ctx);

	/* Build tuple descriptor */
	if (get_call_result_type(fcinfo, NULL, &tupdesc) != TYPEFUNC_COMPOSITE)
		elog(ERROR, "return type must be a row type");

	tupstore           = tuplestore_begin_heap(true, false, work_mem);
	rsinfo->returnMode = SFRM_Materialize;
	rsinfo->setResult  = tupstore;
	rsinfo->setDesc    = tupdesc;
	MemoryContextSwitchTo(oldcontext);

	username    = text_to_cstring(PG_GETARG_TEXT_PP(1));
	feature_key = text_to_cstring(PG_GETARG_TEXT_PP(2));

	/* validate feature_key */
	len = sizeof(features) / sizeof(features[0]);

	for (size_t i = 0; i < len; ++i)
	{
		if (strcmp(feature_key, features[i]) == 0)
		{
			found = true;
			break;
		}
	}

	bool is_all_features = exception_all_show(feature_key);
	bool is_all_roles    = exception_all_show(username);

	if (!(found || is_all_features))
	{
		/* feature_key is not pfreed, because it is used in ereport errmsg. It will be freed in MemoryContext */
		_apc_free_text1(username);
		ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
		                errmsg("The specified value for restriction_type: '%s' is not found", feature_key)));
	}

	op = text_to_cstring(PG_GETARG_TEXT_PP(0));

	if (is_all_roles)
	{
		if (strcmp(op, show_op) != 0)
		{
			_apc_free_text1(username);
			ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
			                errmsg("rolename='' is only supported for 'show' action")));
		}
	}
	else
	{
		/* roleid must exist */
		roleid = get_role_oid(username, false);
	}

	if (strcmp(op, add_op) == 0)
	{
		if (is_all_features)
		{
			for (size_t i = 0; i < len; ++i)
			{
				add_to_allowlist_user(roleid, features[i]);
			}
		}
		else
		{
			add_to_allowlist_user(roleid, feature_key);
		}
	}
	else if (strcmp(op, remove_op) == 0)
	{
		if (is_all_features)
		{
			for (size_t i = 0; i < len; ++i)
			{
				remove_from_allowlist_user(roleid, features[i]);
			}
		}
		else
		{
			remove_from_allowlist_user(roleid, feature_key);
		}
	}
	else if (strcmp(op, show_op) == 0)
	{
		LWLockAcquire(password_allowlist_lock, LW_EXCLUSIVE);

		password_check_err err = {0, NULL};
		show_allowlist_tuplestore_json(roleid, feature_key, tupstore, &tupdesc, &err);

		if (err.code)
		{
			LWLockRelease(password_allowlist_lock);
			_apc_free_text3(op, feature_key, username);
			ereport(ERROR, (errcode(ERRCODE_INTERNAL_ERROR),
			                errmsg(file_err_msg, password_allowlist_file, err.code, err.msg)));
		}

		LWLockRelease(password_allowlist_lock);
	}
	else
	{
		_apc_free_text3(op, feature_key, username);
		ereport(ERROR,
		        (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Available values for action are add/remove/show")));
	}

	_apc_free_text3(op, feature_key, username);

	PG_RETURN_VOID();
}

/*
 * Required locks: login_block_lock
 */
Datum
unblock_account(PG_FUNCTION_ARGS)
{
	const char   *username    = NULL;
	const char   *remote_host = NULL;
	BlockUserType btype       = BLOCK_BY_ROLE;
	Oid           roleid;

	if (!superuser())
	{
		ereport(ERROR, (errcode(ERRCODE_INSUFFICIENT_PRIVILEGE), errmsg("Must be superuser to unblock account")));
	}

	username = text_to_cstring(PG_GETARG_TEXT_PP(0));

	if (username == NULL || strlen(username) == 0)
	{
		ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
		                errmsg("Account name must be specified to unblock account")));
	}

	if (btype == BLOCK_BY_ROLE_IP)
	{
		if (remote_host == NULL || strlen(remote_host) == 0)
		{
			_apc_free_text1(username);
			ereport(ERROR,
			        (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
			         errmsg("IP address must be specified to unblock account if block_type is BLOCK_BY_ROLE_IP(1)")));
		}
	}
	else if (btype == BLOCK_BY_ROLE)
	{
		if (remote_host && strlen(remote_host) > 0)
		{
			_apc_free_text2(username, remote_host);
			ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
			                errmsg("IP address should be empty to unblock account if block_type is BLOCK_BY_ROLE(2)")));
		}
	}
	else
	{
		_apc_free_text2(username, remote_host);
		ereport(ERROR,
		        (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Invalid value for block_type: %d. Valid options are "
		                                                          "1 (BLOCK_BY_ROLE_IP) and 2 (BLOCK_BY_ROLE)",
		                                                          btype)));
	}

	roleid = get_role_oid(username, false);

	password_check_err err = {0, NULL};

	LWLockAcquire(login_block_lock, LW_EXCLUSIVE);

	unblock_user_json(roleid, remote_host, btype, &err);
	if (err.code)
	{
		LWLockRelease(login_block_lock);
		_apc_free_text1(username);
		ereport(ERROR, (errcode(ERRCODE_INTERNAL_ERROR), errmsg(file_err_msg, block_list_file, err.code, err.msg)));
	}

	delete_failed_login_events_json(roleid, (char *)remote_host, false, &err);
	if (err.code)
	{
		LWLockRelease(login_block_lock);
		_apc_free_text1(username);
		ereport(ERROR, (errcode(ERRCODE_INTERNAL_ERROR), errmsg(file_err_msg, login_events_file, err.code, err.msg)));
	}

	LWLockRelease(login_block_lock);
	_apc_free_text1(username);

	PG_RETURN_VOID();
}

/*
 * Show password create_time and expire_time for a user
 *
 * Required locks: password_expiration_lock
 */
Datum
role_password_status(PG_FUNCTION_ARGS)
{
	const char      *username = NULL;
	ReturnSetInfo   *rsinfo   = (ReturnSetInfo *)fcinfo->resultinfo;
	TupleDesc        tupdesc;
	Tuplestorestate *tupstore;
	MemoryContext    per_query_ctx;
	MemoryContext    oldcontext;
	Oid              roleid = InvalidOid;

	username        = text_to_cstring(PG_GETARG_TEXT_PP(0));
	roleid          = get_role_oid(username, false);
	Oid current_uid = GetUserId();

	// superuser can show password status for any user. Non-superuser can only show its own password status
	if (current_uid != roleid)
	{
		if (!superuser())
		{
			_apc_free_text1(username);
			ereport(ERROR, (errcode(ERRCODE_INSUFFICIENT_PRIVILEGE),
			                errmsg("Must be superuser to show other's password status")));
		}
	}

	/* check to see if caller supports us returning a tuplestore */
	if (rsinfo == NULL || !IsA(rsinfo, ReturnSetInfo))
		ereport(ERROR, (errcode(ERRCODE_FEATURE_NOT_SUPPORTED),
		                errmsg("role_password_status function called in context that cannot accept a set")));
	if (!(rsinfo->allowedModes & SFRM_Materialize))
		ereport(ERROR, (errcode(ERRCODE_FEATURE_NOT_SUPPORTED), errmsg("materialize mode required, but it is not "
		                                                               "allowed in this context")));

	per_query_ctx = rsinfo->econtext->ecxt_per_query_memory;
	oldcontext    = MemoryContextSwitchTo(per_query_ctx);

	/* Build tuple descriptor */
	if (get_call_result_type(fcinfo, NULL, &tupdesc) != TYPEFUNC_COMPOSITE)
		elog(ERROR, "return type must be a row type");

	tupstore           = tuplestore_begin_heap(true, false, work_mem);
	rsinfo->returnMode = SFRM_Materialize;
	rsinfo->setResult  = tupstore;
	rsinfo->setDesc    = tupdesc;
	MemoryContextSwitchTo(oldcontext);

	LWLockAcquire(password_expiration_lock, LW_EXCLUSIVE);

	password_check_err err = {0, NULL};
	get_password_expiration_tuplestore(roleid, tupstore, &tupdesc, &err);

	if (err.code)
	{
		LWLockRelease(password_expiration_lock);
		_apc_free_text1(username);
		ereport(ERROR,
		        (errcode(ERRCODE_INTERNAL_ERROR), errmsg(file_err_msg, password_expiration_file, err.code, err.msg)));
	}

	LWLockRelease(password_expiration_lock);
	_apc_free_text1(username);

	PG_RETURN_VOID();
}

/*
 * This function is used for test
 * Change the 'until' field of block object in gp_block_list.json
 * to (CURRENT_TIMESTAMP - N minutes)
 *
 * Required locks: login_block_lock
 */
Datum
change_block_until_for_user(PG_FUNCTION_ARGS)
{
	const char   *username = NULL;
	Oid           roleid;
	TimestampTz   ts;
	int32         minutes;
	const char   *remote_host = NULL;
	BlockUserType btype       = 0;

	if (!superuser())
	{
		ereport(ERROR, (errcode(ERRCODE_INSUFFICIENT_PRIVILEGE), errmsg("Must be superuser to run this function")));
	}

	username    = text_to_cstring(PG_GETARG_TEXT_PP(0));
	remote_host = text_to_cstring(PG_GETARG_TEXT_PP(1));
	btype       = (BlockUserType)PG_GETARG_INT16(2);
	minutes     = PG_GETARG_INT32(3);

	ts     = GetCurrentTimestamp();
	ts     = TimestampTzPlusMilliseconds(ts, -(int64)minutes * SECS_PER_MINUTE * 1000);
	roleid = get_role_oid(username, false);

	LWLockAcquire(login_block_lock, LW_EXCLUSIVE);

	password_check_err err = {0, NULL};
	update_block_list_until_json(roleid, remote_host, btype, ts, &err);

	if (err.code)
	{
		LWLockRelease(login_block_lock);

		ereport(ERROR, (errcode(ERRCODE_INTERNAL_ERROR), errmsg(file_err_msg, block_list_file, err.code, err.msg)));
	}

	update_login_events_ts_json(roleid, remote_host, btype, ts, &err);
	if (err.code)
	{
		LWLockRelease(login_block_lock);

		ereport(ERROR, (errcode(ERRCODE_INTERNAL_ERROR), errmsg(file_err_msg, login_events_file, err.code, err.msg)));
	}

	LWLockRelease(login_block_lock);

	PG_RETURN_VOID();
}

/*
 * ========================================
 * Utility UDF
 * ========================================
 */

static Datum
_int_to_text_datum(int val)
{
	char int32_str[INT32_LENGTH];
	pg_ltoa(val, int32_str);
	return CStringGetTextDatum(int32_str);
}

static Datum
_bool_to_text_datum(bool val)
{
	return CStringGetTextDatum(val ? "t" : "f");
}

static void
status_tuplestore(const char *name, Datum val, Tuplestorestate *tupstore, TupleDesc *tupdesc)
{
	Datum values[ADVANCED_PASSWORD_CHECK_STATUS_COLS];
	bool  nulls[ADVANCED_PASSWORD_CHECK_STATUS_COLS];

	/* Initialize values and NULL flags arrays */
	MemSet(values, 0, sizeof(values));
	MemSet(nulls, 0, sizeof(nulls));

	values[0] = CStringGetTextDatum(name);
	values[1] = val;

	tuplestore_putvalues(tupstore, *tupdesc, values, nulls);
}

Datum
status(PG_FUNCTION_ARGS)
{
	ReturnSetInfo   *rsinfo = (ReturnSetInfo *)fcinfo->resultinfo;
	TupleDesc        tupdesc;
	Tuplestorestate *tupstore;
	MemoryContext    per_query_ctx;
	MemoryContext    oldcontext;

	if (!superuser())
	{
		ereport(ERROR, (errcode(ERRCODE_INSUFFICIENT_PRIVILEGE), errmsg("Must be superuser to show status")));
	}

	/* check to see if caller supports us returning a tuplestore */
	if (rsinfo == NULL || !IsA(rsinfo, ReturnSetInfo))
		ereport(ERROR, (errcode(ERRCODE_FEATURE_NOT_SUPPORTED),
		                errmsg("status valued function called in context that cannot accept a set")));
	if (!(rsinfo->allowedModes & SFRM_Materialize))
		ereport(ERROR, (errcode(ERRCODE_FEATURE_NOT_SUPPORTED), errmsg("materialize mode required, but it is not "
		                                                               "allowed in this context")));

	per_query_ctx = rsinfo->econtext->ecxt_per_query_memory;
	oldcontext    = MemoryContextSwitchTo(per_query_ctx);

	/* Build tuple descriptor */
	if (get_call_result_type(fcinfo, NULL, &tupdesc) != TYPEFUNC_COMPOSITE)
		elog(ERROR, "return type must be a row type");

	tupstore           = tuplestore_begin_heap(true, false, work_mem);
	rsinfo->returnMode = SFRM_Materialize;
	rsinfo->setResult  = tupstore;
	rsinfo->setDesc    = tupdesc;
	MemoryContextSwitchTo(oldcontext);

	status_tuplestore("special_chars", CStringGetTextDatum(password_special_chars), tupstore, &tupdesc);
	status_tuplestore("restrict_lower", _bool_to_text_datum(password_lower_case), tupstore, &tupdesc);
	status_tuplestore("restrict_upper", _bool_to_text_datum(password_upper_case), tupstore, &tupdesc);
	status_tuplestore("restrict_numbers", _bool_to_text_datum(password_numbers), tupstore, &tupdesc);
	status_tuplestore("restrict_special", _bool_to_text_datum(password_special), tupstore, &tupdesc);
	status_tuplestore("minimum_length", _int_to_text_datum(password_min_len), tupstore, &tupdesc);
	status_tuplestore("maximum_length", _int_to_text_datum(password_max_len), tupstore, &tupdesc);

	status_tuplestore("password_max_age", _int_to_text_datum(password_max_age), tupstore, &tupdesc);
	status_tuplestore("password_reuse_days", _int_to_text_datum(password_reuse_days), tupstore, &tupdesc);
	status_tuplestore("password_reuse_history", _int_to_text_datum(password_reuse_history), tupstore, &tupdesc);
	status_tuplestore("password_login_attempts", _int_to_text_datum(password_login_attempts), tupstore, &tupdesc);
	status_tuplestore("lockout_duration", _int_to_text_datum(lockout_duration), tupstore, &tupdesc);

	PG_RETURN_VOID();
}
