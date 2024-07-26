use strict;
use warnings;
use Test::More;
use Time::Piece;
use Time::Seconds;
use JSON::PP;

use Utils::utils;

if ($windows_os) {
    plan skip_all => "authentication tests cannot run on Windows";
}
else {
    plan tests => 18;
}

my ( $db_name, $password ) = ( 'postgres', 'a' );
my $node = init_test();
$ENV{'PGPASSWORD'} = $password;
my $auth_method = 'md5';

init_common_settings($node);

add_setting_conf( $node, 'advanced_password_check.password_max_age = 10' );

# valid until < password_max_age. expect to succeed with a warning
test_sql_stmt(
    $node, create_valid_until( 'dev_user', 5, $password ),
    0,     "create role dev_user (valid until < password_max_age)",
    stdout => "",
    stderr =>
"The role expiration time is earlier than the password expiration time, please check if you need this extension"
);

# valid until > password_max_age. no warning
test_sql_stmt(
    $node, create_valid_until( 'dev_user1', 15, $password ),
    0,     "create role dev_user1 (valid until > password_max_age)",
    stdout => "",
    stderr => ""
);

test_sql_stmt(
    $node,
    "select * from advanced_password_check.role_password_status('dev_user')",
    0,
    "show role password status for dev_user",
    stdout => ".*\\|.*\\|.*"
);

test_sql_stmt(
    $node,
    "select * from advanced_password_check.role_password_status('dev_user1')",
    0,
    "show role password status for dev_user1",
    stdout => ".*\\|.*\\|.*"
);

test_sql_stmt(
    $node,
    "select * from advanced_password_check.role_password_status('dev_user2')",
    3,
    "show role password status for non-existed user",
    stderr => 'role "dev_user2" does not exist'
);

test_sql_stmt(
    $node, create_valid_until( 'dev_user2', 'infinity', $password ),
    0,     "create role dev_user2 using inifinity valid_until"
);

test_sql_stmt(
    $node,
    "select * from advanced_password_check.role_password_status('dev_user2')",
    0,
    "show role password status for user with infinity valid_until",
    stdout => ".*\\|.*\\|infinity"
);

remove_setting_conf( $node, 'advanced_password_check.password_max_age' );

test_sql_stmt(
    $node,
    create_valid_until( 'dev_user3', 'infinity', $password ),
    0,
"create role dev_user3 using inifinity valid_until when password_max_age is off"
);

test_sql_stmt(
    $node,
    "select * from advanced_password_check.role_password_status('dev_user3')",
    0,
"show role password status for user with infinity valid_until when password_max_age is off",
    stdout => "^\$"
);

# cleanup
$node->safe_psql( $db_name, drop_role('dev_user') );
$node->safe_psql( $db_name, drop_role('dev_user1') );
$node->safe_psql( $db_name, drop_role('dev_user2') );
$node->safe_psql( $db_name, drop_role('dev_user3') );
remove_setting_conf( $node, 'advanced_password_check.password_max_age' );
remove_common_settings($node);
