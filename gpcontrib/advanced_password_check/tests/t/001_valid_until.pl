use strict;
use warnings;
use Test::More;
use Time::Piece;
use Time::Seconds;

use Utils::utils;

if ($windows_os) {
    plan skip_all => "authentication tests cannot run on Windows";
}
else {
    plan tests => 27;
}

my ( $db_name, $pgconf, $password ) = ( 'postgres', 'postgresql.conf', 'a' );
my $node = init_test();
$ENV{'PGPASSWORD'} = $password;

init_common_settings($node);
reset_pg_hba( $node, 'md5', [ 'dev_user', 'dev_user1' ] );

add_setting_conf( $node, 'advanced_password_check.password_max_age = 192' );

$node->safe_psql( $db_name, drop_role('dev_user') );
$node->safe_psql( $db_name, drop_role('dev_user1') );

# (1) 'valid until' > password_max_age. expect to succeed
test_sql_stmt( $node, create_valid_until( 'dev_user1', 199, $password ),
    0, "create role dev_user1" );

# (2) 'valid until' > password_max_age. expect to succeed. Also works for 'infinity'
$node->safe_psql( $db_name, drop_role('dev_user1') );
test_sql_stmt( $node, create_valid_until( 'dev_user1', 'infinity', $password ),
    0, "create role dev_user1" );

#  (3) 'valid until' is within the required range. expect to succeed and a warning message
test_sql_stmt( $node, create_valid_until( 'dev_user', 190, $password ),
    0, "create role dev_user" );

# user will expire tomorrow
$node->safe_psql( $db_name,
    "SELECT advanced_password_check.change_expiration_for_user('dev_user', -1);"
);

# expect login succeed
test_role( $node, 'dev_user', 'md5', 0 );

# user expired yesterday
$node->safe_psql( $db_name,
    "SELECT advanced_password_check.change_expiration_for_user('dev_user', 1);"
);

# expect login failed
test_role( $node, 'dev_user', 'md5', 2 );

# Add to allowlist
$node->safe_psql( $db_name,
"SELECT advanced_password_check.manage_exception_list('add', 'dev_user', 'password_max_age');"
);

# expect login succeed
test_role( $node, 'dev_user', 'md5', 0 );

# remove from allowlist
$node->safe_psql( $db_name,
"SELECT advanced_password_check.manage_exception_list('remove', 'dev_user', 'password_max_age');"
);

# expect login failed
test_role( $node, 'dev_user', 'md5', 2 );

# JSON file is corrupted. User can still login if authentication passed
my $expiration_file =
  'gp_extensions/advanced_password_check/gp_password_expiration.json';
write_to_file( $node, $expiration_file, '{xxx',
    "write to file $expiration_file" );

# expect login succeed. User can still login if authentication passed even if JSON file is corrupted
# there will be warning in pg_log
test_role( $node, 'dev_user', 'md5', 0 );

# -- expect login failed. User cannot login if authentication failed even if JSON file is corrupted
$ENV{'PGPASSWORD'} = 'b';
test_role( $node, 'dev_user', 'md5', 2 );
$ENV{'PGPASSWORD'} = 'a';

# clean file
remove_file( $node,
    "gp_extensions/advanced_password_check/gp_password_expiration.json" );

# (1) 'valid until' > password_max_age. expect to succeed
test_sql_stmt( $node, alter_valid_until( 'dev_user', 199, 'a' ),
    0, "alter role dev_user" );

# (2) 'valid until' > password_max_age. expect to succeed. Also works for 'infinity'
test_sql_stmt( $node, alter_valid_until( 'dev_user1', 'infinity', $password ),
    0, "alter role dev_user1" );

# (3) 'valid until' is within the required range. expect to succeed with a warning message
test_sql_stmt( $node, alter_valid_until( 'dev_user', 190, 'a' ),
    0, "alter role dev_user" );

