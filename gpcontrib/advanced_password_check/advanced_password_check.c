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

#include <ctype.h>

#ifdef USE_CRACKLIB
#include <crack.h>
#endif

#include "access/xact.h"
#include "commands/user.h"
#include "catalog/pg_authid.h"
#include "catalog/objectaccess.h"
#include "cdb/cdbvars.h"
#include "executor/spi.h"
#include "fmgr.h"

#if GP_VERSION_NUM >= 70000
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
#include "utils/builtins.h"
#include "utils/faultinjector.h"
#include "utils/guc.h"
#include "utils/timestamp.h"

PG_MODULE_MAGIC;

/* GUC variables */
static int	 password_min_len			   = 8;
static int	 password_max_len			   = 15;
static bool	 password_lower_case		   = true;
static bool	 password_upper_case		   = true;
static bool	 password_special			   = true;
static bool	 password_numbers			   = true;
static char *password_special_chars		   = "!@#$%^&*()_+{}|<>?=";
/* password expiration */
static int	 max_exp_days				   = 90;
static bool	 enable_max_exp_days		   = false;

static char		*password_expiration_file = "pg_pass_expiration.json";
static LWLock	*password_expiration_lock;

/* Cache fields for password_expiration when CREATE ROLE */
typedef struct pcheck_saved
{
	TransactionId txid;

	/* used for valid until */
	TimestampTz validuntil;
	bool validuntil_null;

	const char *shadow_pass;
} pcheck_saved;

static pcheck_saved at_create_role;

typedef struct password_check_err
{
	uint32_t code;
	const char *msg;
} password_check_err;

/*
 * Flags to check contents of plain text passwords, which allow tracking
 * of restrictions more easily.
 */
#define PASSWORD_HAS_LOWER 0x0001	/* Lower-case character */
#define PASSWORD_HAS_UPPER 0x0002	/* Upper-case character */
#define PASSWORD_HAS_SPECIAL 0x0004 /* Special character */
#define PASSWORD_HAS_NUMBER 0x0008	/* Number */

/* Original Hook */
static check_password_hook_type			original_check_password_hook = NULL;
static object_access_hook_type			original_object_access_hook	 = NULL;
static shmem_startup_hook_type			original_shmem_startup_hook	 = NULL;
static ClientAuthentication_hook_type	original_client_auth_hook	 = NULL;

static void object_access_hook_authid(ObjectAccessType access, Oid classId, Oid objectId, int subId, void *arg);

/* password strength */
static void check_password_strength(const char *username, const char *password, PasswordType password_type);

/* Utility functions */
static void delete_roleid_json_file(Oid roleid, char *file_path, password_check_err *err);

/* password expiration */
static void update_password_expiration_json(Oid roleid, TimestampTz validuntil_time, bool validuntil_null,
											password_check_err *err);
static void check_valid_until(const char *username, Datum validuntil_time, bool validuntil_null);
static void check_expiration_auth_hook(Port *port, int status);

static void create_empty_json_file(char *file_path, yyjson_write_err *err);
static yyjson_doc* open_json_file(char *file_path, password_check_err *err);

static void apc_shmem_startup(void);

extern void _PG_init(void);

PG_FUNCTION_INFO_V1(change_expiration_for_user);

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
check_password(const char *username,
			   const char *password,
			   PasswordType password_type,
			   Datum validuntil_time,
			   bool validuntil_null)
{
	Oid		roleid;

	if (original_check_password_hook)
	{
		(*original_check_password_hook)(
			username, password, password_type, validuntil_time, validuntil_null);
	}

	if (!IsUnderPostmaster || Gp_role != GP_ROLE_DISPATCH)
		return;

	check_password_strength(username, password, password_type);

	roleid = get_role_oid(username, true);
	at_create_role = (pcheck_saved) {0};
	at_create_role.txid = GetCurrentTransactionId();

#if GP_VERSION_NUM >= 70000
	at_create_role.shadow_pass = encrypt_password(Password_encryption, username, password);
#else
	at_create_role.shadow_pass = encrypt_password(password_hash_algorithm, username, password);
#endif

	check_valid_until(username, validuntil_time, validuntil_null);
}

