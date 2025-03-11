-- Validate that standby performs DTM recovery upon promotion.

include: helpers/server_helpers.sql;

CREATE EXTENSION IF NOT EXISTS gp_inject_fault;

-- Check that are starting with a clean slate, standby must be in sync
-- with master.
select application_name, state, sync_state from pg_stat_replication;

-- Scenario1: standby broadcasts commit-prepared for a transaction
-- that was prepared on master.

-- Suspend master backend before it sends commit-prepared
select gp_inject_fault('dtm_broadcast_commit_prepared', 'suspend', dbid)
from gp_segment_configuration where content = -1 and role = 'p';

1&: create table committed_by_standby(a int, b int);

select gp_wait_until_triggered_fault('dtm_broadcast_commit_prepared', 1, dbid)
from gp_segment_configuration where content = -1 and role = 'p';

-- Scenario2: standby broadcasts abort-prepared for a transaction that
-- doesn't have distributed commit recorded in XLOG.  Inject faults
-- such that the QD backend errors out after prepare broadcast and
-- then suspends in AbortTransaction(), before it can send abort
-- prepared broadcast.  QEs still have the transaction as prepared.
select gp_inject_fault('transaction_abort_after_distributed_prepared', 'error', dbid)
from gp_segment_configuration where content = -1 and role = 'p';
select gp_inject_fault('transaction_abort_failure', 'suspend', dbid)
from gp_segment_configuration where content = -1 and role = 'p';

2&: create table aborted_by_standby(a int, b int);

select gp_wait_until_triggered_fault('transaction_abort_failure', 1, dbid)
from gp_segment_configuration where content = -1 and role = 'p';

-- Promote standby
select pg_ctl(datadir, 'promote') from gp_segment_configuration
where content = -1 and role = 'm';

-- "-1S" means connect to standby's port assuming it's accepting
-- connections.  This select should succeed because the create table
-- transaction's commit prepared broadcast must have been sent by
-- standby after promotion.
-1S: select count(*) from committed_by_standby;

-- Should fail because the create table transaction's abort prepared
-- broadcast must have been sent by standby after promotion.
-1S: select count(*) from aborted_by_standby;

-1Sq:

-- Reset faults.  The suspended backend will be unblocked and try to
-- broadcast commit prepared again.  QEs ignore this request, so that
-- broadcast is essentially a no-op.
select gp_inject_fault('all', 'reset', dbid)
from gp_segment_configuration where content = -1 and role = 'p';
1<:
2<:

-- Destroy and recreate the standby
select pg_ctl(datadir, 'stop', 'immediate') from gp_segment_configuration
where content = -1 and role = 'm';
-- Standby details need to be stored in a separate table because
-- reinitialize_standby() first removes standby from catalog and then
-- adds it to the catalog using gpinitstandby.  If temp table is not
-- used and the function is invoked directly on
-- gp_segment_configuration, we get a deadlock.  The backend started
-- by gpinitstandby needs access exclusive lock and the backend for
-- this isolation spec is already holding an access share lock on
-- gp_segment_configuration.
-- NOTE: the select query should fail since the gang for master has been
-- terminated by the dtx recovery process on standby during standby promote. We
-- do not test the result of the select query; just expect it fail so that the
-- next mpp query could recreate the gang and succeed.
-- start_ignore
select count(*) from committed_by_standby;
-- end_ignore
create table standby_config as (select hostname, datadir, port, role
from gp_segment_configuration where content = -1) distributed by (hostname);

select reinitialize_standby();

-- Sync state between master and standby must be restored at the end.
select wait_until_standby_in_state('streaming');
