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

PG_MODULE_MAGIC;

/* GUC variables */
static int   password_min_len       = 8;
static int   password_max_len       = 15;
static bool  password_lower_case    = true;
static bool  password_upper_case    = true;
static bool  password_special       = true;
static bool  password_numbers       = true;
static char *password_special_chars = "!@#$%^&*()_+{}|<>?=";
/* password expiration */
static int password_max_age = 0;
/* password history */
static int password_reuse_days    = 0;
static int password_reuse_history = 0;
/* block users */
static int password_login_attempts = 0;
/* Enable this variable by default. Remove this GUC now and maybe we will add this GUC back in future */
static bool enable_password_login_attempts_role_only = true;
/* specify the number of minutes the account will be locked after
   consecutive login failures. 0 indicates lock forever. */
static int lockout_duration = 0;

/* JSON file names */
static char       *password_json_dir     = "gp_extensions/advanced_password_check";
static const char *password_history_file = "gp_password_history.json";
static LWLock     *password_history_lock;

static const char *password_expiration_file = "gp_password_expiration.json";
static LWLock     *password_expiration_lock;

static const char *password_allowlist_file = "gp_password_allowlist.json";
static LWLock     *password_allowlist_lock;

static const char *login_events_file = "gp_failed_login_events.json";
static const char *block_list_file   = "gp_block_list.json";
static LWLock     *login_block_lock;

static const char *const feature_key_valid_until             = "password_max_age";
static const char *const feature_key_history_n               = "password_reuse_history";
static const char *const feature_key_password_reuse_days     = "password_reuse_days";
static const char *const feature_key_password_login_attempts = "password_login_attempts";

/* Cache fields for password_history and password_expiration when CREATE ROLE */
typedef struct pcheck_saved
{
	TransactionId txid;

	/* used for valid until */
	TimestampTz validuntil;
	bool        validuntil_null;
	const char *shadow_pass;

	/* used for password history */
	TimestampTz created_at;
} pcheck_saved;

static pcheck_saved at_create_role;

typedef struct password_check_err
{
	uint32_t    code;
	const char *msg;
} password_check_err;

typedef enum
{
	BLOCK_BY_ROLE_IP = 1, /* block user by roleid and IP */
	BLOCK_BY_ROLE         /* block user only by roleid */
} BlockUserType;

static const char *file_err_msg = "advanced_password_check: There are some errors in file %s (%u): %s";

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

/* Utility functions */
static void  delete_roleid_json_file(Oid roleid, const char *file_path, password_check_err *err);
static char *GetUserNameFromIdMisingOk(Oid roleid);

/* password expiration */
static void update_password_expiration_json(Oid roleid, TimestampTz validuntil_time, bool validuntil_null,
                                            password_check_err *err);
static void check_valid_until(Oid roleid, Datum validuntil_time, bool validuntil_null);
static void custom_client_auth_hook(Port *port, int status);

/* password history */
static void check_password_history(const char *username, Oid roleid, const char *shadow_pass, const char *plain_pass);
static bool check_last_n_password_json(const char *username, Oid roleid, const char *client_pass,
                                       password_check_err *err);
static bool check_password_within_days_json(const char *username, Oid roleid, const char *client_pass,
                                            password_check_err *err);
static void append_password_history_json(Oid roleid, const char *shadow_pass, TimestampTz created_at,
                                         password_check_err *err);

/* data access functions */
static void        create_empty_json_file(const char *file_path, yyjson_write_err *err);
static yyjson_doc *open_json_file(const char *file_path, password_check_err *err);
static yyjson_doc *open_history_file(password_check_err *err);
static yyjson_doc *open_block_list_file(password_check_err *err);
static yyjson_doc *open_login_events_file(password_check_err *err);

/* password allowlist functions */
static void append_password_allowlist_json(Oid roleid, const char *key, password_check_err *err);
static bool check_password_allowlist_json(Oid roleid, const char *key, password_check_err *err);
static bool roleid_in_allowlist(Oid roleid, const char *key, password_check_err *err);
static void add_to_allowlist_user(Oid roleid, const char *key);
static void remove_from_allowlist_user(Oid roleid, const char *key);
static void remove_password_allowlist_json(Oid roleid, const char *key, password_check_err *err);
static bool exception_all_show(const char *key);

/* lock user account */
static void append_failed_login_events(Oid roleid, char *remote_host, password_check_err *err);
static bool count_failed_login(Oid roleid, char *remote_host, password_check_err *err);
static void append_block_list(Oid roleid, char *remote_host, password_check_err *err);
static void unblock_user(Oid roleid, const char *remote_host, BlockUserType btype, password_check_err *err);
static bool user_is_blocked(Oid roleid, char *remote_host, password_check_err *err);
static void delete_failed_login_events(Oid roleid, char *remote_host, bool all, password_check_err *err);
static void check_consecutive_failing_login(Port *port, int status);

static void apc_shmem_startup(void);

/* helper macros to make code shorter */

/* length of signed 32-bit + leading sign + trailing NUL. */
#define OID_LENGTH 12
#define INT32_LENGTH 12

#define ADVANCED_PASSWORD_CHECK_EXCEPTION_SHOW_COLS 3
#define ADVANCED_PASSWORD_CHECK_STATUS_COLS 12

#define _apc_free_text1(_p1) \
	do                       \
	{                        \
		pfree((char *)_p1);  \
	} while (false)

#define _apc_free_text2(_p1, _p2) \
	do                            \
	{                             \
		pfree((char *)_p1);       \
		pfree((char *)_p2);       \
	} while (false)

#define _apc_free_text3(_p1, _p2, _p3) \
	do                                 \
	{                                  \
		pfree((char *)_p1);            \
		pfree((char *)_p2);            \
		pfree((char *)_p3);            \
	} while (false)

#define return_if_err(err)       \
	do                           \
	{                            \
		if ((err)->code) return; \
	} while (false)

#define warn_if_file_err(_err, _file, _lock)                                      \
	do                                                                            \
	{                                                                             \
		/* There are some file errors */                                          \
		if (_err.code)                                                            \
		{                                                                         \
			if (_lock != NULL) LWLockRelease(_lock);                              \
			ereport(WARNING, (errmsg(file_err_msg, _file, _err.code, _err.msg))); \
			return;                                                               \
		}                                                                         \
	} while (false)

#define return_bool_if_err(err, _bool_value)   \
	do                                         \
	{                                          \
		if ((err)->code) return (_bool_value); \
	} while (false)

