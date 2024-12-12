#include "model.h"

char *password_json_dir = "gp_extensions/advanced_password_check";

const char *password_history_file    = "gp_password_history.json";
const char *password_expiration_file = "gp_password_expiration.json";
const char *password_allowlist_file  = "gp_password_allowlist.json";
const char *login_events_file        = "gp_failed_login_events.json";
const char *block_list_file          = "gp_block_list.json";
const char *policy_file              = "gp_policy.json";

/*
 * ========================================
 * Data Access Functions
 * ========================================
 */

/* err should be checked in the caller function */
void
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
yyjson_doc *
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
yyjson_doc *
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
yyjson_doc *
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
yyjson_doc *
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
yyjson_doc *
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
yyjson_doc *
open_block_list_file(password_check_err *err)
{
	return open_json_file(block_list_file, err);
}

/*
 * delete key-value pair for roleid in the JOSN file
 */
void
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
void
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

	current_ts = GetCurrentTimestamp();
	expiration_ts =
		TimestampTzPlusMilliseconds(current_ts, (int64)password_check_policy_role.max_age * SECS_PER_DAY * 1000);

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
bool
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
 * User cannot use the same password as the most recently used password.
 * Return true if check passed.
 */
bool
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
		size_t last_n   = password_check_policy_role.reuse_history;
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
bool
check_password_within_days_json(const char *username, Oid roleid, const char *client_pass, password_check_err *err)
{
	bool        ret = true;
	TimestampTz begin_ts;
	TimestampTz current_ts;
	yyjson_doc *doc;

	current_ts = GetCurrentTimestamp();
	begin_ts   = TimestampTzPlusMilliseconds(current_ts,
											-(int64)password_check_policy_role.reuse_days * SECS_PER_DAY * 1000);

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
void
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
void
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
 * ========================================
 * Password allowlist related functions
 * ========================================
 */

/*
 * Append roleid to allow list for the specified feature key
 */
void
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
void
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
bool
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

void
show_allowlist_tuplestore_json(Oid role_id, const char *feature_key, Tuplestorestate *tupstore, TupleDesc *tupdesc,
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

bool
exception_all_show(const char *key)
{
	return strlen(key) == 0;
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
bool
count_failed_login_json(Oid roleid, char *remote_host, password_check_err *err)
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
		if (password_check_policy_role.lockout_duration > 0)
		{
			TimestampTz ts         = yyjson_get_uint(yyjson_obj_get(val, "ts"));
			TimestampTz current_ts = GetCurrentTimestamp();
			if (TimestampDifferenceExceeds(ts, current_ts,
												password_check_policy_role.lockout_duration * SECS_PER_MINUTE * 1000))
			{
				continue;
			}
		}

		if (enable_password_login_attempts_role_only || yyjson_equals_str(yyjson_obj_get(val, "ip"), remote_host))
		{
			++match_count;
			if (match_count >= password_check_policy_role.login_attempts) break;
		}
	}

	yyjson_doc_free(doc);
	return match_count >= password_check_policy_role.login_attempts;
}

/*
 * If user login failed, then append an object to events array
 */
void
append_failed_login_events_json(Oid roleid, char *remote_host, password_check_err *err)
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
void
append_block_list_json(Oid roleid, char *remote_host, password_check_err *err)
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

	if (password_check_policy_role.lockout_duration > 0)
	{
		current_ts                 = GetCurrentTimestamp();
		TimestampTz block_until_ts = TimestampTzPlusMilliseconds(
		        current_ts, (int64)password_check_policy_role.lockout_duration * SECS_PER_MINUTE * 1000);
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
 * Unblock a user
 */
void
unblock_user_json(Oid roleid, const char *remote_host, BlockUserType btype, password_check_err *err)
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
bool
user_is_blocked_json(Oid roleid, char *remote_host, password_check_err *err)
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
 * If user login success, delete failed previous failed logins
 * If all is true, remove the key-value for the user. This means remove all of
 * the login events for the specified user.
 */
void
delete_failed_login_events_json(Oid roleid, char *remote_host, bool all, password_check_err *err)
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
void
update_login_events_ts_json(Oid roleid, const char *remote_host, BlockUserType btype, TimestampTz fail_ts,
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
 * This function is used for test
 * Change the 'until' field of the block object for roleid
 */
void
update_block_list_until_json(Oid roleid, const char *remote_host, BlockUserType btype, TimestampTz until_ts,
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
 * Get the created_time and expire_time for a role and save it to tupstore
 */
void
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

/*
 * password policy for user
 {
    "16761": {
        "special_chars": "!@#",
        "restrict_lower": true,
        "restrict_upper": true,
        "restrict_numbers": true,
        "restrict_special": true,

        "minimum_length": 8,
        "maximum_length": 15,
        "password_max_age": 30,
        "password_reuse_days": 60,
        "password_reuse_history": 3,
        "password_login_attempts": 5,
        "lockout_duration": 5
    }
 }
 */
yyjson_doc *
open_policy_file(password_check_err *err)
{
	return open_json_file(policy_file, err);
}

/*
 * Get the password policy for a role from the file
 * If there is not setting for a feature, use the global setting
 */
password_check_policy
get_policy_for_role(Oid roleid, bool with_default, password_check_err *err)
{
	password_check_policy policy;

	if (with_default) init_password_check_policy(&policy);

	yyjson_doc *doc;
	yyjson_val *top_root;
	yyjson_val *role_obj;
	char        roleid_str[OID_LENGTH];

	doc = open_policy_file(err);
	if (err->code) return policy;

	top_root = yyjson_doc_get_root(doc);

	pg_ltoa(roleid, roleid_str);
	role_obj = yyjson_obj_get(top_root, roleid_str);

	if (role_obj)
	{
		yyjson_val *value = yyjson_obj_get(role_obj, "special_chars");
		if (value)
		{
			const char *_special_chars = yyjson_get_str(value);
			policy.special_chars       = pstrdup(_special_chars);
		}

		value = yyjson_obj_get(role_obj, "restrict_lower");
		if (value) policy.lower_case = yyjson_get_bool(value);

		value = yyjson_obj_get(role_obj, "restrict_upper");
		if (value) policy.upper_case = yyjson_get_bool(value);

		value = yyjson_obj_get(role_obj, "restrict_numbers");
		if (value) policy.numbers = yyjson_get_bool(value);

		value = yyjson_obj_get(role_obj, "restrict_special");
		if (value) policy.special = yyjson_get_bool(value);

		value = yyjson_obj_get(role_obj, "minimum_length");
		if (value) policy.min_len = yyjson_get_uint(value);

		value = yyjson_obj_get(role_obj, "maximum_length");
		if (value) policy.max_len = yyjson_get_uint(value);

		value = yyjson_obj_get(role_obj, "password_max_age");
		if (value) policy.max_age = yyjson_get_uint(value);

		value = yyjson_obj_get(role_obj, "password_reuse_days");
		if (value) policy.reuse_days = yyjson_get_uint(value);

		value = yyjson_obj_get(role_obj, "password_reuse_history");
		if (value) policy.reuse_history = yyjson_get_uint(value);

		value = yyjson_obj_get(role_obj, "password_login_attempts");
		if (value) policy.login_attempts = yyjson_get_uint(value);

		value = yyjson_obj_get(role_obj, "lockout_duration");
		if (value) policy.lockout_duration = yyjson_get_uint(value);
	}

	yyjson_doc_free(doc);
	return policy;
}

/*
 * remove the policy if the typ = POLICY_TYPE_INVALID and value = NULL
 * this function will remove all setting for the role if the key is "all"
 */
void
update_policy_json(Oid roleid, const char *key, PolicyValueType typ, void *value, password_check_err *err)
{
	yyjson_doc *doc_im = open_policy_file(err);
	return_if_err(err);

	yyjson_mut_doc *doc      = yyjson_doc_mut_copy(doc_im, NULL);
	yyjson_mut_val *top_root = yyjson_mut_doc_get_root(doc);

	char roleid_str[OID_LENGTH];
	pg_ltoa(roleid, roleid_str);
	yyjson_mut_val *role_obj = yyjson_mut_obj_get(top_root, roleid_str);
	if (!role_obj)
	{
		if (typ == POLICY_TYPE_INVALID && value == NULL)
		{
			/* If the value is NULL, then we do not need to update the policy file */
			return;
		}

		role_obj                    = yyjson_mut_obj(doc);
		yyjson_mut_val *roleid_jstr = yyjson_mut_str(doc, roleid_str);
		yyjson_mut_obj_add(top_root, roleid_jstr, role_obj);
	}

	yyjson_mut_val *value_obj = NULL;
	yyjson_mut_val *key_obj   = yyjson_mut_str(doc, key);

	switch (typ)
	{
		case POLICY_TYPE_STRING:
			value_obj = yyjson_mut_str(doc, (char *)value);
			break;
		case POLICY_TYPE_BOOLEAN:
			value_obj = yyjson_mut_bool(doc, *(bool *)value);
			break;
		case POLICY_TYPE_INTEGER:
			value_obj = yyjson_mut_uint(doc, *(uint64 *)value);
			break;
		case POLICY_TYPE_INVALID:
			if (NULL == value)
			{
				/* we do not allow null value. If value is null, we will remove the setting */
				if (strcmp(key, "all") == 0)
				{
					/* if key is all, then remove the whole object for role */
					yyjson_mut_obj_remove_str(top_root, roleid_str);
					free_doc_if_werr(policy_file, err);
					return;
				}

				yyjson_mut_obj_remove(role_obj, key_obj);
				free_doc_if_werr(policy_file, err);
				return;
			}
	}

	yyjson_mut_obj_put(role_obj, key_obj, value_obj);

	free_doc_if_werr(policy_file, err);
}

/*
Get the policy settings for a role and put them the into tuplestore

The table is like:
|rolename | policy_name | policy_value|
|---------|-------------|-------------|
|role1    | special_chars | !@#       |
*/
void
get_role_policy_tuplestore_json(Oid role_id, Tuplestorestate *tupstore, TupleDesc *tupdesc, password_check_err *err)
{
	yyjson_doc *doc_im;

	doc_im = open_policy_file(err);
	if (err->code) return;

	yyjson_val *top_root = yyjson_doc_get_root(doc_im);

	size_t      idx, idx_max;
	yyjson_val *key, *val;

	yyjson_obj_foreach(top_root, idx, idx_max, key, val)
	{
		const char *_roleid   = yyjson_get_str(key);
		Oid         role_id_i = atoll(_roleid);

		if (role_id != InvalidOid && role_id != role_id_i) continue;

		yyjson_obj_foreach(val, idx, idx_max, key, val)
		{
			const char *_key = yyjson_get_str(key);

			Datum values[3];
			bool  nulls[3] = {false};

			MemSet(values, 0, sizeof(values));

			char *username = GetUserNameFromIdMisingOk(role_id_i);
			values[0]      = CStringGetTextDatum(username);
			pfree(username);
			values[1] = CStringGetTextDatum(_key);

			if (yyjson_is_bool(val))
			{
				values[2] = _bool_to_text_datum(yyjson_get_bool(val));
			}
			else if (yyjson_is_int(val))
			{
				values[2] = _int_to_text_datum(yyjson_get_int(val));
			}
			else if (yyjson_is_str(val))
			{
				values[2] = CStringGetTextDatum(yyjson_get_str(val));
			}
			else
			{
				nulls[2] = true;
			}

			tuplestore_putvalues(tupstore, *tupdesc, values, nulls);
		}
	}

	yyjson_doc_free(doc_im);
}

void
remove_role_policy_json(Oid roleid, password_check_err *err)
{
	yyjson_doc *doc_im = open_policy_file(err);
	if (err->code) return;

	yyjson_mut_doc *doc      = yyjson_doc_mut_copy(doc_im, NULL);
	yyjson_mut_val *top_root = yyjson_mut_doc_get_root(doc);

	char roleid_str[OID_LENGTH];
	pg_ltoa(roleid, roleid_str);
	yyjson_mut_obj_remove_str(top_root, roleid_str);

	free_doc_if_werr(policy_file, err);
}

void
reload_role_policy(Oid roleid)
{
	password_check_err err = {0};

	LWLockAcquire(role_policy_lock, LW_EXCLUSIVE);

	password_check_policy_role = get_policy_for_role(roleid, true, &err);

	if (err.code)
	{
		/* If there is some error for the policy file. We raise a warning and continue.
		   In this case, all of the uses will use the global settings
		 */
		ereport(WARNING, (errmsg(file_err_msg, policy_file, err.code, err.msg)));
	}

	LWLockRelease(role_policy_lock);
}
