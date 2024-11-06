#ifndef PASSWORD_CHECK_MODEL_H
#define PASSWORD_CHECK_MODEL_H

#include "common.h"

extern char *password_json_dir;

/* JSON file names */
extern const char *password_history_file;
extern const char *password_expiration_file;
extern const char *password_allowlist_file;
extern const char *login_events_file;
extern const char *block_list_file;
extern const char *policy_file;

/* data access functions */
void        create_empty_json_file(const char *file_path, yyjson_write_err *err);
yyjson_doc *open_json_file(const char *file_path, password_check_err *err);
yyjson_doc *open_history_file(password_check_err *err);
yyjson_doc *open_block_list_file(password_check_err *err);
yyjson_doc *open_login_events_file(password_check_err *err);
yyjson_doc *open_allowlist_file(password_check_err *err);
yyjson_doc *open_expiration_file(password_check_err *err);
yyjson_doc *open_policy_file(password_check_err *err);

void delete_roleid_json_file(Oid roleid, const char *file_path, password_check_err *err);

/* password expiration */
void update_password_expiration_json(Oid roleid, TimestampTz validuntil_time, bool validuntil_null,
                                     password_check_err *err);
bool check_password_expiration_json(Oid roleid, password_check_err *err);

/* password history */
bool check_last_n_password_json(const char *username, Oid roleid, const char *client_pass, password_check_err *err);
bool check_password_within_days_json(const char *username, Oid roleid, const char *client_pass,
                                     password_check_err *err);
void append_password_history_json(Oid roleid, const char *shadow_pass, TimestampTz created_at, password_check_err *err);
void update_password_history_json(Oid roleid, TimestampTz created_at, password_check_err *err);

/* password allowlist functions */
void append_password_allowlist_json(Oid roleid, const char *key, password_check_err *err);
bool check_password_allowlist_json(Oid roleid, const char *key, password_check_err *err);
void remove_password_allowlist_json(Oid roleid, const char *key, password_check_err *err);
void show_allowlist_tuplestore_json(Oid role_id, const char *feature_key, Tuplestorestate *tupstore, TupleDesc *tupdesc,
                                    password_check_err *err);
bool exception_all_show(const char *key);

/* lock user account */
bool count_failed_login_json(Oid roleid, char *remote_host, password_check_err *err);
void append_failed_login_events_json(Oid roleid, char *remote_host, password_check_err *err);
void append_block_list_json(Oid roleid, char *remote_host, password_check_err *err);
void unblock_user_json(Oid roleid, const char *remote_host, BlockUserType btype, password_check_err *err);
bool user_is_blocked_json(Oid roleid, char *remote_host, password_check_err *err);
void delete_failed_login_events_json(Oid roleid, char *remote_host, bool all, password_check_err *err);
void update_login_events_ts_json(Oid roleid, const char *remote_host, BlockUserType btype, TimestampTz fail_ts,
                                 password_check_err *err);
void update_block_list_until_json(Oid roleid, const char *remote_host, BlockUserType btype, TimestampTz until_ts,
                                  password_check_err *err);

/* Get customized password policy for a role */
password_check_policy get_policy_for_role(Oid roleid, bool with_default, password_check_err *err);
void update_policy_json(Oid roleid, const char *key, PolicyValueType typ, void *value, password_check_err *err);

void get_password_expiration_tuplestore(Oid roleid, Tuplestorestate *tupstore, TupleDesc *tupdesc,
                                        password_check_err *err);
void get_password_policy_tuplestore_json(Oid role_id, Tuplestorestate *tupstore, TupleDesc *tupdesc,
                                         password_check_err *err);
void remove_password_policy_json(Oid roleid, password_check_err *err);
void reload_password_policy(Oid roleid);

#endif // PASSWORD_CHECK_MODEL_H
