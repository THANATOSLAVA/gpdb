# gpctl delete mirrors

Removes all mirror segments from a Greenplum Database system, converting it to a mirrorless (primary-only) configuration.

## <a id="section2"></a>Synopsis

```
gpctl delete mirrors
    [--catalog-only]
    [--dry-run]
    [--ignore-backup-files]
    [--segment-batch-size <n>]
    [--timeout <duration>]
    [--master-data-directory <master_data_directory>]
    [--verbose]

gpctl delete mirrors --clean

gpctl delete mirrors -h | --help
```

## <a id="section3"></a>Description

The `gpctl delete mirrors` utility permanently removes all mirror segments from a running Greenplum Database cluster, converting it from a mirrored configuration to a mirrorless (primary-only) configuration.

> **Important** This operation is DESTRUCTIVE and IRREVERSIBLE once confirmed. Mirror data directories are permanently deleted and WAL replication slots are dropped. A cluster restart is required after the operation completes to apply the recommended GUC changes for mirrorless mode.

Before any destructive changes are made, the utility displays a table of mirror segments to be removed, grouped by host, and prompts you to confirm the operation.

The utility performs the following tasks:

- Validates that all primary segments are up and the cluster is balanced. If any primary is down, or if a mirror is currently acting as primary (due to a failover), the operation is rejected. Run `gprecoverseg` and `gprecoverseg -r` to restore balance before proceeding.
- Verifies that all primary segments are reachable via a distributed query. If any primary is unreachable (double-fault scenario), the operation is rejected before making any changes.
- Validates that mirror data directories do not contain backup-related directories. If any are detected, the operation is aborted without making any changes. Use `--ignore-backup-files` to skip this check.
- Stops all mirror segments that are currently running. Mirrors that are already down are skipped.
- Triggers an FTS (Fault Tolerance Service) probe and polls the catalog until all mirrors are confirmed down.
- Removes mirror replication entries from `pg_hba.conf` on all primary segment hosts.
- Deregisters all mirror segments from the `gp_segment_configuration` catalog table in an atomic transaction. This is the point of no return — changes after this step cannot be automatically rolled back.
- Drops internal WAL replication slots on primary segments.
- Deletes mirror data directories and tablespace directories from all segment hosts (skipped if `--catalog-only` is specified).

### <a id="prerequisites"></a>Prerequisites

Before running this utility, ensure that:

- The Greenplum Database cluster is up and running.
- All primary segments are up and the cluster is balanced (run `gpstate` to verify).
- [`gpservice`](gpservice.html) is configured and running on all hosts.
- The `MASTER_DATA_DIRECTORY` environment variable is set, or the `--master-data-directory` flag is provided.
- No backup data exists in mirror data directories that should be preserved.

> **Important** During the mirror removal process, Greenplum Database should be under minimal workload; heavy write activity may cause the operation to time out waiting for mirrors to stop.

### <a id="typical-workflow"></a>Typical Workflow