#define free_doc_if_werr(_file, _err)                                                                      \
	do                                                                                                     \
	{                                                                                                      \
		yyjson_write_err w_err;                                                                            \
		char            *_ful_f = psprintf("%s/%s/%s", DataDir, password_json_dir, (_file));               \
		bool             suc    = yyjson_mut_write_file((_ful_f), doc, YYJSON_WRITE_PRETTY, NULL, &w_err); \
		if (!suc)                                                                                          \
		{                                                                                                  \
			(_err)->code = (w_err).code;                                                                   \
			(_err)->msg  = (w_err).msg;                                                                    \
		}                                                                                                  \
		yyjson_mut_doc_free(doc);                                                                          \
		yyjson_doc_free(doc_im);                                                                           \
		doc    = NULL;                                                                                     \
		doc_im = NULL;                                                                                     \
		pfree(_ful_f);                                                                                     \
	} while (false)

#define allowlist_UDF(_func, _feature_key)                \
	do                                                    \
	{                                                     \
		const char *username = NULL;                      \
		Oid         roleid;                               \
		username = text_to_cstring(PG_GETARG_TEXT_PP(0)); \
		roleid   = get_role_oid(username, false);         \
		_func(roleid, _feature_key);                      \
		_apc_free_text1(username);                        \
		PG_RETURN_VOID();                                 \
	} while (false)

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
 * ========================================
 * Data Access Functions
 * ========================================
 */

/* err should be checked in the caller function */
static void
create_empty_json_file(const char *file_path, yyjson_write_err *err)
{
	yyjson_mut_doc *doc  = yyjson_mut_doc_new(NULL);
	yyjson_mut_val *root = yyjson_mut_obj(doc);
	yyjson_mut_doc_set_root(doc, root);
	yyjson_mut_write_file(file_path, doc, YYJSON_WRITE_PRETTY, NULL, err);
	yyjson_mut_doc_free(doc);
}

/* Open JSON file, create empty JSON file if not exists
 * return NULL and set *err if error happens.
 * Caller is responsible to free the returned doc
 */
