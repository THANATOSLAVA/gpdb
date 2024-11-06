#ifndef PASSWORD_CHECK_COMMON_H
#define PASSWORD_CHECK_COMMON_H

#include "postgres.h"
#include "yyjson.h"

#include "utils/timestamp.h"
#include "libpq/crypt.h"
#include "executor/spi.h"
#include "catalog/pg_authid.h"
#include "utils/syscache.h"
#include "postgres_ext.h"
#include "miscadmin.h"
#include "utils/builtins.h"
#include "storage/lwlock.h"
#include "utils/acl.h"
#include "libpq/libpq.h"
#include "fmgr.h"
#include "funcapi.h"

/* GUC variables */
extern int   password_min_len;
extern int   password_max_len;
extern bool  password_lower_case;
extern bool  password_upper_case;
extern bool  password_special;
extern bool  password_numbers;
extern char *password_special_chars;
/* password expiration */
extern int password_max_age;
/* password history */
extern int password_reuse_days;
extern int password_reuse_history;
/* block users */
extern int password_login_attempts;
/* Enable this variable by default. Remove this GUC now and maybe we will add this GUC back in future */
extern bool enable_password_login_attempts_role_only;
/* specify the number of minutes the account will be locked after
   consecutive login failures. 0 indicates lock forever. */
extern int         lockout_duration;
extern const char *file_err_msg;

extern LWLock *password_allowlist_lock;
extern LWLock *password_history_lock;
extern LWLock *password_expiration_lock;
extern LWLock *login_block_lock;
extern LWLock *password_policy_lock;

extern const char *const feature_key_history_n;
extern const char *const feature_key_password_reuse_days;
extern const char *const feature_key_valid_until;
extern const char *const feature_key_password_login_attempts;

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

extern pcheck_saved at_create_role;

/* length of signed 32-bit + leading sign + trailing NUL. */
#define OID_LENGTH 12
#define INT32_LENGTH 12

#define ADVANCED_PASSWORD_CHECK_EXCEPTION_SHOW_COLS 3
#define ADVANCED_PASSWORD_CHECK_STATUS_COLS 12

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

typedef struct password_check_policy
{
	int   min_len;
	int   max_len;
	bool  lower_case;
	bool  upper_case;
	bool  special;
	bool  numbers;
	char *special_chars;

	int max_age;
	int reuse_days;
	int reuse_history;
	int login_attempts;
	int lockout_duration;
} password_check_policy;

void init_password_check_policy(password_check_policy *policy);

extern password_check_policy password_check_policy_role;

// Enum for value types
typedef enum
{
	POLICY_TYPE_STRING,
	POLICY_TYPE_INTEGER,
	POLICY_TYPE_BOOLEAN,
	POLICY_TYPE_INVALID
} PolicyValueType;

/* helper macros to make code shorter */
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

char *GetUserNameFromIdMisingOk(Oid roleid);

bool            array_contains(const char *arr[], int size, const char *str);
bool            is_valid_policy_name(const char *name);
PolicyValueType get_policy_type(const char *name);

Datum _int_to_text_datum(int val);
Datum _bool_to_text_datum(bool val);

#endif // PASSWORD_CHECK_COMMON_H
