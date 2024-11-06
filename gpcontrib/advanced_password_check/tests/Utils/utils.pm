use strict;
use warnings;
use Test::More;

# get the major version using pg_config command line tool.
# If it is greater or equal to 15, then use the PostgreSQL::Test::Cluster module
my $pg_version_output = `pg_config --version`;
my ($major_version) = $pg_version_output =~ /(\d+)\./;

# Check if the environment is GPDB or PostgreSQL using pg_config --gp_version
my $is_gpdb = 0;
my $gp_major_version = 0;

my $gp_version_output = `pg_config --gp_version 2>&1`;
if ($? == 0) {
    $is_gpdb = 1;
    diag("Detected Greenplum Database: $gp_version_output");

    if ($gp_version_output =~ /Greenplum\s+(\d+)\./) {
        $gp_major_version = $1;
        diag("Greenplum major version: $gp_major_version");
    } else {
        diag("Failed to extract Greenplum major version from output: $gp_version_output");
    }
} else {
    diag("Detected PostgreSQL: $pg_version_output");
}

# pg_config --gp_version
# Greenplum 6.27.1+dev.87.g8789d853468 build dev

if ($major_version >= 15 || ($is_gpdb && $gp_major_version >= 7)) {
    require PostgreSQL::Test::Cluster;
    require PostgreSQL::Test::Utils;
    PostgreSQL::Test::Cluster->import();
    PostgreSQL::Test::Utils->import();

    sub get_new_node {
        my $name = shift;
        return PostgreSQL::Test::Cluster->new( $name );
    }
    diag("Using PostgreSQL::Test::Cluster");
} else {
    require PostgresNode;
    require TestLib;
    PostgresNode->import();
    TestLib->import();
    diag("Using PostgresNode");
}

use Exporter qw(import);

our @EXPORT = qw(remove_file reset_pg_hba pop_conf test_file_is_empty
  add_setting_conf test_role remove_setting_conf init_common_settings
  remove_common_settings create_valid_until alter_valid_until drop_role
  test_sql_stmt init_test test_records_num test_manage_exception
  test_allowlist_records_num test_create_role test_alter_role test_drop_role
  write_to_file is_gpdb6);

my $common_setting = qq(advanced_password_check.restrict_lower=false
advanced_password_check.restrict_upper=false
advanced_password_check.restrict_numbers=false
advanced_password_check.minimum_length=1
advanced_password_check.maximum_length=100
advanced_password_check.restrict_special=FALSE
);
my @common_settings = split '\n', $common_setting;
my $pgconf          = 'postgresql.conf';

sub remove_file {
    my $node = shift;
    my $file = shift;

    unlink( $node->data_dir . '/' . $file );
    return;
}

# Delete pg_hba.conf from the given node, add a new entry to it
# and then execute a reload to refresh it.
sub reset_pg_hba {
    my $node       = shift;
    my $hba_method = shift;
    my $users      = shift;
    my $cur_user = $ENV{USER};

    unlink( $node->data_dir . '/pg_hba.conf' );

    if ( defined $users ) {
        my $users_lst = join( ',', @$users );
        $node->append_conf( 'pg_hba.conf', "local all $users_lst $hba_method" );
    }

    if ( defined $ENV{USER} && $ENV{USER} ne '' ) {
        my $cur_user = $ENV{USER};

        # there is no USER in the enterprise github runner
        # If the $cur_user is empty. Then it will be "local all trust" and will
        # allow all of the users to login
        $node->append_conf( 'pg_hba.conf', "local all $cur_user trust" );
    }
    else {
        my $whoami_user = `whoami`;
        chomp $whoami_user;
        if ( defined $whoami_user && $whoami_user ne '' ) {
            $node->append_conf( 'pg_hba.conf', "local all $whoami_user trust" );
        }
    }

    $node->reload;
    return;
}

sub pop_conf {
    my $node    = shift;
    my $conf    = shift;
    my $setting = shift;
    my $pgconf  = $node->data_dir . '/' . $conf;
    my $tmpconf = $node->data_dir . '/' . $conf . '.tmp';

    open( my $pgconffh,  '<', $pgconf )  or die "Could not open $pgconf: $!";
    open( my $tmpconffh, '>', $tmpconf ) or die "Could not open $tmpconf: $!";

    while ( my $line = <$pgconffh> ) {
        if ( $line =~ /^$setting/ ) {
            next;
        }
        print $tmpconffh $line;
    }

    close($pgconffh);
    close($tmpconffh);

    rename( $tmpconf, $pgconf )
      or die "Could not rename $tmpconf to $pgconf: $!";
    return;
}