static yyjson_doc *
open_json_file(const char *file_path, password_check_err *err)
{
	yyjson_read_err  r_err;
	yyjson_write_err w_err;
	yyjson_doc      *doc;

#define return_err_json(_rw_err)        \
	do                                  \
	{                                   \
		if ((_rw_err).code)             \
		{                               \
			err->code = (_rw_err).code; \
			err->msg  = (_rw_err).msg;  \
			pfree(full_json_dir);       \
			pfree(full_file_path);      \
			return NULL;                \
		}                               \
	} while (false)

	char *full_json_dir = psprintf("%s/%s", DataDir, password_json_dir);

	if (pg_mkdir_p(full_json_dir, S_IRWXU) != 0)
	{
		/* Create directory failed */
		err->code = YYJSON_WRITE_ERROR_FILE_OPEN;
		err->msg  = "Could not create data directory for advanced_password_check";
		return NULL;
	}

	char *full_file_path = psprintf("%s/%s", password_json_dir, file_path);

	doc = yyjson_read_file(full_file_path, 0, NULL, &r_err);
	if (!doc)
	{
		/* Read JSON failed */
		if (r_err.code == YYJSON_READ_ERROR_FILE_OPEN)
		{
			/* JSON file does not exist, create empty JSON file */
			create_empty_json_file(full_file_path, &w_err);

			/* return if write file failed */
			return_err_json(w_err);

			doc = yyjson_read_file(full_file_path, 0, NULL, &r_err);

			/* return if reading empty JSON file failed */
			return_err_json(r_err);
		}
		else
		{
			/* There are some other kinds of JSON file reading errors */
			return_err_json(r_err);
		}
	}

	pfree(full_json_dir);
	pfree(full_file_path);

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
static yyjson_doc *
open_expiration_file(password_check_err *err)
{
	return open_json_file(password_expiration_file, err);
}

/*
 * history JSON file format example
 * {
 *	 "16761": {
 *	   "passwords": [
 *		  {
 *			"password": "md5fa6124b5fdb140bdabdbb8cfc97d5198",
 *			"created_at": 728722302264449
 *		  }
 *		]
 *	 }
 * }
 */
static yyjson_doc *
open_history_file(password_check_err *err)
{
	return open_json_file(password_history_file, err);
}

/*
 * allowlist JSON file format example
 * {
 *	 "password_max_age": [16761],
 *	 "password_reuse_days": [16761],
 *	 "password_reuse_history": [16761],
 *	 "password_login_attempts": [16761]
 * }
 */
static yyjson_doc *
open_allowlist_file(password_check_err *err)
{
	return open_json_file(password_allowlist_file, err);
}

/*
 * login events JSON file format example
 * {
 *	 "16761": {
 *	   "events": [
 *		 {
 *		   "ip": "127.0.0.1",
 *		   "ts": 728722302264449
 *		 }
 *	   ]
 *	 }
 * }
 */
static yyjson_doc *
open_login_events_file(password_check_err *err)
{
	return open_json_file(login_events_file, err);
}

/*
 * block list JSON file format example
 * {
 *	 "16761": {
 *	   "clients": [
 *		 {
 *		   "type": 1,
 *		   "ip": "127.0.0.1",
 *		   "ts": 728722302264449,
 *		   "until": 734513564073103
 *		 }
 *	   ]
 *	 }
 * }
 */
static yyjson_doc *
open_block_list_file(password_check_err *err)
{
	return open_json_file(block_list_file, err);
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
delete_roleid_json_file(Oid roleid, const char *file_path, password_check_err *err)
{
	yyjson_doc *doc_im = open_json_file(file_path, err);
	return_if_err(err);

	Assert(doc_im);

	yyjson_mut_doc *doc      = yyjson_doc_mut_copy(doc_im, NULL);
	yyjson_mut_val *top_root = yyjson_mut_doc_get_root(doc);

	/* remove the key-value pair for the user */
	char roleid_str[OID_LENGTH];
	pg_ltoa(roleid, roleid_str);
	yyjson_mut_obj_remove_str(top_root, roleid_str);

	free_doc_if_werr(file_path, err);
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
	return_if_err(err);

	yyjson_mut_doc *doc      = yyjson_doc_mut_copy(doc_im, NULL);
	yyjson_mut_val *top_root = yyjson_mut_doc_get_root(doc);

	char roleid_str[OID_LENGTH];
	pg_ltoa(roleid, roleid_str);
	yyjson_mut_val *role_obj = yyjson_mut_obj_get(top_root, roleid_str);
	if (!role_obj)
	{
		role_obj                    = yyjson_mut_obj(doc);
		yyjson_mut_val *roleid_jstr = yyjson_mut_str(doc, roleid_str);
		yyjson_mut_obj_add(top_root, roleid_jstr, role_obj);
	}

	current_ts    = GetCurrentTimestamp();
	expiration_ts = TimestampTzPlusMilliseconds(current_ts, (int64)password_max_age * SECS_PER_DAY * 1000);

	if (!validuntil_null)
	{
		/* VALID UNTIL option is not empty, use the earlier time */
		if (validuntil_time < expiration_ts) expiration_ts = validuntil_time;
	}

	/* set created_at field */
	yyjson_mut_val *key = yyjson_mut_str(doc, "created_at");
	yyjson_mut_val *val = yyjson_mut_uint(doc, current_ts);
	yyjson_mut_obj_put(role_obj, key, val);

	/* set expired_at field */
	key = yyjson_mut_str(doc, "expired_at");
	val = yyjson_mut_uint(doc, expiration_ts);
	yyjson_mut_obj_put(role_obj, key, val);

	free_doc_if_werr(password_expiration_file, err);
}

/*
 * Check the expired_at field with current_ts
 * return true if password is valid, return false otherwise
 */
static bool
check_password_expiration_json(Oid roleid, password_check_err *err)
{
	bool        ret = true;
	yyjson_doc *doc;

	doc = open_expiration_file(err);
	return_bool_if_err(err, false);

	yyjson_val *top_root = yyjson_doc_get_root(doc);

	char roleid_str[OID_LENGTH];
	pg_ltoa(roleid, roleid_str);
	yyjson_val *role_obj = yyjson_obj_get(top_root, roleid_str);

	if (role_obj)
	{
		TimestampTz expiration_ts = yyjson_get_uint(yyjson_obj_get(role_obj, "expired_at"));
		TimestampTz current_ts    = GetCurrentTimestamp();

		if (current_ts > expiration_ts)
		{
			ret = false;
		}
	}

	yyjson_doc_free(doc);

	return ret;
}

/*
 * Get the created_time and expire_time for a role and save it to tupstore
 */
static void
get_password_expiration_tuplestore(Oid roleid, Tuplestorestate *tupstore, TupleDesc *tupdesc, password_check_err *err)
{
	yyjson_doc *doc;
	yyjson_val *top_root;
	yyjson_val *role_obj;
	char        roleid_str[OID_LENGTH];
	Datum       values[3];
	bool        nulls[3] = {false};

	/* Get rolvaliduntil from pg_authid for role */
	HeapTuple roleTup = SearchSysCache1(AUTHOID, ObjectIdGetDatum(roleid));
	Datum     auth_valid_until_datum;
	bool      auth_valid_until_null;

	auth_valid_until_datum = SysCacheGetAttr(AUTHNAME, roleTup, Anum_pg_authid_rolvaliduntil, &auth_valid_until_null);
	if (!auth_valid_until_null)
	{
		values[2] = auth_valid_until_datum;
	}
	else
	{
		nulls[2] = true;
	}
	ReleaseSysCache(roleTup);

	/* Get created_at and expired_at from password_expiration_file */
	doc = open_expiration_file(err);
	if (err->code) return;

	top_root = yyjson_doc_get_root(doc);

	pg_ltoa(roleid, roleid_str);
	role_obj = yyjson_obj_get(top_root, roleid_str);

	if (role_obj)
	{
		TimestampTz created_at = yyjson_get_uint(yyjson_obj_get(role_obj, "created_at"));
		TimestampTz expired_at = yyjson_get_uint(yyjson_obj_get(role_obj, "expired_at"));

		values[0] = TimestampTzGetDatum(created_at);
		values[1] = TimestampTzGetDatum(expired_at);

		tuplestore_putvalues(tupstore, *tupdesc, values, nulls);
	}

	yyjson_doc_free(doc);
}

static void
validate_valid_until(Datum validuntil_time, bool validuntil_null)
{
	TimestampTz current_ts;
	TimestampTz validuntil_ts;
	long        secs;
	int         microsecs;
	bool        enable_password_max_age = (password_max_age > 0);

	if (validuntil_null) return;

	current_ts = GetCurrentTimestamp();

	if (enable_password_max_age)
	{
		validuntil_ts = DatumGetTimestampTz(validuntil_time);
		TimestampDifference(current_ts, validuntil_ts, &secs, &microsecs);

		if (secs < (int64)password_max_age * SECS_PER_DAY)
		{
			ereport(WARNING, (errmsg("The role expiration time is earlier than the password expiration time, please "
			                         "check if you need this extension")));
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
 *
 * Required locks: password_expiration_lock
 */
static void
check_valid_until(Oid roleid, Datum validuntil_time, bool validuntil_null)
{
	TimestampTz validuntil_ts;
	TimestampTz current_ts;
	bool        enable_password_max_age = (password_max_age > 0);

	if (!enable_password_max_age)
	{
		/* do not do anything if the feature is disabled */
		return;
	}

	validate_valid_until(validuntil_time, validuntil_null);

	/* Default value for valid until */
	current_ts    = GetCurrentTimestamp();
	validuntil_ts = TimestampTzPlusMilliseconds(current_ts, (int64)password_max_age * SECS_PER_DAY * 1000);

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

		delete_failed_login_events(objectId, NULL, true, &err);
		_err_release_lock(err, login_events_file, false, login_block_lock);

		unblock_user(objectId, NULL, BLOCK_BY_ROLE, &err);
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
 * Compare the supplied password with the password used in history for the user
 *
 * User cannot use the same password as the most recently used password.
 * User cannot use the same password as the password used in the last N days.
 *
 * Required locks: password_history_lock
 */
static void
check_password_history(const char *username, Oid roleid, const char *shadow_pass, const char *plain_pass)
{
	TimestampTz current_ts;
	bool        enable_password_reuse_days    = (password_reuse_days > 0);
	bool        enable_password_reuse_history = (password_reuse_history > 0);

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
				ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
				                errmsg("Cannot use the last %d used passwords", password_reuse_history)));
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
				                       password_reuse_days)));
			}
		}
	}

	/* Always insert password history */
	append_password_history_json(roleid, shadow_pass, current_ts, &err);

	warn_if_file_err(err, password_history_file, password_history_lock);

	LWLockRelease(password_history_lock);
}

