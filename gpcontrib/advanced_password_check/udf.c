#include "udf.h"

#if PG_VERSION_NUM <= 129999
#include "catalog/pg_type.h"
#else
#include "catalog/pg_type_d.h"
#endif

PG_MODULE_MAGIC;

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
			ereport(ERROR, (errcode(ERRCODE_INTERNAL_ERROR), errmsg(file_err_msg, password_allowlist_file, err.code, err.msg)));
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

// Function to update policy value
Datum
update_password_policy(PG_FUNCTION_ARGS)
{
	if (!superuser())
	{
		ereport(ERROR,
		        (errcode(ERRCODE_INSUFFICIENT_PRIVILEGE), errmsg("Must be superuser to update password policy")));
	}

	if (PG_ARGISNULL(1))
	{
		ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Policy value cannot be NULL")));
	}

	const char        *policy_name = text_to_cstring(PG_GETARG_TEXT_PP(0));
	const char        *role_name   = text_to_cstring(PG_GETARG_TEXT_PP(2));
	password_check_err err         = {0, NULL};
	PolicyValueType    policy_type = get_policy_type(policy_name);

	Oid roleid = get_role_oid(role_name, false);

	LWLockAcquire(password_policy_lock, LW_EXCLUSIVE);

	Oid typeid = get_fn_expr_argtype(fcinfo->flinfo, 1);

	switch (policy_type)
	{
		case POLICY_TYPE_STRING: {
			if (typeid != TEXTOID)
			{
				LWLockRelease(password_policy_lock);
				ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("policy '%s' only accept TEXT", role_name)));
			}
			char *policy_value = text_to_cstring(PG_GETARG_TEXT_PP(1));
			update_policy_json(roleid, policy_name, POLICY_TYPE_STRING, policy_value, &err);
			break;
		}
		case POLICY_TYPE_INTEGER: {
			if (typeid != INT4OID)
			{
				LWLockRelease(password_policy_lock);
				ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("policy '%s' only accept INT4", role_name)));
			}
			int policy_value = PG_GETARG_INT32(1);
			update_policy_json(roleid, policy_name, POLICY_TYPE_INTEGER, &policy_value, &err);
			break;
		}
		case POLICY_TYPE_BOOLEAN: {
			if (typeid != BOOLOID)
			{
				LWLockRelease(password_policy_lock);
				ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("policy '%s' only accept BOOLO", role_name)));
			}
			bool policy_value = PG_GETARG_BOOL(1);
			update_policy_json(roleid, policy_name, POLICY_TYPE_BOOLEAN, &policy_value, &err);
			break;
		}
		case POLICY_TYPE_INVALID: {
			_apc_free_text2(policy_name, role_name);
			LWLockRelease(password_policy_lock);
			ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Invalid policy name")));
			break;
		}
	}

	if (err.code)
	{
		LWLockRelease(password_policy_lock);
		_apc_free_text2(policy_name, role_name);
		ereport(ERROR, (errcode(ERRCODE_INTERNAL_ERROR), errmsg(file_err_msg, policy_file, err.code, err.msg)));
	}

	LWLockRelease(password_policy_lock);

	reload_password_policy(roleid);

	PG_RETURN_VOID();
}

Datum
remove_password_policy(PG_FUNCTION_ARGS)
{
	if (!superuser())
	{
		ereport(ERROR,
		        (errcode(ERRCODE_INSUFFICIENT_PRIVILEGE), errmsg("Must be superuser to remove password policy")));
	}

	const char        *policy_name = text_to_cstring(PG_GETARG_TEXT_PP(0));
	const char        *role_name   = text_to_cstring(PG_GETARG_TEXT_PP(1));
	password_check_err err         = {0, NULL};

	if (!is_valid_policy_name(policy_name) && strcmp("all", policy_name) != 0)
	{
		_apc_free_text2(policy_name, role_name);
		ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Invalid policy name")));
	}

	Oid roleid = get_role_oid(role_name, false);

	LWLockAcquire(password_policy_lock, LW_EXCLUSIVE);

	update_policy_json(roleid, policy_name, POLICY_TYPE_INVALID, NULL, &err);

	if (err.code)
	{
		LWLockRelease(password_policy_lock);
		_apc_free_text2(policy_name, role_name);
		ereport(ERROR, (errcode(ERRCODE_INTERNAL_ERROR), errmsg(file_err_msg, policy_file, err.code, err.msg)));
	}

	LWLockRelease(password_policy_lock);
	_apc_free_text2(policy_name, role_name);

	reload_password_policy(roleid);

	PG_RETURN_VOID();
}

/* show password policy for role. The first column is role_name, the second column is policy name, the third column is
 * policy value */
Datum
show_password_policy(PG_FUNCTION_ARGS)
{
	const char      *role_name = NULL;
	ReturnSetInfo   *rsinfo    = (ReturnSetInfo *)fcinfo->resultinfo;
	TupleDesc        tupdesc;
	Tuplestorestate *tupstore;
	MemoryContext    per_query_ctx;
	MemoryContext    oldcontext;

	if (!superuser())
	{
		ereport(ERROR, (errcode(ERRCODE_INSUFFICIENT_PRIVILEGE), errmsg("Must be superuser to show password policy")));
	}

	/* check to see if caller supports us returning a tuplestore */
	if (rsinfo == NULL || !IsA(rsinfo, ReturnSetInfo))
		ereport(ERROR, (errcode(ERRCODE_FEATURE_NOT_SUPPORTED),
		                errmsg("show_password_policy function called in context that cannot accept a set")));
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

	role_name  = text_to_cstring(PG_GETARG_TEXT_PP(0));
	Oid roleid = InvalidOid;
	/* we will show settings of all users if role_name is "all" */
	if (strcmp(role_name, "all") != 0)
	{
		roleid = get_role_oid(role_name, false);
	}

	reload_password_policy(roleid);

	LWLockAcquire(password_policy_lock, LW_EXCLUSIVE);

	password_check_err err = {0, NULL};
	get_password_policy_tuplestore_json(roleid, tupstore, &tupdesc, &err);

	if (err.code)
	{
		LWLockRelease(password_policy_lock);
		_apc_free_text1(role_name);
		ereport(ERROR, (errcode(ERRCODE_INTERNAL_ERROR), errmsg(file_err_msg, policy_file, err.code, err.msg)));
	}

	LWLockRelease(password_policy_lock);
	_apc_free_text1(role_name);

	PG_RETURN_VOID();
}
