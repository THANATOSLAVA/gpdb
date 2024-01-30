use strict;
use warnings;
use PostgresNode;
use TestLib;
use Test::More;
use Time::Piece;
use Time::Seconds;
use JSON::PP;

use Utils::utils;

if ($windows_os) {
    plan skip_all => "authentication tests cannot run on Windows";
}

my ( $db_name, $password ) = ( 'postgres', 'a' );
my $node = init_test();
$ENV{'PGPASSWORD'} = $password;
my $auth_method = 'md5';

my $user_name  = 'dev_user';
my $user_name1 = 'dev_user1';

my $is_greenplum6 = is_gpdb6($node);

plan tests => 38;

init_common_settings($node);

if ($is_greenplum6) {
    add_setting_conf( $node, "password_hash_algorithm = 'SCRAM-SHA-256'" );
}
else {
    add_setting_conf( $node, "password_encryption = 'SCRAM-SHA-256'" );
}

add_setting_conf( $node, 'advanced_password_check.password_max_age = 0' );
add_setting_conf( $node,
    "advanced_password_check.special_chars = '!@#$%^&*()_+{}|<>?= ,;'" );
add_setting_conf( $node, 'advanced_password_check.password_reuse_history = 1' );
add_setting_conf( $node, 'advanced_password_check.password_reuse_days = 10' );
$node->restart();

# CREATE ROLE with password will insert a new record to password_history
test_create_role( $node, $user_name, 'aaa', 0, "create role $user_name" );

# ALTER ROLE will also insert to password_history
test_alter_role( $node, $user_name, 'bbb', 0, "alter role $user_name" );

# CREATE ROLE without password will NOT insert new record to password_history
test_create_role( $node, $user_name1, '', 0,
    "create role $user_name1 without password" );

# DROP ROLE will remove the corresponding password_history
# In this case, removal won't happen. Because the user does not have password
test_drop_role( $node, $user_name1, "drop role $user_name1" );

# expect to fail: use the same password as the most recently used password
test_create_role( $node, $user_name, 'bbb', 3,
    "create role $user_name with the same password" );

# expect to succeed
test_alter_role( $node, $user_name, 'ccc', 0, "alter role $user_name" );

# test for reuse_history feature
# disable reuse_days
add_setting_conf( $node, 'advanced_password_check.password_reuse_days = 0' );
add_setting_conf( $node, 'advanced_password_check.password_reuse_history = 3' );

$node->restart();

# expect to succeed
test_alter_role( $node, $user_name, 'ddd', 0, "alter role $user_name" );

# expect to fail. Cannot use the last 3 used passwords
test_alter_role( $node, $user_name, 'bbb', 3,
    "failed to alter role $user_name" );

# expect to fail. Cannot use the last 3 used passwords
test_alter_role( $node, $user_name, 'ccc', 3,
    "failed to alter role $user_name" );

# expect to succeed
test_alter_role( $node, $user_name, 'aaa', 0, "alter role $user_name" );

# restore settings
add_setting_conf( $node, 'advanced_password_check.password_reuse_history = 1' );
add_setting_conf( $node, 'advanced_password_check.password_reuse_days = 10' );

# expect to fail: cannot use the same password as the password used in the last 10 days
test_alter_role( $node, $user_name, 'ddd', 3,
    "failed to alter role $user_name" );

test_sql_stmt(
    $node,
    "SELECT advanced_password_check.change_user_pass_history('dev_user', 11);",
    0,
    "change password history for user dev_user"
);

# expect to succeed
test_alter_role( $node, $user_name, 'ddd', 0, "alter role $user_name" );

# DROP ROLE will remove the corresponding password_history
test_drop_role( $node, $user_name, "drop role $user_name" );

# Test SQL Injection
# expect to succeed
test_create_role(
    $node,
    '"SELECT * FROM pg_authid;"',
    'select * from pg_authid;',
    0, "Test rolename SQL Injection"
);

test_sql_stmt(
    $node, 'SET ROLE "SELECT * FROM pg_authid;"',
    0,     "Test set role SQL Injection"
);