/*
 * Entry point for parameter loading
 */
static void
passwordcheck_extra_load_params(void)
{
	/* Special character set */
	DefineCustomStringVariable("advanced_password_check.special_chars",
							   "Special characters defined.",
							   "Default value is \"!@#$%^&*()_+{}|<>?=\".",
							   &password_special_chars,
							   "!@#$%^&*()_+{}|<>?=",
							   PGC_SUSET,
							   0, NULL, NULL, NULL);

	/* Restrict use of lower-case characters */
	DefineCustomBoolVariable("advanced_password_check.restrict_lower",
							 "Enforce use of lower-case characters.",
							 NULL,
							 &password_lower_case,
							 true,
							 PGC_SUSET,
							 0, NULL, NULL, NULL);

	/* Restrict use of upper-case characters */
	DefineCustomBoolVariable("advanced_password_check.restrict_upper",
							 "Enforce use of upper-case characters.",
							 NULL,
							 &password_upper_case,
							 true,
							 PGC_SUSET,
							 0, NULL, NULL, NULL);

	/* Restrict use of numbers */
	DefineCustomBoolVariable("advanced_password_check.restrict_numbers",
							 "Enforce use of numbers.",
							 NULL,
							 &password_numbers,
							 true,
							 PGC_SUSET,
							 0, NULL, NULL, NULL);

	/* Restrict use of special characters */
	DefineCustomBoolVariable("advanced_password_check.restrict_special",
							 "Enforce use of special characters.",
							 NULL,
							 &password_special,
							 true,
							 PGC_SUSET,
							 0, NULL, NULL, NULL);

	/* Minimum password length */
	DefineCustomIntVariable("advanced_password_check.minimum_length",
							"Minimum length of password allowed",
							"Default value set to 8.",
							&password_min_len,
							8, 1, 10000,
							PGC_SUSET,
							0, NULL, NULL, NULL);

	/* Maximum password length */
	DefineCustomIntVariable("advanced_password_check.maximum_length",
							"Maximum length of password allowed",
							"Default value set to 15.",
							&password_max_len,
							15, 1, 10000,
							PGC_SUSET,
							0, NULL, NULL, NULL);

	/* Maximum expiration days */
	DefineCustomIntVariable("advanced_password_check.max_exp_days",
							"Maximum number of days before the password expiration",
							"Default value set to 90.",
							&max_exp_days,
							90, 1, 10000,
							PGC_SUSET,
							0, NULL, NULL, NULL);
	DefineCustomBoolVariable("advanced_password_check.enable_max_exp_days",
							 "Enable the feature to limit the password expiration date",
							 "Default value set to off.",
							 &enable_max_exp_days,
							 false,
							 PGC_SUSET,
							 0, NULL, NULL, NULL);
}

/*
 * Module initialization function
 */
void _PG_init(void)
{
	/* Load library parameters */
	passwordcheck_extra_load_params();

	if (!IS_QUERY_DISPATCHER())
		return;

	/* activate password checks when the module is loaded */
	original_check_password_hook = check_password_hook;
	check_password_hook = check_password;

	original_object_access_hook = object_access_hook;
	object_access_hook = object_access_hook_authid;

#if GP_VERSION_NUM >= 70000
	RequestNamedLWLockTranche("AdvancedPasswordCheckLocks", 2);
#else
	RequestAddinLWLocks(1);
#endif

	original_shmem_startup_hook = shmem_startup_hook;
	shmem_startup_hook = apc_shmem_startup;

	original_client_auth_hook = ClientAuthentication_hook;
	ClientAuthentication_hook = check_expiration_auth_hook;
}

/*
 * ========================================
 * Check password strength
 * ========================================
 */