# check that file is empty
sub test_file_is_empty {
    my $node         = shift;
    my $file         = shift;
    my $expected_res = shift;

    my $path    = $node->data_dir . '/' . $file;
    my $content = `cat $path`;
    chomp($content);
    my $res = 0;
    if ( length $content > 0 and $content ne "{}" ) {
        $res = 1;
    }

    is( $res, $expected_res, "file $file is empty" );

    return;
}

sub write_to_file {
    my $node    = shift;
    my $file    = shift;
    my $content = shift;

    my $path = $node->data_dir . '/' . $file;
    open( my $fh, '>', $path ) or die "Could not open $path: $!";
    print $fh $content;
    close($fh);

    return;
}

sub trim {
    my $s = shift;
    $s =~ s/^\s+|\s+$//g;
    return $s;
}

sub add_setting_conf {
    my $node    = shift;
    my $setting = shift;

    my $guc_name = ( split /=/, $setting )[0];
    $guc_name = trim( $guc_name );
    remove_setting_conf( $node, $guc_name );

    $node->append_conf( $pgconf, $setting );
    $node->reload;

    return;
}

# Test access for a single role, useful to wrap all tests into one.
sub test_role {
    my $node          = shift;
    my $role          = shift;
    my $method        = shift;
    my $expected_res  = shift;
    my $status_string = 'failed';

    $status_string = 'success' if ( $expected_res eq 0 );

    local $Test::Builder::Level = $Test::Builder::Level + 1;

    my $res =
      $node->psql( 'postgres', undef, extra_params => [ '-U', $role, '-w' ] );
    is( $res, $expected_res,
        "authentication $status_string for method $method, role $role" );
    return;
}

# Remove a setting in the conf file
sub remove_setting_conf {
    my $node    = shift;
    my $setting = shift;

    pop_conf( $node, $pgconf, $setting );
    $node->reload;
}

# Add @common_settings to the pgconf
sub init_common_settings {
    my $node = shift;

    foreach my $i (@common_settings) {
        $node->append_conf( $pgconf, $i );
    }
    $node->reload;

    return;
}

# Remove @common_settings from the pgconf
sub remove_common_settings {
    my $node = shift;

    foreach my $i (@common_settings) {
        pop_conf( $node, $pgconf, $i );
    }
    $node->reload;

    return;
}

sub create_valid_until {
    my $name     = shift;
    my $days     = shift;
    my $password = shift;

    my $time_str = $days;
    if ( $days ne 'infinity' ) {
        my $t      = localtime;
        my $format = "%Y-%m-%d %H:%M:%S";
        $t += ONE_DAY * $days;
        $time_str = $t->strftime($format);
    }

    my $res =
"CREATE ROLE $name WITH login password '$password' valid until '$time_str';";
    return $res;
}

sub alter_valid_until {
    my $name     = shift;
    my $days     = shift;
    my $password = shift;

    my $time_str = $days;
    if ( $days ne 'infinity' ) {
        my $t      = localtime;
        my $format = "%Y-%m-%d %H:%M:%S";
        $t += ONE_DAY * $days;
        $time_str = $t->strftime($format);
    }

    my $res;
    if ( length $password > 0 ) {
        $res =
          "ALTER ROLE $name WITH password '$password' VALID UNTIL '$time_str'";
    }
    else {
        $res = "ALTER ROLE $name WITH VALID UNTIL '$time_str'";
    }
    return $res;
}

sub drop_role {
    my $role = shift;
    return "drop role if exists $role";
}

sub test_sql_stmt {
    my ( $node, $sql, $expected_res, $msg, %params ) = @_;

    my $stdout_pattern = $params{stdout};
    my $stderr_pattern = $params{stderr};

    local $Test::Builder::Level = $Test::Builder::Level + 1;

    my ($res, $stdout_, $stderr_) = $node->psql( 'postgres', $sql );
    is( $res, $expected_res, $msg );

    if (defined $stdout_pattern) {
        like( $stdout_, qr/$stdout_pattern/, $msg );
    }

    if (defined $stderr_pattern) {
        like( $stderr_, qr/$stderr_pattern/, $msg );
    }

    return;
}