/*
 * User cannot use the same password as the most recently used password.
 * Return true if check passed.
 */
static bool
check_last_n_password_json(const char *username, Oid roleid, const char *client_pass, password_check_err *err)
{
	bool        ret = true;
	yyjson_doc *doc;

	Assert(client_pass);

	doc = open_history_file(err);
	return_bool_if_err(err, false);

	yyjson_val *top_root = yyjson_doc_get_root(doc);

	char roleid_str[OID_LENGTH];
	pg_ltoa(roleid, roleid_str);
	yyjson_val *role_obj = yyjson_obj_get(top_root, roleid_str);

	if (role_obj)
	{
		yyjson_val *passwords_arr = yyjson_obj_get(role_obj, "passwords");
		if (!passwords_arr)
		{
			yyjson_doc_free(doc);
			return ret;
		}

		size_t arr_size = yyjson_arr_size(passwords_arr);
		size_t last_n   = password_reuse_history;
		size_t first_m  = 0;

		if (last_n < arr_size)
		{
			first_m = arr_size - last_n;
		}

		size_t      idx, idx_max;
		yyjson_val *val;
		yyjson_arr_foreach(passwords_arr, idx, idx_max, val)
		{
			if (idx < first_m)
			{
				continue;
			}

			yyjson_val *password  = yyjson_obj_get(val, "password");
			const char *_password = yyjson_get_str(password);
			char       *logdetail;

			if (plain_crypt_verify(username, _password, client_pass, (const char **)&logdetail) == STATUS_OK)
			{
				ret = false;
				break;
			}
		}
	}

	yyjson_doc_free(doc);

	return ret;
}

/*
 * User cannot use the same password as the password used in the last N days
 * Return true if check passed.
 */
static bool
check_password_within_days_json(const char *username, Oid roleid, const char *client_pass, password_check_err *err)
{
	bool        ret = true;
	TimestampTz begin_ts;
	TimestampTz current_ts;
	yyjson_doc *doc;

	current_ts = GetCurrentTimestamp();
	begin_ts   = TimestampTzPlusMilliseconds(current_ts, -(int64)password_reuse_days * SECS_PER_DAY * 1000);

	doc = open_history_file(err);
	return_bool_if_err(err, false);

	yyjson_val *top_root = yyjson_doc_get_root(doc);

	/* we should check whether it exists in the JSON file */
	char roleid_str[OID_LENGTH];
	pg_ltoa(roleid, roleid_str);
	yyjson_val *role_obj = yyjson_obj_get(top_root, roleid_str);
	if (!role_obj)
	{
		yyjson_doc_free(doc);
		return ret;
	}

	yyjson_val *passwords_arr = yyjson_obj_get(role_obj, "passwords");
	if (!passwords_arr)
	{
		yyjson_doc_free(doc);
		return ret;
	}

	size_t      idx, idx_max;
	yyjson_val *val;
	yyjson_arr_foreach(passwords_arr, idx, idx_max, val)
	{
		uint64_t ts = yyjson_get_uint(yyjson_obj_get(val, "created_at"));
		if (ts < begin_ts) continue;

		yyjson_val *password  = yyjson_obj_get(val, "password");
		const char *_password = yyjson_get_str(password);
		char       *logdetail;

		if (plain_crypt_verify(username, _password, client_pass, (const char **)&logdetail) == STATUS_OK)
		{
			ret = false;
			break;
		}
	}

	yyjson_doc_free(doc);
	return ret;
}

/*
 * Append password history for existed user
 * shadow_pass is already hashed
 */
static void
append_password_history_json(Oid roleid, const char *shadow_pass, TimestampTz created_at, password_check_err *err)
{
	yyjson_doc *doc_im;

	doc_im = open_history_file(err);
	return_if_err(err);

	yyjson_mut_doc *doc      = yyjson_doc_mut_copy(doc_im, NULL);
	yyjson_mut_val *top_root = yyjson_mut_doc_get_root(doc);

	/* For ALTER role, we should check whether it exists in the json file  */
	char roleid_str[OID_LENGTH];
	pg_ltoa(roleid, roleid_str);
	yyjson_mut_val *role_obj = yyjson_mut_obj_get(top_root, roleid_str);
	if (!role_obj)
	{
		role_obj                    = yyjson_mut_obj(doc);
		yyjson_mut_val *roleid_jstr = yyjson_mut_str(doc, roleid_str);
		yyjson_mut_obj_add(top_root, roleid_jstr, role_obj);
	}

	/* passwords[i] object, password field */
	yyjson_mut_val *password_obj = yyjson_mut_obj(doc);
	yyjson_mut_val *password_val = yyjson_mut_str(doc, shadow_pass);
	yyjson_mut_val *password_key = yyjson_mut_str(doc, "password");
	yyjson_mut_obj_add(password_obj, password_key, password_val);

	/* passwords[i] object, created_at field */
	yyjson_mut_obj_add_uint(doc, password_obj, "created_at", created_at);

	yyjson_mut_val *passwords_arr = yyjson_mut_obj_get(role_obj, "passwords");
	if (!passwords_arr)
	{
		passwords_arr = yyjson_mut_arr(doc);

		yyjson_mut_val *passwords_key = yyjson_mut_str(doc, "passwords");
		yyjson_mut_obj_add(role_obj, passwords_key, passwords_arr);
	}
	yyjson_mut_arr_append(passwords_arr, password_obj);

	free_doc_if_werr(password_history_file, err);
}

/*
 * This function is used for test
 * Update the created_at field in the second to last password history object for user in password_history_file
 */