# expect to succeed
test_alter_role(
    $node,
    '"SELECT * FROM pg_authid;"',
    'table pg_authid;',
    0, "Test alter role SQL injection"
);

test_drop_role(
    $node,
    '"SELECT * FROM pg_authid;"',
    "Test drop role SQL injection"
);

# remove password history json file
my $history_file =
  'gp_extensions/advanced_password_check/gp_password_history.json';
remove_file( $node, $history_file );

test_create_role( $node, $user_name, 'aaa', 0, "create role $user_name" );

# password history file will be created automatically
test_file_is_empty( $node, $history_file, 1 );

# JSON file is corrupted. User can still login if authentication passed
write_to_file( $node, $history_file, '{xxx', "write to file $history_file" );

# expect succeed. User can still change password even if JSON file is corrupted. But there will be warning
test_alter_role( $node, $user_name, 'bbb', 0, "alter role $user_name" );

# clean file
remove_file( $node, $history_file );

test_drop_role( $node, $user_name, "drop role $user_name" );

####################
# test allowlist for feature_key_history_n
test_create_role( $node, $user_name, 'bbb', 0, "create role $user_name" );

# expect to fail: use the same password as the most recently used password
test_alter_role( $node, $user_name, 'bbb', 3,
    "failed to alter role $user_name" );

# add user to allowlist
test_sql_stmt(
    $node,
"SELECT advanced_password_check.manage_exception_list('add', 'dev_user', 'password_reuse_history');",
    0,
    "add user to allowlist"
);
add_setting_conf( $node, 'advanced_password_check.password_reuse_days = 0' );

# expect to succeed: user is in allowlist, so the check does not happen
test_alter_role( $node, $user_name, 'bbb', 0, "alter role $user_name" );

# remove user from allowlist
test_sql_stmt(
    $node,
"SELECT advanced_password_check.manage_exception_list('remove', 'dev_user', 'password_reuse_history');",
    0,
    "remove user from allowlist"
);
add_setting_conf( $node, 'advanced_password_check.password_reuse_days = 10' );

# expect to fail: use the same password as the most recently used password
test_alter_role( $node, $user_name, 'bbb', 3,
    "failed to alter role $user_name" );

# allow list file is corrupted.
my $allowlist_file =
  'gp_extensions/advanced_password_check/gp_password_allowlist.json';
write_to_file( $node, $allowlist_file, '{xxx',
    "write to file gp_password_allowlist.json" );

# expect failed since JSON file is corrupted
test_sql_stmt( $node,
    "SELECT advanced_password_check.manage_exception_list('show', '', '');",
    3, "show allowlist" );

# clean file
remove_file( $node, $allowlist_file );

test_drop_role( $node, $user_name, "drop role $user_name" );

####################
# test allowlist for feature_key_password_reuse_days
test_create_role( $node, $user_name, 'aaa', 0, "create role $user_name" );

# expect to succeed
test_alter_role( $node, $user_name, 'bbb', 0, "alter role $user_name" );

# expect to fail: cannot use the same password as the password used in the last 10 days
test_alter_role( $node, $user_name, 'aaa', 3,
    "failed to alter role $user_name" );

# add user to allowlist
test_sql_stmt(
    $node,
"SELECT advanced_password_check.manage_exception_list('add', 'dev_user', 'password_reuse_days');",
    0,
    "add user to allowlist"
);

# expect to succeed: user is in allowlist, so the check does not happen
test_alter_role( $node, $user_name, 'aaa', 0, "alter role $user_name" );

# remove user from allowlist
test_sql_stmt(
    $node,
"SELECT advanced_password_check.manage_exception_list('remove', 'dev_user', 'password_reuse_days');",
    0,
    "remove user from allowlist"
);

# expect to fail: cannot use the same password as the password used in the last 10 days
test_alter_role( $node, $user_name, 'bbb', 3,
    "failed to alter role $user_name" );

test_drop_role( $node, $user_name, "drop role $user_name" );