static void
check_password_strength(const char *username, const char *password, PasswordType password_type)
{
	int		namelen		  = strlen(username);
	int		pwdlen		  = strlen(password);
	int		password_flag = 0;
	char	encrypted[MD5_PASSWD_LEN + 1];
	int		i;

	switch (password_type)
	{
	case PASSWORD_TYPE_MD5:

		/*
		 * Unfortunately we cannot perform exhaustive checks on encrypted
		 * passwords - we are restricted to guessing. (Alternatively, we
		 * could insist on the password being presented non-encrypted, but
		 * that has its own security disadvantages.)
		 *
		 * We only check for username = password.
		 */
		if (!pg_md5_encrypt(username, username, namelen, encrypted))
			elog(ERROR, "password encryption failed");
		if (strcmp(password, encrypted) == 0)
			ereport(ERROR,
					(errcode(ERRCODE_INVALID_PARAMETER_VALUE),
					 errmsg("password must not contain user name")));
		break;

	case PASSWORD_TYPE_PLAINTEXT:
	{
		StringInfoData buf;
		bool set_comma = false;

		/*
		 * For unencrypted passwords we can perform better checks.
		 */

		/* enforce minimum length */
		if (pwdlen < password_min_len)
			ereport(ERROR,
					(errcode(ERRCODE_INVALID_PARAMETER_VALUE),
					 errmsg("password is too short")));

		/* enforce maximum length */
		if (pwdlen > password_max_len)
			ereport(ERROR,
					(errcode(ERRCODE_INVALID_PARAMETER_VALUE),
					 errmsg("password is too long")));

		/* check if the password contains the username */
		if (strstr(password, username))
			ereport(ERROR,
					(errcode(ERRCODE_INVALID_PARAMETER_VALUE),
					 errmsg("password must not contain user name")));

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
			else if (strchr(password_special_chars,
							(unsigned char)password[i]) != NULL)
				password_flag |= PASSWORD_HAS_SPECIAL;
			else
				ereport(ERROR,
						(errcode(ERRCODE_INVALID_PARAMETER_VALUE),
						 errmsg("password contains invalid characters")));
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
			if (set_comma)
				appendStringInfo(&buf, ", ");
			appendStringInfo(&buf, "upper-case character missing");
			set_comma = true;
		}

		/* Number missing? */
		if (password_numbers && (password_flag & PASSWORD_HAS_NUMBER) == 0)
		{
			if (set_comma)
				appendStringInfo(&buf, ", ");
			appendStringInfo(&buf, "number missing");
			set_comma = true;
		}

		/* Special character missing */
		if (password_special && (password_flag & PASSWORD_HAS_SPECIAL) == 0)
		{
			if (set_comma)
				appendStringInfo(&buf, ", ");
			appendStringInfo(&buf, "special character missing "
							 "(needs to be one listed in \"%s\")",
							 password_special_chars);
		}

		/*
		 * Complain with everything lacking if anything has been found.
		 */
		if (buf.len != 0)
			ereport(ERROR,
					(errcode(ERRCODE_INVALID_PARAMETER_VALUE),
					 errmsg("Incorrect password format: %s",
							buf.data)));

#ifdef USE_CRACKLIB
		/* call cracklib to check password */
		if (FascistCheck(password, CRACKLIB_DICTPATH))
			ereport(ERROR,
					(errcode(ERRCODE_INVALID_PARAMETER_VALUE),
					 errmsg("password is easily cracked")));
#endif
	}
	break;

	default:
		elog(ERROR, "unrecognized password type: %d", password_type);
		break;
	}

}

/*
 * ========================================
 * Data Access Functions
 * ========================================
 */

/* err should be checked in the caller function */
static void
create_empty_json_file(char *file_path, yyjson_write_err *err)
{
	yyjson_mut_doc *doc = yyjson_mut_doc_new(NULL);
	yyjson_mut_val *root = yyjson_mut_obj(doc);
	yyjson_mut_doc_set_root(doc, root);
	yyjson_mut_write_file(file_path, doc, YYJSON_WRITE_PRETTY, NULL, err);
	yyjson_mut_doc_free(doc);
}

/* Open JSON file, create empty JSON file if not exists
 * return NULL and set *err if error happens.
 * Caller is responsible to free the returned doc
 */
