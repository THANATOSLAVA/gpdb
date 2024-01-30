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
    plan tests => 13;
}

# block user only by rolename

my ( $db_name, $password ) = ( 'postgres', 'a' );
my $node = init_test();
$ENV{'PGPASSWORD'} = $password;
my $auth_method = 'md5';

init_common_settings($node);

add_setting_conf( $node, 'advanced_password_check.password_max_age = 0' );
add_setting_conf( $node, 'advanced_password_check.password_reuse_history = 1' );

my $user_name = 'dev_user';

test_sql_stmt( $node, "CREATE ROLE $user_name WITH login password 'a';",
    0, "create role $user_name" );

my $file_name =
  'gp_extensions/advanced_password_check/gp_password_allowlist.json';

my $reuse_history = 'password_reuse_history';
# Add 2 times to allow list for a user, remove once
test_manage_exception( $node, 'add', $user_name, $reuse_history );
test_allowlist_records_num( $node, $file_name, 1, "add 1 user to allow list" );

# expect to succeed, but there will not add duplicate user to allow list
test_manage_exception( $node, 'add', $user_name, $reuse_history );

# expect to be the same as above
test_allowlist_records_num( $node, $file_name, 1,
    "add the same user to allow list" );

test_manage_exception( $node, 'remove', $user_name, $reuse_history );

# expect empty
test_allowlist_records_num( $node, $file_name, 0,
    "remove 1 user to allow list" );

# Add a user to allow list, remove twice
test_manage_exception( $node, 'add', $user_name, $reuse_history );

# expect 1 role_id in allow list
test_allowlist_records_num( $node, $file_name, 1, "add 1 user to allow list" );

test_manage_exception( $node, 'remove', $user_name, $reuse_history );

# expect empty
test_allowlist_records_num( $node, $file_name, 0,
    "remove 1 user to allow list" );

test_manage_exception( $node, 'remove', $user_name, $reuse_history );

# expect empty
test_allowlist_records_num( $node, $file_name, 0,
    "remove the same user to allow list" );