# (4) without 'valid until'. expect to succeed
# If user changes his password,  the 'valid until' will be changed automatically
test_sql_stmt(
    $node, "ALTER ROLE dev_user WITH PASSWORD 'bbb';",
    0,     "alter role dev_user without valid until"
);

# (5) Only change 'valid until'. Hook will not be run. expect to succeed
# NOTE: Normal user does not have permission to change his 'valid until'
test_sql_stmt(
    $node, alter_valid_until( 'dev_user', 190, '' ),
    0,     "alter role dev_user without password"
);
test_sql_stmt(
    $node, alter_valid_until( 'dev_user', 199, '' ),
    0,     "alter role dev_user without password"
);

$node->safe_psql( $db_name, drop_role('dev_user') );
$node->safe_psql( $db_name, drop_role('dev_user1') );

remove_setting_conf( $node, 'advanced_password_check.password_max_age' );
add_setting_conf( $node, 'advanced_password_check.password_max_age = 0' );

# (1) 'valid until' is out of range, password_max_age feature is off. expect to succeed
test_sql_stmt( $node, create_valid_until( 'dev_user1', 199, $password ),
    0, "create role dev_user1" );
$node->safe_psql( $db_name, drop_role('dev_user1') );

# (2) 'valid until' is within the required range, password_max_age feature is off. expect to succeed
test_sql_stmt( $node, create_valid_until( 'dev_user', 190, $password ),
    0, "create role dev_user" );
$node->safe_psql( $db_name, drop_role('dev_user') );

# without 'valid until', password_max_age feature is off. expect to succeed
test_sql_stmt(
    $node, "CREATE ROLE dev_user WITH LOGIN PASSWORD 'a';",
    0,     "create role dev_user without valid until"
);

# 'valid until' is out of range, password_max_age feature is off. expect to succeed
test_sql_stmt(
    $node, alter_valid_until( 'dev_user', 199, 'a' ),
    0,     "alter role dev_user with valid until out of range"
);

# 'valid until' is within the required range, password_max_age feature is off. expect to succeed
test_sql_stmt(
    $node, alter_valid_until( 'dev_user', 190, 'a' ),
    0,     "alter role dev_user with valid until within range"
);

# without 'valid until', password_max_age feature is off. expect to succeed
# If user changes his password, 'valid until' will not be changed automatically
test_sql_stmt(
    $node, "ALTER ROLE dev_user WITH PASSWORD 'bbb';",
    0,     "alter role dev_user without valid until"
);

# Only change 'valid until'. Hook will not be run. expect to succeed
# NOTE: Normal user does not have permission to change his 'valid until'
test_sql_stmt(
    $node, alter_valid_until( 'dev_user', 190, '' ),
    0,     "alter role dev_user without password"
);
test_sql_stmt(
    $node, alter_valid_until( 'dev_user', 199, '' ),
    0,     "alter role dev_user without password"
);

$node->safe_psql( $db_name, drop_role('dev_user') );

remove_setting_conf( $node, 'advanced_password_check.password_max_age' );

# When the feature is disabled, CREATE ROLE will not insert to the expiration JSON file
test_sql_stmt(
    $node, "CREATE ROLE dev_user WITH login password 'a';",
    0,     "create role with password_max_age disabled"
);

# expect empty
test_file_is_empty( $node,
    "gp_extensions/advanced_password_check/gp_password_expiration.json", 0 );

# When the feature is disabled,  ALTER ROLE will not update/insert the file
test_sql_stmt(
    $node, "ALTER ROLE dev_user WITH password 'b';",
    0,     "update role with password_max_age disabled"
);

# expect empty
test_file_is_empty( $node,
    "gp_extensions/advanced_password_check/gp_password_expiration.json", 0 );

$node->safe_psql( $db_name, drop_role('dev_user') );
$node->safe_psql( $db_name, drop_role('dev_user1') );

remove_common_settings($node);