static void
update_password_history_json(Oid roleid, TimestampTz created_at, password_check_err *err)
{
	yyjson_doc *doc_im;

	doc_im = open_history_file(err);
	return_if_err(err);

	yyjson_mut_doc *doc      = yyjson_doc_mut_copy(doc_im, NULL);
	yyjson_mut_val *top_root = yyjson_mut_doc_get_root(doc);

	char roleid_str[OID_LENGTH];
	pg_ltoa(roleid, roleid_str);
	yyjson_mut_val *role_obj = yyjson_mut_obj_get(top_root, roleid_str);
	if (!role_obj)
	{
		role_obj                    = yyjson_mut_obj(doc);
		yyjson_mut_val *roleid_jstr = yyjson_mut_str(doc, roleid_str);
		yyjson_mut_obj_add(top_root, roleid_jstr, role_obj);
	}

	yyjson_mut_val *passwords_arr = yyjson_mut_obj_get(role_obj, "passwords");
	if (!passwords_arr)
	{
		yyjson_mut_doc_free(doc);
		yyjson_doc_free(doc_im);
		return;
	}

	size_t len = yyjson_mut_arr_size(passwords_arr);

	yyjson_mut_val *password = yyjson_mut_arr_get(passwords_arr, len - 2);

	/* set created_at field */
	yyjson_mut_val *key = yyjson_mut_str(doc, "created_at");
	yyjson_mut_val *val = yyjson_mut_uint(doc, created_at);
	yyjson_mut_obj_put(password, key, val);

	yyjson_mut_arr_replace(passwords_arr, len - 2, password);

	free_doc_if_werr(password_history_file, err);
}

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
 * ========================================
 * Password allowlist related functions
 * ========================================
 */

/*
 * Append roleid to allow list for the specified feature key
 */
static void
append_password_allowlist_json(Oid roleid, const char *key, password_check_err *err)
{
	yyjson_doc *doc_im;

	doc_im = open_allowlist_file(err);
	if (err->code) return;

	yyjson_mut_doc *doc      = yyjson_doc_mut_copy(doc_im, NULL);
	yyjson_mut_val *top_root = yyjson_mut_doc_get_root(doc);

	yyjson_mut_val *role_arr = yyjson_mut_obj_get(top_root, key);
	if (!role_arr)
	{
		role_arr                 = yyjson_mut_arr(doc);
		yyjson_mut_val *key_jstr = yyjson_mut_str(doc, key);
		yyjson_mut_obj_add(top_root, key_jstr, role_arr);
	}

	bool            found = false;
	size_t          idx, idx_max;
	yyjson_mut_val *val;
	yyjson_mut_arr_foreach(role_arr, idx, idx_max, val)
	{
		if (roleid == yyjson_mut_get_uint(val))
		{
			found = true;
			break;
		}
	}

	if (!found)
	{
		yyjson_mut_arr_append(role_arr, yyjson_mut_uint(doc, roleid));

		free_doc_if_werr(password_allowlist_file, err);
	}

	yyjson_mut_doc_free(doc);
	yyjson_doc_free(doc_im);
}

/*
 * Remove roleid to allow list for the specified feature key
 */
static void
remove_password_allowlist_json(Oid roleid, const char *key, password_check_err *err)
{
	yyjson_doc *doc_im;

	doc_im = open_allowlist_file(err);
	if (err->code) return;

	yyjson_mut_doc *doc      = yyjson_doc_mut_copy(doc_im, NULL);
	yyjson_mut_val *top_root = yyjson_mut_doc_get_root(doc);

	yyjson_mut_val *role_arr = yyjson_mut_obj_get(top_root, key);
	if (!role_arr)
	{
		role_arr                 = yyjson_mut_obj(doc);
		yyjson_mut_val *key_jstr = yyjson_mut_str(doc, key);
		yyjson_mut_obj_add(top_root, key_jstr, role_arr);
	}

	bool            found = false;
	size_t          idx, idx_max, idx_remove;
	yyjson_mut_val *val;
	yyjson_mut_arr_foreach(role_arr, idx, idx_max, val)
	{
		if (roleid == yyjson_mut_get_uint(val))
		{
			found      = true;
			idx_remove = idx;
			break;
		}
	}

	if (found)
	{
		yyjson_mut_arr_remove(role_arr, idx_remove);

		free_doc_if_werr(password_allowlist_file, err);
	}

	yyjson_mut_doc_free(doc);
	yyjson_doc_free(doc_im);
}

/*
 * Check whether roleid is in the allow list
 * Return true if it is already in the allow list.
 */
static bool
check_password_allowlist_json(Oid roleid, const char *key, password_check_err *err)
{
	bool        ret = false;
	yyjson_doc *doc;

	doc = open_allowlist_file(err);
	if (err->code) return false;

	yyjson_val *top_root = yyjson_doc_get_root(doc);

	yyjson_val *role_arr = yyjson_obj_get(top_root, key);
	if (!role_arr)
	{
		yyjson_doc_free(doc);
		return ret;
	}

	size_t      idx, idx_max;
	yyjson_val *val;
	yyjson_arr_foreach(role_arr, idx, idx_max, val)
	{
		if (roleid == yyjson_get_uint(val))
		{
			ret = true;
			break;
		}
	}

	yyjson_doc_free(doc);
	return ret;
}

/*
 * Check whether "roleid" is in allow list for feature "key"
 *
 * Required locks: password_allowlist_lock
 */
static bool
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
static void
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
static void
remove_from_allowlist_user(Oid roleid, const char *key)
{
	LWLockAcquire(password_allowlist_lock, LW_EXCLUSIVE);

	password_check_err err = {0, NULL};
	remove_password_allowlist_json(roleid, key, &err);

	warn_if_file_err(err, password_allowlist_file, password_allowlist_lock);

	LWLockRelease(password_allowlist_lock);
}

static void
show_allowlist_tuplestore(Oid role_id, const char *feature_key, Tuplestorestate *tupstore, TupleDesc *tupdesc,
                          password_check_err *err)
{
	yyjson_doc *doc_im;

	doc_im = open_allowlist_file(err);
	if (err->code) return;

	bool is_all_features = exception_all_show(feature_key);
	bool is_all_roles    = (role_id == InvalidOid);

	yyjson_val *top_root = yyjson_doc_get_root(doc_im);

	size_t      idx, idx_max;
	yyjson_val *key, *val;

	yyjson_obj_foreach(top_root, idx, idx_max, key, val)
	{
		const char *_feature_key = yyjson_get_str(key);

		if (!is_all_features && strcmp(_feature_key, feature_key) != 0) continue;

		yyjson_val *role_arr = val;
		size_t      idx2, idx_max2;
		yyjson_val *val2;
		yyjson_arr_foreach(role_arr, idx2, idx_max2, val2)
		{
			Oid   roleid = yyjson_get_uint(val2);
			Datum values[ADVANCED_PASSWORD_CHECK_EXCEPTION_SHOW_COLS];
			bool  nulls[ADVANCED_PASSWORD_CHECK_EXCEPTION_SHOW_COLS] = {false};

			if (!is_all_roles && roleid != role_id) continue;

			MemSet(values, 0, sizeof(values));

			values[0]      = ObjectIdGetDatum(roleid);
			char *username = GetUserNameFromIdMisingOk(roleid);
			values[1]      = CStringGetTextDatum(username);
			values[2]      = CStringGetTextDatum(_feature_key);
			pfree(username);

			tuplestore_putvalues(tupstore, *tupdesc, values, nulls);
		}
	}

	yyjson_doc_free(doc_im);
}