static yyjson_doc*
open_json_file(char *file_path, password_check_err *err)
{
	yyjson_read_err		 r_err;
	yyjson_write_err	 w_err;
	yyjson_doc			*doc;

#define return_err_json(_rw_err) do {			\
		if ((_rw_err).code)						\
		{										\
			err->code = (_rw_err).code;			\
			err->msg = (_rw_err).msg;			\
			return NULL;						\
		}										\
	} while (false)

	ChangeToDataDir();

	doc = yyjson_read_file(file_path, 0, NULL, &r_err);
	if (!doc)
	{
		/* Read JSON failed */
		if (r_err.code == YYJSON_READ_ERROR_FILE_OPEN)
		{
			/* JSON file does not exist, create empty JSON file */
			create_empty_json_file(file_path, &w_err);

			/* return if write file failed */
			return_err_json(w_err);

			doc = yyjson_read_file(file_path, 0, NULL, &r_err);

			/* return if reading empty JSON file failed */
			return_err_json(r_err);
		}
		else
		{
			/* There are some other kinds of JSON file reading errors */
			return_err_json(r_err);
		}
	}

	return doc;
}

/*
 * expiration JSON file format example
 * {
 *	 "16761": {
 *	   "created_at": 728722302264449,
 *	   "expired_at": 730807077613688
 *	 }
 * }
 */
static yyjson_doc*
open_expiration_file(password_check_err *err)
{
	return open_json_file(password_expiration_file, err);
}

/*
 * ========================================
 * Utility functions
 * ========================================
 */

/*
 * delete key-value pair for roleid in the JOSN file
 */
static void
delete_roleid_json_file(Oid roleid, char *file_path, password_check_err *err)
{
	yyjson_doc *doc_im = open_json_file(file_path, err);
	if (err->code)
		return;

	Assert(doc_im);

	yyjson_mut_doc *doc = yyjson_doc_mut_copy(doc_im, NULL);
	yyjson_mut_val *top_root = yyjson_mut_doc_get_root(doc);

	/* remove the key-value pair for the user */
	char roleid_str[10];
	pg_ltoa(roleid, roleid_str);
	yyjson_mut_obj_remove_str(top_root, roleid_str);

	yyjson_write_err w_err;
	bool suc = yyjson_mut_write_file(file_path, doc, YYJSON_WRITE_PRETTY, NULL, &w_err);

	if (!suc)
	{
		err->code = w_err.code;
		err->msg = w_err.msg;
	}

	yyjson_mut_doc_free(doc);
	yyjson_doc_free(doc_im);
}

/*
 * ========================================
 * Password expiration related functions
 * ========================================
 */

/*
 * Update expiration object for user in password_expiration_file
 */
static void
update_password_expiration_json(Oid roleid, TimestampTz validuntil_time, bool validuntil_null, password_check_err *err)
{
	TimestampTz current_ts;
	TimestampTz expiration_ts;
	yyjson_doc *doc_im;

	doc_im = open_expiration_file(err);
	if (err->code)
		return;

	yyjson_mut_doc *doc = yyjson_doc_mut_copy(doc_im, NULL);
	yyjson_mut_val *top_root = yyjson_mut_doc_get_root(doc);

	char roleid_str[10];
	pg_ltoa(roleid, roleid_str);
	yyjson_mut_val *role_obj = yyjson_mut_obj_get(top_root, roleid_str);
	if (!role_obj)
	{
		role_obj = yyjson_mut_obj(doc);
		yyjson_mut_val *roleid_jstr = yyjson_mut_str(doc, roleid_str);
		yyjson_mut_obj_add(top_root, roleid_jstr, role_obj);
	}

	current_ts = GetCurrentTimestamp();
	expiration_ts = TimestampTzPlusMilliseconds(current_ts, max_exp_days * SECS_PER_DAY * 1000);

	if (!validuntil_null)
	{
		/* VALID UNTIL option is not empty, use the minimum timestamp */

		if (validuntil_time < expiration_ts)
			expiration_ts = validuntil_time;
	}

	/* set created_at field */
	yyjson_mut_val *key = yyjson_mut_str(doc, "created_at");
	yyjson_mut_val *val = yyjson_mut_uint(doc, current_ts);
	yyjson_mut_obj_put(role_obj, key, val);

	/* set expired_at field */
	key = yyjson_mut_str(doc, "expired_at");
	val = yyjson_mut_uint(doc, expiration_ts);
	yyjson_mut_obj_put(role_obj, key, val);

	yyjson_write_err w_err;
	bool suc = yyjson_mut_write_file(password_expiration_file, doc, YYJSON_WRITE_PRETTY, NULL, &w_err);
	if (!suc)
	{
		err->code = w_err.code;
		err->msg = w_err.msg;
	}

	yyjson_mut_doc_free(doc);
	yyjson_doc_free(doc_im);
}