1. **Preview (optional)** — Run `gpctl delete mirrors --dry-run` to display the mirrors that would be removed without making any changes.
2. **Delete mirrors** — Run `gpctl delete mirrors` and confirm the operation when prompted.
3. **Apply GUC changes** — After the operation completes, apply the recommended GUC changes for optimal mirrorless performance. See [Post-Operation Configuration](#section5).
4. **Restart the cluster** — Restart the cluster using `gpstop -ar`.

If the hub process crashes before the catalog is updated, use `gpctl delete mirrors --clean` to roll back the operation. See [Rollback Upon Failure](#section6).

## <a id="section4"></a>Options

--catalog-only
:   Removes mirror segments from the catalog and drops replication slots, but retains data directories on disk. To remove the directories later, SSH to each segment host and run `rm -rf <data-dir>`. Use this option when you want to deregister mirrors from the catalog immediately but prefer to delete the data directories manually during a scheduled maintenance window, or when you need to inspect the directories before permanent removal. Cannot be combined with `--clean`.

--dry-run
:   Validates preconditions and displays the mirrors that would be removed without making any changes. Can be combined with `--catalog-only` to preview that mode. Cannot be combined with `--clean`.

--ignore-backup-files
:   Skips the pre-flight check that detects backup-related directories in mirror data directories. By default, the utility aborts when any directory inside a mirror data directory has a name that contains the substring `backup` or `dump` (case-insensitive), to prevent accidental deletion of backup data. Examples of directory names that are flagged:

| Pattern matched | Example directory names |
|-----------------|------------------------|
| `backup`        | `backups/`, `my_backups/`, `DAILY_BACKUP_2024/` |
| `dump`          | `db_dumps/`, `20240101_dump/`, `dump_archive/` |

Only directories are checked — individual files such as `backup_label.old` are not flagged.

Before using this option, confirm that no backup data in those directories needs to be preserved. If backups are present, move them to primary segment directories before mirror removal.

--segment-batch-size <n>
:   Maximum number of mirror segments to delete concurrently per agent host during directory deletion. Valid range: 1 to 128. Default: 16.

--timeout <duration>
:   Per-directory deletion timeout as a Go duration string (for example, `30m`, `2h`, `4h30m`). Default: `2h`. Timeouts are non-fatal — other directories continue to be deleted and the cluster remains in mirrorless mode. Any directories that could not be removed are reported on the console and must be removed manually. Increase this value for large mirror data directories or slow storage.

--clean
:   Recovers from a hub process crash that interrupted a previous `gpctl delete mirrors` operation. Only needed after a hub crash — normal Ctrl+C interruptions are rolled back automatically. Cannot be combined with `--dry-run` or `--catalog-only`.

The behavior depends on how far the interrupted operation had progressed:

- **Pre-catalog crash** (catalog not yet updated): The utility prompts for confirmation, then restores `pg_hba.conf` mirror entries, restarts any stopped mirrors, and triggers an FTS probe to return the cluster to its previous state. If you decline, the operation is cancelled and the state file is retained for a later `--clean` run.

- **Post-catalog failure** (mirrors already deregistered): Rollback is not possible — the catalog changes are irreversible. The utility prints the remaining cleanup steps (data directories to remove, and replication slot SQL if applicable) so you can complete them manually. For the full output format, see [Rollback Upon Failure](#section6).

- **No interrupted operation found**: Prints `"no previous delete mirrors operation found, nothing to clean"` and exits.

--master-data-directory <master_data_directory>
:   Path to the master data directory. Defaults to `$MASTER_DATA_DIRECTORY` if set.

--verbose
:   Displays detailed log messages during the execution of the utility.

-h \| --help
:   Shows help about `gpctl delete mirrors` command line arguments, and exit.

## <a id="section5"></a>Post-Operation Configuration

After `gpctl delete mirrors` completes successfully, the cluster is running in mirrorless mode but is still configured with replication GUCs. For optimal performance in mirrorless mode, add the following settings to `postgresql.conf` on the master and all primary segments, then restart the cluster using `gpstop -ar`:

```
wal_level=minimal
max_wal_senders=0
max_replication_slots=0
wal_keep_segments=0
```

> **Note** These GUCs are not modifiable at run time in Greenplum Database 6; they must be set by editing `postgresql.conf` directly on each host. `gpconfig` cannot be used to change these parameters.

> **Note** If a standby master or DR replication is configured in your environment, do not set `wal_level=minimal` and do not set `max_wal_senders` or `max_replication_slots` to `0`. Keep `wal_level=archive` and adjust the other parameters as appropriate for your replication topology.

> **Note** For the complete set of recommended GUC settings for mirrorless clusters, including additional tuning parameters, see [Recommended GUCs for mirrorless cluster](../../../gpvirtual/vsphere/greenplum-ha-service-installation.html#mirrorless-GUCs).


## <a id="section6"></a>Rollback Upon Failure

### Pre-catalog failure

If `gpctl delete mirrors` fails or is interrupted **before** the catalog is updated, all changes are automatically rolled back to maintain cluster consistency. This includes:

- Restarting any mirror segments that were stopped during the operation.
- Restoring `pg_hba.conf` entries on primary segment hosts.
- Triggering an FTS probe to re-detect the restarted mirrors.

If the hub process crashes before the catalog is updated, run `gpctl delete mirrors --clean` to perform the same rollback. The utility prompts for confirmation before making any changes. If you decline, the state file is retained so you can retry later.

### Post-catalog failure

If the hub crashes **after** the catalog is updated (mirrors already deregistered), **rollback is not possible** — the catalog changes are irreversible. The cluster is in mirrorless mode, but mirror data directories and replication slots may remain on the segment hosts and must be cleaned up manually.

Run `gpctl delete mirrors --clean` to view the remaining cleanup steps. The utility prints a per-host listing of the data directories to remove:

```
Mirrors have been removed from the catalog. Rollback is not possible.
If the following data directories still exist on segment hosts, remove them manually:

  On host sdw1:
    rm -rf '/data/mirror/gpseg0'  # content=0 dbid=5
    rm -rf '/data/mirror/gpseg1'  # content=1 dbid=6
  On host sdw2:
    rm -rf '/data/mirror/gpseg2'  # content=2 dbid=7
```

> **Note** `--clean` provides guidance only — it does not perform any cleanup automatically. All remaining resources must be removed manually as shown above.

### Partial directory deletion failure

If the catalog update and replication slot drop succeed but some data directories cannot be deleted (for example, due to permission errors), the operation exits with a non-zero status. The console displays the affected directories and manual remove instructions

```
WARNING: Mirror removal completed with partial failures.
WARNING: The following data directories could not be deleted and must be removed manually:
WARNING:   sdw1:/data/mirror/gpseg2 (content ID 2)
ERROR: mirror removal completed with partial failures: some data directories could not be deleted, remove them manually
```

> **Note** If some directories could not be deleted, the state file is preserved. Run `gpctl delete mirrors --clean` to retrieve the per-host directory listing for manual removal (same output format as the post-catalog failure path in [Rollback Upon Failure](#section6)).

After removing the remaining directories manually, the cluster is fully in mirrorless mode. Apply the [Post-Operation Configuration](#section5) GUC changes and restart the cluster.


## <a id="section7"></a>Handling Interrupt

- **SIGINT (Ctrl+C)**: Prompts the user to confirm termination. If confirmed, the utility stops and performs the appropriate recovery. If the interrupt occurs before the catalog is updated, changes are automatically rolled back in memory. If it occurs after the catalog is updated, mirrors are already deregistered and remaining replication slots and data directories must be cleaned up manually (see [Rollback Upon Failure](#section6)).
- **SIGTERM**: Terminates the operation immediately and initiates automatic recovery. If interrupted after the catalog is updated, remaining replication slots and data directories must be cleaned up manually (see [Rollback Upon Failure](#section6)).
- **SIGHUP**: This signal is ignored and will not affect the program's execution.


## <a id="section8"></a>Log File

The log files for the `gpctl delete mirrors` utility are by default stored in the `~/gpAdminLogs/` directory. The filename follows the pattern `gpctl_delete_mirrors_<date>.log`.


## <a id="section9"></a>Examples

To preview the mirrors that would be removed without making any changes:

```bash
$ gpctl delete mirrors --dry-run
```

To remove all mirror segments from the cluster:

```bash
$ gpctl delete mirrors
```

To remove mirrors from the catalog and drop replication slots, but retain data directories on disk:

```bash
$ gpctl delete mirrors --catalog-only
```

To preview what a catalog-only run would do without making any changes:

```bash
$ gpctl delete mirrors --catalog-only --dry-run
```

To recover from a hub crash that interrupted a delete mirrors operation (rolls back if pre-catalog, or prints manual cleanup steps if post-catalog):

```bash
$ gpctl delete mirrors --clean
```

To skip the backup file check and proceed with mirror removal:

```bash
$ gpctl delete mirrors --ignore-backup-files
```

To control how many mirror directories are deleted concurrently per host:

```bash
$ gpctl delete mirrors --segment-batch-size 8
```

To set a custom per-directory deletion timeout:

```bash
$ gpctl delete mirrors --timeout 4h
```

To remove mirrors with verbose logging and a custom master data directory:

```bash
$ gpctl delete mirrors --verbose --master-data-directory /data/master/gpseg-1
```


## <a id="section10"></a>See Also

[gpaddmirrors](gpaddmirrors.html), [gprecoverseg](gprecoverseg.html), [gpstate](gpstate.html)