sub test_create_role {
    my $node         = shift;
    my $name         = shift;
    my $pass         = shift;
    my $expected_res = shift;
    my $msg          = shift;

    my $sql;

    if ( length $pass > 0 ) {
        $sql = "create role $name with password '$pass'";
    }
    else {
        $sql = "create role $name";
    }

    local $Test::Builder::Level = $Test::Builder::Level + 1;

    my $res = $node->psql( 'postgres', $sql );
    is( $res, $expected_res, $msg );
    return;
}

sub test_drop_role {
    my $node = shift;
    my $name = shift;
    my $msg  = shift;

    my $expected_res  = 0;
    my $sql           = drop_role($name);

    local $Test::Builder::Level = $Test::Builder::Level + 1;

    my $res = $node->psql( 'postgres', $sql );
    is( $res, $expected_res, $msg );
    return;
}

sub test_alter_role {
    my $node         = shift;
    my $name         = shift;
    my $pass         = shift;
    my $expected_res = shift;
    my $msg          = shift;

    my $sql           = "alter role $name with password '$pass'";

    local $Test::Builder::Level = $Test::Builder::Level + 1;

    my $res = $node->psql( 'postgres', $sql );
    is( $res, $expected_res, $msg );
    return;
}

sub is_gpdb6 {
    my $node = shift;
    my $sql  = "select version();";
    my ( $_i, $res, $_j ) = $node->psql( 'postgres', $sql );
    if ( $res =~ m/.*\(Greenplum Database 6.*/ ) {
        return 1;
    }
    else {
        return 0;
    }
}

sub init_test {
    my ( $db_name, $pgconf ) = ( 'postgres', 'postgresql.conf' );

    # Initialize master node
    my $node = get_new_node('master');
    $node->init;
    $node->append_conf( $pgconf,
        'shared_preload_libraries = advanced_password_check' );
    $node->start;

    $node->safe_psql( $db_name, "create extension advanced_password_check;" );

    my $test_udfs = <<'END'
CREATE FUNCTION advanced_password_check.change_expiration_for_user(text, integer)
  RETURNS void strict AS '$libdir/advanced_password_check.so' LANGUAGE C;

CREATE FUNCTION advanced_password_check.change_user_pass_history(text, integer)
  RETURNS void strict AS '$libdir/advanced_password_check.so' LANGUAGE C;

CREATE FUNCTION advanced_password_check.change_block_until_for_user(text, text, integer, integer)
  RETURNS void strict AS '$libdir/advanced_password_check.so' LANGUAGE C;
END
      ;

    $node->safe_psql( $db_name, $test_udfs );

    return $node;
}

# test the number of records in the login_events json file
sub test_records_num {
    my $node         = shift;
    my $file_name    = shift;
    my $expected_num = shift;
    my $msg          = shift;

    my $path    = $node->data_dir . '/' . $file_name;
    my $content = `cat $path`;
    chomp($content);

    my $doc  = decode_json $content;
    my @vals = values %$doc;
    my $arr  = $vals[0]{"events"};
    my $cnt  = scalar @$arr;

    is( $cnt, $expected_num, $msg );
    return;
}

sub test_manage_exception {
    my $node   = shift;
    my $action = shift;
    my $role   = shift;
    my $setting = shift;

    test_sql_stmt(
        $node,
"SELECT advanced_password_check.manage_exception_list('$action', '$role', '$setting');",
        0,
        "$action $role to allowlist"
    );
}

sub test_allowlist_records_num {
    my $node         = shift;
    my $file_name    = shift;
    my $expected_num = shift;
    my $msg          = shift;

    my $path    = $node->data_dir . '/' . $file_name;
    my $content = `cat $path`;
    chomp($content);

    my $doc = decode_json $content;
    my $arr = $doc->{"password_reuse_history"};
    my $cnt = scalar @$arr;

    is( $cnt, $expected_num, $msg );
    return;
}

1;