/*
 * Get user name from user oid
 *
 * We do not want this function ereport, so I copy the function
 * GetUserNameFromId from miscinit.c here
 */
static char *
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

static bool
exception_all_show(const char *key)
{
	return strlen(key) == 0;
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
		show_allowlist_tuplestore(roleid, feature_key, tupstore, &tupdesc, &err);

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
 * ========================================
 * Block user related functions
 * ========================================
 */

/*
 * Count consecutive failed login for a user
 * Return true if the number of	 consecutive failed logins greater or
 * equal to password_login_attempts
 */
static bool
count_failed_login(Oid roleid, char *remote_host, password_check_err *err)
{
	yyjson_doc *doc = open_login_events_file(err);
	return_bool_if_err(err, false);

	yyjson_val *top_root = yyjson_doc_get_root(doc);

	char roleid_str[OID_LENGTH];
	pg_ltoa(roleid, roleid_str);
	yyjson_val *role_obj = yyjson_obj_get(top_root, roleid_str);
	if (!role_obj)
	{
		yyjson_doc_free(doc);
		return false;
	}

	yyjson_val *events_arr = yyjson_obj_get(role_obj, "events");
	if (!events_arr)
	{
		yyjson_doc_free(doc);
		return false;
	}

	int         match_count = 0;
	size_t      idx, idx_max;
	yyjson_val *val;
	yyjson_arr_foreach(events_arr, idx, idx_max, val)
	{
		// If lockout_duration is enabled, we need to check the timestamp in events
		// If current_ts - lockout_duration * SECS_PER_MINUTE * 1000 > ts, then we can skip this event
		if (lockout_duration > 0)
		{
			TimestampTz ts         = yyjson_get_uint(yyjson_obj_get(val, "ts"));
			TimestampTz current_ts = GetCurrentTimestamp();
			if (TimestampDifferenceExceeds(ts, current_ts, lockout_duration * SECS_PER_MINUTE * 1000))
			{
				continue;
			}
		}

		if (enable_password_login_attempts_role_only || yyjson_equals_str(yyjson_obj_get(val, "ip"), remote_host))
		{
			++match_count;
			if (match_count >= password_login_attempts) break;
		}
	}

	yyjson_doc_free(doc);
	return match_count >= password_login_attempts;
}

/*
 * If user login failed, then append an object to events array
 */
static void
append_failed_login_events(Oid roleid, char *remote_host, password_check_err *err)
{
	yyjson_doc *doc_im = open_login_events_file(err);
	return_if_err(err);

	yyjson_mut_doc *doc      = yyjson_doc_mut_copy(doc_im, NULL);
	yyjson_mut_val *top_root = yyjson_mut_doc_get_root(doc);

	char roleid_str[OID_LENGTH];
	pg_ltoa(roleid, roleid_str);
	yyjson_mut_val *role_obj = yyjson_mut_obj_get(top_root, roleid_str);
	if (!role_obj)
	{
		role_obj                    = yyjson_mut_obj(doc);
		yyjson_mut_val *roleid_jstr = yyjson_mut_str(doc, roleid_str);
		yyjson_mut_obj_add(top_root, roleid_jstr, role_obj);
	}

	/* events[i] object, ts and ip field */
	TimestampTz     current_ts = GetCurrentTimestamp();
	yyjson_mut_val *event_obj  = yyjson_mut_obj(doc);
	yyjson_mut_obj_add_uint(doc, event_obj, "ts", current_ts);
	yyjson_mut_obj_add_str(doc, event_obj, "ip", remote_host);

	yyjson_mut_val *events_arr = yyjson_mut_obj_get(role_obj, "events");
	if (!events_arr)
	{
		events_arr = yyjson_mut_arr(doc);

		yyjson_mut_val *events_key = yyjson_mut_str(doc, "events");
		yyjson_mut_obj_add(role_obj, events_key, events_arr);
	}
	yyjson_mut_arr_append(events_arr, event_obj);

	free_doc_if_werr(login_events_file, err);
}

/*
 * If the number of consecutive failed login >= password_login_attempts, append it
 * to block_list to block the user
 */
static void
append_block_list(Oid roleid, char *remote_host, password_check_err *err)
{
	yyjson_doc *doc_im = open_block_list_file(err);
	return_if_err(err);

	yyjson_mut_doc *doc      = yyjson_doc_mut_copy(doc_im, NULL);
	yyjson_mut_val *top_root = yyjson_mut_doc_get_root(doc);

	char roleid_str[OID_LENGTH];
	pg_ltoa(roleid, roleid_str);
	yyjson_mut_val *role_obj = yyjson_mut_obj_get(top_root, roleid_str);
	if (!role_obj)
	{
		role_obj                    = yyjson_mut_obj(doc);
		yyjson_mut_val *roleid_jstr = yyjson_mut_str(doc, roleid_str);
		yyjson_mut_obj_add(top_root, roleid_jstr, role_obj);
	}

	/* clients[i] object, fill field */
	TimestampTz     current_ts = GetCurrentTimestamp();
	yyjson_mut_val *client_obj = yyjson_mut_obj(doc);
	yyjson_mut_obj_add_uint(doc, client_obj, "ts", current_ts);
	yyjson_mut_obj_add_str(doc, client_obj, "ip", remote_host);

	if (enable_password_login_attempts_role_only)
		yyjson_mut_obj_add_uint(doc, client_obj, "type", BLOCK_BY_ROLE);
	else
		yyjson_mut_obj_add_uint(doc, client_obj, "type", BLOCK_BY_ROLE_IP);

	if (lockout_duration > 0)
	{
		current_ts = GetCurrentTimestamp();
		TimestampTz block_until_ts =
		        TimestampTzPlusMilliseconds(current_ts, (int64)lockout_duration * SECS_PER_MINUTE * 1000);
		yyjson_mut_obj_add_uint(doc, client_obj, "until", block_until_ts);
	}

	yyjson_mut_val *clients_arr = yyjson_mut_obj_get(role_obj, "clients");
	if (!clients_arr)
	{
		clients_arr = yyjson_mut_arr(doc);

		yyjson_mut_val *clients_key = yyjson_mut_str(doc, "clients");
		yyjson_mut_obj_add(role_obj, clients_key, clients_arr);
	}
	yyjson_mut_arr_append(clients_arr, client_obj);

	free_doc_if_werr(block_list_file, err);
}

/*
 * If user login success, delete failed previous failed logins
 * If all is true, remove the key-value for the user. This means remove all of
 * the login events for the specified user.
 */
static void
delete_failed_login_events(Oid roleid, char *remote_host, bool all, password_check_err *err)
{
	yyjson_doc *doc_im = open_login_events_file(err);
	return_if_err(err);

	yyjson_mut_doc *doc      = yyjson_doc_mut_copy(doc_im, NULL);
	yyjson_mut_val *top_root = yyjson_mut_doc_get_root(doc);

	/* remove the key-value pair for the user */
	char roleid_str[OID_LENGTH];
	pg_ltoa(roleid, roleid_str);

	if (enable_password_login_attempts_role_only || all)
	{
		yyjson_mut_obj_remove_str(top_root, roleid_str);
	}
	else
	{
		/*
		 * Delete only the failed login events specified by role_id + remote_host
		 * Because GUC enable_password_login_attempts_role_only is off, we only need to
		 * remove those event objects in the array role_obj.events where
		 * remote_host == event.ip
		 */
		yyjson_mut_val *role_obj   = yyjson_mut_obj_get(top_root, roleid_str);
		yyjson_mut_val *events_arr = NULL;
		if (role_obj) events_arr = yyjson_mut_obj_get(role_obj, "events");

		if (role_obj && events_arr)
		{
			yyjson_mut_val *new_events_arr = yyjson_mut_arr(doc);

			size_t          idx, idx_max;
			yyjson_mut_val *val;
			yyjson_mut_arr_foreach(events_arr, idx, idx_max, val)
			{
				if (!yyjson_mut_equals_str(yyjson_mut_obj_get(val, "ip"), remote_host))
				{
					yyjson_mut_arr_append(new_events_arr, yyjson_mut_val_mut_copy(doc, val));
				}
			}

			if (yyjson_mut_arr_size(new_events_arr) < yyjson_mut_arr_size(events_arr))
			{
				yyjson_mut_val *events_key = yyjson_mut_str(doc, "events");
				yyjson_mut_obj_put(role_obj, events_key, new_events_arr);
			}

			events_arr = yyjson_mut_obj_get(role_obj, "events");
			if (events_arr && yyjson_mut_arr_size(events_arr) == 0)
			{
				/* events is empty, remove the whole key-value */
				yyjson_mut_obj_remove_str(top_root, roleid_str);
			}
		}
	}

	free_doc_if_werr(login_events_file, err);
}

/*
 * This function is used for test
 * Change the 'ts' field of the login events for roleid
 */
static void
update_login_events_ts(Oid roleid, const char *remote_host, BlockUserType btype, TimestampTz fail_ts,
                       password_check_err *err)
{
	yyjson_doc *doc_im = open_login_events_file(err);
	return_if_err(err);

	yyjson_mut_doc *doc      = yyjson_doc_mut_copy(doc_im, NULL);
	yyjson_mut_val *top_root = yyjson_mut_doc_get_root(doc);

	char roleid_str[OID_LENGTH];
	pg_ltoa(roleid, roleid_str);
	yyjson_mut_val *role_obj = yyjson_mut_obj_get(top_root, roleid_str);
	if (!role_obj) return;

	yyjson_mut_val *events_arr = yyjson_mut_obj_get(role_obj, "events");
	if (!events_arr || yyjson_mut_arr_size(events_arr) == 0) return;

	size_t          idx, idx_max;
	yyjson_mut_val *val;

	yyjson_mut_arr_foreach(events_arr, idx, idx_max, val)
	{
		yyjson_mut_val *key         = yyjson_mut_str(doc, "ts");
		yyjson_mut_val *fail_ts_val = yyjson_mut_uint(doc, fail_ts);
		yyjson_mut_obj_put(val, key, fail_ts_val);

		yyjson_mut_arr_replace(events_arr, idx, val);
	}

	free_doc_if_werr(login_events_file, err);
}

/*
 * Required locks: login_block_lock
 */
static void
check_consecutive_failing_login(Port *port, int status)
{
	Oid                roleid;
	password_check_err err = {0, NULL};

	/* roleid must exist for login users */
	roleid = get_role_oid(port->user_name, false);

	LWLockAcquire(login_block_lock, LW_EXCLUSIVE);

	if (user_is_blocked(roleid, port->remote_host, &err))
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
			append_failed_login_events(roleid, port->remote_host, &err);
			warn_if_file_err(err, login_events_file, login_block_lock);

			if (count_failed_login(roleid, port->remote_host, &err))
			{
				append_block_list(roleid, port->remote_host, &err);
				warn_if_file_err(err, block_list_file, login_block_lock);
			}
			else
				warn_if_file_err(err, login_events_file, login_block_lock);
		}
		else if (status == STATUS_OK)
		{
			/* user login succeed, we need to delete the failed login events for it */
			delete_failed_login_events(roleid, port->remote_host, false, &err);
			warn_if_file_err(err, login_events_file, login_block_lock);

			/* user login succeed, remove the expired block object in the block list */
			BlockUserType btype = BLOCK_BY_ROLE_IP;

			if (enable_password_login_attempts_role_only) btype = BLOCK_BY_ROLE;

			unblock_user(roleid, port->remote_host, btype, &err);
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

	unblock_user(roleid, remote_host, btype, &err);
	if (err.code)
	{
		LWLockRelease(login_block_lock);
		_apc_free_text1(username);
		ereport(ERROR, (errcode(ERRCODE_INTERNAL_ERROR), errmsg(file_err_msg, block_list_file, err.code, err.msg)));
	}

	delete_failed_login_events(roleid, (char *)remote_host, false, &err);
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
 * Unblock a user
 */
static void
unblock_user(Oid roleid, const char *remote_host, BlockUserType btype, password_check_err *err)
{
	yyjson_doc *doc_im = open_block_list_file(err);
	return_if_err(err);

	yyjson_mut_doc *doc      = yyjson_doc_mut_copy(doc_im, NULL);
	yyjson_mut_val *top_root = yyjson_mut_doc_get_root(doc);

	/* remove the key-value pair for the user */
	char roleid_str[OID_LENGTH];
	pg_ltoa(roleid, roleid_str);

	/* unblock by role: remove the key-value */
	if (btype == BLOCK_BY_ROLE)
	{
		yyjson_mut_obj_remove_str(top_root, roleid_str);
	}
	else
	{
		yyjson_mut_val *role_obj    = yyjson_mut_obj_get(top_root, roleid_str);
		yyjson_mut_val *clients_arr = NULL;
		if (role_obj) clients_arr = yyjson_mut_obj_get(role_obj, "clients");

		if (role_obj && clients_arr && yyjson_mut_arr_size(clients_arr) > 0)
		{
			size_t          idx, idx_max;
			int             del_idx = -1;
			yyjson_mut_val *val;
			yyjson_mut_arr_foreach(clients_arr, idx, idx_max, val)
			{
				if (yyjson_mut_equals_str(yyjson_mut_obj_get(val, "ip"), remote_host) &&
				    yyjson_mut_get_uint(yyjson_mut_obj_get(val, "type")) == btype)
				{
					del_idx = (int)idx;
					break;
				}
			}

			if (del_idx != -1)
			{
				yyjson_mut_arr_remove(clients_arr, del_idx);
			}

			if (yyjson_mut_arr_size(clients_arr) == 0)
			{
				/* clients is empty, remove the whole key-value */
				yyjson_mut_obj_remove_str(top_root, roleid_str);
			}
		}
	}

	free_doc_if_werr(block_list_file, err);
}

/*
 * Check whether user is in block list
 * return true if it is blocked
 */
static bool
user_is_blocked(Oid roleid, char *remote_host, password_check_err *err)
{
#define free_return_bool(_doc, _bool_value) \
	do                                      \
	{                                       \
		yyjson_doc_free(_doc);              \
		return (_bool_value);               \
	} while (false)

	yyjson_doc *doc = open_block_list_file(err);
	return_bool_if_err(err, false);

	yyjson_val *top_root = yyjson_doc_get_root(doc);

	char roleid_str[OID_LENGTH];
	pg_ltoa(roleid, roleid_str);
	yyjson_val *role_obj = yyjson_obj_get(top_root, roleid_str);

	if (!role_obj) free_return_bool(doc, false);

	yyjson_val *clients_arr = yyjson_obj_get(role_obj, "clients");
	if (!clients_arr || yyjson_arr_size(clients_arr) == 0) free_return_bool(doc, false);

	TimestampTz current_ts = GetCurrentTimestamp();
	TimestampTz block_until_ts;

	/* Whether there is a client is blocked */
	bool client_is_blocked = false;

	size_t      idx, idx_max;
	yyjson_val *val;
	yyjson_arr_foreach(clients_arr, idx, idx_max, val)
	{
		bool        valid_block = false;
		yyjson_val *_until      = yyjson_obj_get(val, "until");

		if (!_until)
		{
			/* This client is locked forever */
			valid_block       = true;
			client_is_blocked = true;
		}
		else
		{
			block_until_ts = yyjson_get_uint(_until);

			if (block_until_ts > current_ts)
			{
				valid_block       = true;
				client_is_blocked = true;
			}
		}

		/*
		 * clients array is not empty, there are some client is blocked,
		 * then the role is blocked
		 */
		if (enable_password_login_attempts_role_only && client_is_blocked) free_return_bool(doc, true);

		/* client match and blocking is valid */
		if (valid_block && yyjson_equals_str(yyjson_obj_get(val, "ip"), remote_host)) free_return_bool(doc, true);
	}

	free_return_bool(doc, false);
}

/*
 * This function is used for test
 * Change the 'until' field of the block object for roleid
 */
static void
update_block_list_until(Oid roleid, const char *remote_host, BlockUserType btype, TimestampTz until_ts,
                        password_check_err *err)
{
	yyjson_doc *doc_im = open_block_list_file(err);
	return_if_err(err);

	yyjson_mut_doc *doc      = yyjson_doc_mut_copy(doc_im, NULL);
	yyjson_mut_val *top_root = yyjson_mut_doc_get_root(doc);

	char roleid_str[OID_LENGTH];
	pg_ltoa(roleid, roleid_str);
	yyjson_mut_val *role_obj = yyjson_mut_obj_get(top_root, roleid_str);
	if (!role_obj) return;

	yyjson_mut_val *clients_arr = yyjson_mut_obj_get(role_obj, "clients");
	if (!clients_arr || yyjson_mut_arr_size(clients_arr) == 0) return;

	size_t          idx, idx_max;
	yyjson_mut_val *key;
	yyjson_mut_val *val;
	bool            found = false;
	size_t          update_idx;

	if (btype == BLOCK_BY_ROLE)
	{
		yyjson_mut_val *block_obj = yyjson_mut_arr_get(clients_arr, 0);

		key = yyjson_mut_str(doc, "until");
		val = yyjson_mut_uint(doc, until_ts);
		yyjson_mut_obj_put(block_obj, key, val);

		yyjson_mut_arr_replace(clients_arr, 0, block_obj);
	}
	else
	{
		yyjson_mut_arr_foreach(clients_arr, idx, idx_max, val)
		{
			yyjson_mut_val *_until = yyjson_mut_obj_get(val, "until");
			if (!_until) continue;

			if (yyjson_mut_equals_str(yyjson_mut_obj_get(val, "ip"), remote_host) &&
			    yyjson_mut_get_uint(yyjson_mut_obj_get(val, "type")) == btype)
			{
				update_idx = idx;
				found      = true;
				break;
			}
		}

		if (found)
		{
			yyjson_mut_val *block_obj = yyjson_mut_arr_get(clients_arr, update_idx);

			key = yyjson_mut_str(doc, "until");
			val = yyjson_mut_uint(doc, until_ts);
			yyjson_mut_obj_put(block_obj, key, val);

			yyjson_mut_arr_replace(clients_arr, update_idx, block_obj);
		}
	}

	free_doc_if_werr(block_list_file, err);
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
	update_block_list_until(roleid, remote_host, btype, ts, &err);

	if (err.code)
	{
		LWLockRelease(login_block_lock);

		ereport(ERROR, (errcode(ERRCODE_INTERNAL_ERROR), errmsg(file_err_msg, block_list_file, err.code, err.msg)));
	}

	update_login_events_ts(roleid, remote_host, btype, ts, &err);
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