/*
 * Check the expired_at field with current_ts
 * return true if password is valid, return false otherwise
 */
static bool
check_password_expiration_json(Oid roleid, password_check_err *err)
{
	bool		 ret = true;
	yyjson_doc	*doc;

	doc = open_expiration_file(err);
	if (err->code)
		return false;

	yyjson_val *top_root = yyjson_doc_get_root(doc);

	char roleid_str[10];
	pg_ltoa(roleid, roleid_str);
	yyjson_val *role_obj = yyjson_obj_get(top_root, roleid_str);

	if (role_obj)
	{
		TimestampTz expiration_ts = yyjson_get_uint(yyjson_obj_get(role_obj, "expired_at"));
		TimestampTz current_ts = GetCurrentTimestamp();

		if (current_ts > expiration_ts)
		{
			ret = false;
		}
	}

	yyjson_doc_free(doc);

	return ret;
}

static void
validate_valid_until(Datum validuntil_time,
					 bool validuntil_null)
{
	TimestampTz current_ts;
	TimestampTz validuntil_ts;
	TimestampTz expiration_ts;
	long		secs;
	int			microsecs;

	if (validuntil_null) return;

	current_ts = GetCurrentTimestamp();

	if (enable_max_exp_days)
	{
		validuntil_ts = DatumGetTimestampTz(validuntil_time);
		TimestampDifference(current_ts, validuntil_ts, &secs, &microsecs);

		if (secs > max_exp_days * SECS_PER_DAY)
		{
			expiration_ts = TimestampTzPlusMilliseconds(current_ts, max_exp_days * SECS_PER_DAY * 1000);
			ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
							errmsg("password expiration date must be within %s (CURRENT_TIMESTAMP + advanced_password_check.max_exp_days(%d))",
								   timestamptz_to_str(expiration_ts), max_exp_days)));
		}
	}
}

/*
 * check_valid_until
 *
 * check 'VALID UNTIL' option in ALTER/CREATE role statements
 *
 * validuntil_time: password expiration time, as a timestamptz Datum
 * validuntil_null: true if password expiration time is NULL
 */
static void
check_valid_until(const char *username, Datum validuntil_time, bool validuntil_null)
{
	Oid			roleid;
	TimestampTz validuntil_ts;

	validate_valid_until(validuntil_time, validuntil_null);

	roleid = get_role_oid(username, true);
	validuntil_ts = DatumGetTimestampTz(validuntil_time);

	if (roleid == InvalidOid)
	{
		/* use these variables in object_access_hook */
		at_create_role.validuntil = validuntil_ts;
		at_create_role.validuntil_null = validuntil_null;

		return;
	}

	if (enable_max_exp_days)
	{
		password_check_err err = {0, NULL};
		const char *file_err_msg = "advanced_password_check: There are some errors in password expiration file (%u): %s";

		LWLockAcquire(password_expiration_lock, LW_EXCLUSIVE);

		update_password_expiration_json(roleid, validuntil_ts, validuntil_null, &err);

		if (err.code)
		{
			LWLockRelease(password_expiration_lock);

			/* There are some file errors */
			ereport(ERROR, (errcode(ERRCODE_INTERNAL_ERROR),
							errmsg(file_err_msg, err.code, err.msg)));
		}

		LWLockRelease(password_expiration_lock);
	}
}

