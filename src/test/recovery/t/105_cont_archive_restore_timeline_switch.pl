# Test for validating if continuous archive restore pause and resume
# can handle timeline switches that are archived while the standby is
# up and running.

use strict;
use warnings;

use PostgresNode;
use TestLib;
use Test::More tests => 9;
use Time::HiRes qw(usleep);

my $node_primary;
# Mirror standby
my $node_standby;
# Disaster recovery standby
my $node_standby_dr;

sub test_pause_in_recovery
{
	my ($restore_point, $test_lsn, $num_rows) = @_;

	# Wait until standby has replayed enough data
	my $caughtup_query = "SELECT pg_last_xlog_replay_location() = '$test_lsn'::pg_lsn";
	$node_standby_dr->poll_query_until('postgres', $caughtup_query)
		or die "Timed out while waiting for standby to catch up";

	# Check data has been replayed
	my $result = $node_standby_dr->safe_psql('postgres', "SELECT count(*) FROM table_foo;");
	is($result, $num_rows, "check standby content for $restore_point");
	ok($node_standby_dr->safe_psql('postgres', 'SELECT pg_is_xlog_replay_paused();') eq 't',
		"standby is paused in recovery on $restore_point");
}

# Initialize and start primary node
$node_primary = get_new_node('primary');
$node_primary->init(has_archiving => 1, allows_streaming => 1);
$node_primary->start;

# Create data before taking the backup
$node_primary->safe_psql('postgres', "CREATE TABLE table_foo AS SELECT generate_series(1,1000);");
# Take a backup from which all operations will be run
$node_primary->backup('my_backup');

# Create standby node based off my_backup, with streaming enabled
$node_standby = get_new_node("standby");
$node_standby->init_from_backup($node_primary, 'my_backup', has_streaming => 1);
$node_standby->start;

my $lsn0 = $node_primary->safe_psql('postgres', "SELECT pg_create_restore_point('rp0');");
# Switching WAL guarantees that the restore point is available to the standby
$node_primary->safe_psql('postgres', "SELECT pg_switch_xlog();");

# Find the next WAL segment to be archived
my $walfile_to_be_archived = $node_primary->safe_psql('postgres',
	"SELECT pg_xlogfile_name(pg_current_xlog_location());");

# Wait for the WAL to be written to disk on Standby and archived
my $archive_wait_query =
    "SELECT '$walfile_to_be_archived' <= last_archived_wal FROM pg_stat_archiver;";
$node_primary->poll_query_until('postgres', $archive_wait_query)
    or die "Timed out while waiting for WAL segment to be archived";
$node_primary->wait_for_catchup($node_standby, 'replay', $node_primary->lsn('write'));

# Create a new standby with restore enabled, based off the original backup
$node_standby_dr = get_new_node("standby_dr");
$node_standby_dr->init_from_backup($node_primary, 'my_backup', has_restoring => 1, standby => 0);

# Set recovery_target_timeline to "latest" since it's not the default
$node_standby_dr->append_conf('recovery.conf', qq(recovery_target_timeline = 'latest'));

# Enable `hot_standby`
$node_standby_dr->append_conf('postgresql.conf', qq(hot_standby = 'on'));

# Set rp0 as a restore point to pause on start up
$node_standby_dr->append_conf('postgresql.conf', qq(gp_pause_on_restore_point_replay = 'rp0'));
# Start the standby
$node_standby_dr->start;
test_pause_in_recovery('rp0', $lsn0, 1000);

# Make sure the promoted standby has archiving set to the same archive location before promotion
# so that the timeline history file gets archived.
ok($node_primary->safe_psql('postgres', 'SHOW archive_command;') eq $node_standby_dr->safe_psql('postgres', 'SHOW archive_command;'),
"check if archive_command is the same for both primary and standby");

# Promote the standby node while the primary is still up
# thus causing a timeline conflict
$node_standby->promote;

# Create some INSERT records and switch WAL to make this WAL segment
# file available to the standby
$node_primary->safe_psql('postgres', "INSERT INTO table_foo SELECT generate_series(1,10);");
$node_primary->safe_psql('postgres', "SELECT pg_switch_xlog();");

# Create another simple table with small data on the promoted standby node
# Swtich WAL
$node_standby->safe_psql('postgres', "INSERT INTO table_foo VALUES (generate_series(1001,2000))");
$node_standby->safe_psql('postgres', "SELECT pg_switch_xlog();");

# Create a second restore point. Switch WAL
my $lsn_standby = $node_standby->safe_psql('postgres', "SELECT pg_create_restore_point('rp_standby');");
$node_standby->safe_psql('postgres', "SELECT pg_switch_xlog();");

# Set `gp_pause_on_restore_point_replay` GUC to second restore point
# send SIGHUP (pg_ctl reload) to second standby node and resume WAL
# Advance to rp_standby
$node_standby_dr->append_conf('postgresql.conf', qq(gp_pause_on_restore_point_replay = 'rp_standby'));
$node_standby_dr->reload;
$node_standby_dr->safe_psql('postgres', "SELECT pg_xlog_replay_resume();");

# Validate that the secondary Standby node reached the second restore point rp_standby and has not
# become blocked waiting for new WAL on the old timeline
test_pause_in_recovery('rp_standby', $lsn_standby, 2000);

# Set the value of gp_pause_on_restore_point_replay to a non-existent restore point
# to show that subsequently resuming WAL replay will result in a FATAL error because
# WAL replay will stop without the restore point being reached.
$node_standby_dr->append_conf('postgresql.conf', qq(gp_pause_on_restore_point_replay = 'rp_invalid'));

$node_standby_dr->reload;
$node_standby_dr->safe_psql('postgres', "SELECT pg_xlog_replay_resume();");

# At this point standby_dr should have failed,
# wait up to 60 seconds for standby_dr to terminate
foreach my $i (0..6000)
{
	last if ! -f $node_standby_dr->data_dir . '/postmaster.pid';
	usleep(100_000);
}

# Check if the standby_dr has indeed been terminated.
my $stderr;
my $ret = $node_standby_dr->psql('postgres', 'select 1', stderr => \$stderr);
isnt($ret, 0, "check if standby_dr is down");
ok($stderr =~ qr/could not connect to server/, 'standby_dr should be down');

my $logfile = slurp_file($node_standby_dr->logfile());
ok($logfile =~ qr/FATAL:  recovery ended before configured restore point pause target "rp_invalid" was reached/,
	'recovery end before target reached is a fatal error');

$node_standby_dr->_update_pid(0);

# Verify that a promoted node with an invalid gp_pause_on_restore_point_replay
# GUC setting does not encounter a FATAL error after recovery completion.
$node_standby->append_conf('postgresql.conf', qq(gp_pause_on_restore_point_replay = 'rp_invalid'));
$node_standby->kill9();
$node_standby->start();
$node_standby->poll_query_until('postgres', 'SELECT 1', '1')
	or die "promoted standby failed to start with invalid gp_pause_on_restore_point_replay GUC set";
ok(1, 'promoted segment comes up after crash recovery with invalid gp_pause_on_restore_point_replay GUC set');

$node_primary->teardown_node;
$node_standby->teardown_node;
