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
else {
    plan tests => 31;
}

# block user only by rolename

my ( $db_name, $password ) = ( 'postgres', 'a' );
my $node = init_test();
$ENV{'PGPASSWORD'} = $password;
my $auth_method = 'md5';

init_common_settings($node);

add_setting_conf( $node, 'advanced_password_check.password_max_age = 0' );
add_setting_conf( $node, 'advanced_password_check.password_reuse_history = 0' );

my $user_name = 'advanced_password_check_test_block_user';

# allow user to login with password locally
reset_pg_hba( $node, $auth_method, [$user_name] );
add_setting_conf( $node,
    'advanced_password_check.password_login_attempts = 3' );

$node->safe_psql( $db_name, drop_role($user_name) );

test_sql_stmt( $node, "CREATE ROLE $user_name WITH login password 'a';",
    0, "create role $user_name" );

test_sql_stmt( $node, "show advanced_password_check.password_login_attempts;",
    0, "show password_login_attempts" );

# expect to fail
$ENV{'PGPASSWORD'} = 'b';
test_role( $node, $user_name, $auth_method, 2 );
test_role( $node, $user_name, $auth_method, 2 );

# expect to fail and user is blocked
test_role( $node, $user_name, $auth_method, 2 );

$ENV{'PGPASSWORD'} = 'a';

# expect to fail. error message: user is blocked
test_role( $node, $user_name, $auth_method, 2 );

# add user to allowlist
test_sql_stmt(
    $node,
"SELECT advanced_password_check.manage_exception_list('add', 'advanced_password_check_test_block_user', 'password_login_attempts');",
    0,
    "add user to allowlist"
);

# expect to succeed. User is in allowlist
test_role( $node, $user_name, $auth_method, 0 );

# remove user from allowlist
test_sql_stmt(
    $node,
"SELECT advanced_password_check.manage_exception_list('remove', 'advanced_password_check_test_block_user', 'password_login_attempts');",
    0,
    "remove user from allowlist"
);

# expect to fail. error message: user is blocked
test_role( $node, $user_name, $auth_method, 2 );

# turn off feature password_login_attempts
remove_setting_conf( $node,
    'advanced_password_check.password_login_attempts' );

# expect to succeed. Because feature password_login_attempts is off
test_role( $node, $user_name, $auth_method, 0 );

# turn on feature password_login_attempts
add_setting_conf( $node,
    'advanced_password_check.password_login_attempts = 3' );

# expect to fail. error message: user is blocked
test_role( $node, $user_name, $auth_method, 2 );

# unblock user
test_sql_stmt(
    $node,
"SELECT advanced_password_check.unblock_account('advanced_password_check_test_block_user');",
    0,
    "unblock user"
);

# expect to succeed
test_role( $node, $user_name, $auth_method, 0 );

# expect to fail
$ENV{'PGPASSWORD'} = 'b';
test_role( $node, $user_name, $auth_method, 2 );
test_role( $node, $user_name, $auth_method, 2 );

my $events_file =
  'gp_extensions/advanced_password_check/gp_failed_login_events.json';

# expect to have 2 records in the events array
test_records_num( $node, $events_file, 2,
    "expect to have 2 records in the events array" );

# expect to succeed
$ENV{'PGPASSWORD'} = 'a';
test_role( $node, $user_name, $auth_method, 0 );

# expect to be empty file
test_file_is_empty( $node, $events_file, 0 );

# test GUC lockout_duration
add_setting_conf( $node, 'advanced_password_check.lockout_duration = 1' );

# expect to fail
$ENV{'PGPASSWORD'} = 'b';
test_role( $node, $user_name, $auth_method, 2 );
test_role( $node, $user_name, $auth_method, 2 );
test_role( $node, $user_name, $auth_method, 2 );

# expect to fail. error message: user is blocked
$ENV{'PGPASSWORD'} = 'a';
test_role( $node, $user_name, $auth_method, 2 );

# set blocking for the user expired
test_sql_stmt(
    $node,
"SELECT advanced_password_check.change_block_until_for_user('advanced_password_check_test_block_user', '', 2, 1);",
    0,
    "set blocking for the user expired"
);

# blocking is expired, the user should have another 3-1 attempts to try before succeed
# expect to fail
$ENV{'PGPASSWORD'} = 'b';
test_role( $node, $user_name, $auth_method, 2 );

# expect to fail
test_role( $node, $user_name, $auth_method, 2 );

# blocking is expired, expect to succeed
$ENV{'PGPASSWORD'} = 'a';
test_role( $node, $user_name, $auth_method, 0 );

# expect to fail
$ENV{'PGPASSWORD'} = 'b';
test_role( $node, $user_name, $auth_method, 2 );
test_role( $node, $user_name, $auth_method, 2 );
test_role( $node, $user_name, $auth_method, 2 );

# expect to fail. error message: user is blocked
$ENV{'PGPASSWORD'} = 'a';
test_role( $node, $user_name, $auth_method, 2 );

$node->safe_psql( $db_name, drop_role($user_name) );

remove_setting_conf( $node, "advanced_password_check.password_login_attempts" );
remove_setting_conf( $node, "advanced_password_check.lockout_duration" );