static void
check_expiration_auth_hook(Port *port, int status)
{
	Oid roleid;

	if (original_client_auth_hook)
		original_client_auth_hook(port, status);

	roleid = get_role_oid(port->user_name, true);

	LWLockAcquire(password_expiration_lock, LW_EXCLUSIVE);

	password_check_err err = {0, NULL};
	const char *file_err_msg = "advanced_password_check: There are some errors in password expiration file (%u): %s";

	if (enable_max_exp_days && !check_password_expiration_json(roleid, &err))
	{
		LWLockRelease(password_expiration_lock);

		if (err.code)
		{
			/* There are some file errors */
			ereport(ERROR, (errcode(ERRCODE_INTERNAL_ERROR),
							errmsg(file_err_msg, err.code, err.msg)));
		}
		else
		{
			/* check does not pass */
			ereport(ERROR,
					(errcode(ERRCODE_INVALID_PARAMETER_VALUE),
					 errmsg("advanced_password_check: your password has expired")));
		}
	}

	LWLockRelease(password_expiration_lock);
}

/*
 * This function is used for test
 * Change the 'expired_at' field for user in pg_pass_expiration.json
 * to (CURRENT_TIMESTAMP - days)
 */
Datum
change_expiration_for_user(PG_FUNCTION_ARGS)
{
	const char		*username = NULL;
	Oid				 roleid;
	TimestampTz	 ts;
	int32			 days;

	username = text_to_cstring(PG_GETARG_TEXT_PP(0));
	days = PG_GETARG_INT32(1);

	ts = GetCurrentTimestamp();
	ts = TimestampTzPlusMilliseconds(ts, - days * SECS_PER_DAY * 1000);
	roleid = get_role_oid(username, true);

	LWLockAcquire(password_expiration_lock, LW_EXCLUSIVE);

	password_check_err err = {0, NULL};
	update_password_expiration_json(roleid, ts, false, &err);

	if (err.code)
	{
		LWLockRelease(password_expiration_lock);
		ereport(ERROR, (errmsg("There are some file errors when updating expiration file")));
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
	if (original_shmem_startup_hook)
		original_shmem_startup_hook();

	LWLockAcquire(AddinShmemInitLock, LW_EXCLUSIVE);

#if GP_VERSION_NUM >= 70000
	LWLockPadded *lock_base = GetNamedLWLockTranche("AdvancedPasswordCheckLocks");
	password_expiration_lock = &lock_base[0].lock;
#else
	password_expiration_lock = LWLockAssign();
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
 */
static void
object_access_hook_authid(ObjectAccessType access, Oid classId, Oid objectId, int subId, void *arg)
{
	if (original_object_access_hook)
		(*original_object_access_hook)(access, classId, objectId, subId, arg);

	if (classId != AuthIdRelationId || Gp_role != GP_ROLE_DISPATCH)
		return;

#define _err_release_lock(_rw_err, _err_msg, _reset) do {				\
		if ((_rw_err).code)												\
		{																\
			LWLockRelease(password_expiration_lock);					\
			if (_reset) at_create_role = (pcheck_saved) {0};			\
			ereport(ERROR,												\
					(errcode(ERRCODE_INTERNAL_ERROR),					\
					 errmsg(_err_msg, (_rw_err).code, (_rw_err).msg))); \
		}																\
	} while (false)

	const char *expiration_file_err_msg = "advanced_password_check: There are some errors in password expiration file (%u): %s";
	password_check_err	 err = {0, NULL};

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
					(errmsg("TransactionId in object_access_hook and check_password_hook does not match")));
			return;
		}

		LWLockAcquire(password_expiration_lock, LW_EXCLUSIVE);

		SIMPLE_FAULT_INJECTOR("object_access_hook_authid");

		update_password_expiration_json(objectId, at_create_role.validuntil,
										at_create_role.validuntil_null, &err);
		_err_release_lock(err, expiration_file_err_msg, true);

		LWLockRelease(password_expiration_lock);
		at_create_role = (pcheck_saved) {0};
	}
	else if (access == OAT_DROP)
	{
		LWLockAcquire(password_expiration_lock, LW_EXCLUSIVE);

		delete_roleid_json_file(objectId, password_expiration_file, &err);
		_err_release_lock(err, expiration_file_err_msg, false);

		LWLockRelease(password_expiration_lock);
	}
}
