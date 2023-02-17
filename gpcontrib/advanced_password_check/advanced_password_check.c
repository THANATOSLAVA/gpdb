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

#include <ctype.h>

#ifdef USE_CRACKLIB
#include <crack.h>
#endif

#include "commands/user.h"
#include "fmgr.h"

#if GP_VERSION_NUM >= 70000
#include "common/md5.h"
#else
#include "libpq/md5.h"
#endif

#include "lib/stringinfo.h"
#include "utils/guc.h"
#include "utils/timestamp.h"

PG_MODULE_MAGIC;

/* GUC variables */
static int password_min_len = 8;
static int password_max_len = 15;
static int max_exp_days = 90;
static bool enable_max_exp_days = false;
static bool password_lower_case = true;
static bool password_upper_case = true;
static bool password_special = true;
static bool password_numbers = true;
static char *password_special_chars = "!@#$%^&*()_+{}|<>?=";

/*
 * Flags to check contents of plain text passwords, which allow tracking
 * of restrictions more easily.
 */
#define PASSWORD_HAS_LOWER 0x0001	/* Lower-case character */
#define PASSWORD_HAS_UPPER 0x0002	/* Upper-case character */
#define PASSWORD_HAS_SPECIAL 0x0004 /* Special character */
#define PASSWORD_HAS_NUMBER 0x0008	/* Number */

/* Original Hook */
static check_password_hook_type original_check_password_hook = NULL;

static void check_valid_until(Datum validuntil_time, bool validuntil_null);

extern void _PG_init(void);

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
	int			namelen		  = strlen(username);
	int			pwdlen		  = strlen(password);
	char		encrypted[MD5_PASSWD_LEN + 1];
	int			i;
	int			password_flag = 0;

	if (original_check_password_hook)
	{
		(*original_check_password_hook)(
			username, password, password_type, validuntil_time, validuntil_null);
	}

	check_valid_until(validuntil_time, validuntil_null);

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

	/* all checks passed, password is ok */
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
check_valid_until(Datum validuntil_time,
				  bool validuntil_null)
{
	TimestampTz current_ts;
	TimestampTz validuntil_ts;
	TimestampTz expiration_ts;
	long		secs;
	int			microsecs;

	current_ts = GetCurrentTimestamp();

	if (enable_max_exp_days)
	{
		if (validuntil_null)
		{
			ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
							errmsg("'VALID UNTIL' option must be provided because advanced_password_check.enable_max_exp_days is set to on.")));
		}
		else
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

	/* activate password checks when the module is loaded */
	original_check_password_hook = check_password_hook;
	check_password_hook = check_password;
}
