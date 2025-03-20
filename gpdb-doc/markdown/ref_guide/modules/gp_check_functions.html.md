# gp_check_functions

The `gp_check_functions` module implements views that identify missing and orphaned relation files. The module also exposes a user-defined function that you can use to move orphaned files.
This module also features a view to identify orphaned backends across cluster.

The `gp_check_functions` module is a Greenplum Database extension.

## <a id="topic_reg"></a>Installing and Registering the Module

The `gp_check_functions` module is installed when you install Greenplum Database. Before you can use the views defined in the module, you must register the `gp_check_functions` extension in each database in which you want to use the views:
o

```
CREATE EXTENSION gp_check_functions;
```

Refer to [Installing Additional Supplied Modules](../../install_guide/install_modules.html) for more information.


## <a id="missingfiles"></a>Checking for Missing and Orphaned Data Files

Greenplum Database considers a relation data file that is present in the catalog, but not on disk, to be missing. Conversely, when Greenplum encounters an unexpected data file on disk that is not referenced in any relation, it considers that file to be orphaned.

Greenplum Database provides the following views to help identify if missing or orphaned files exist in the current database:

- [gp_check_orphaned_files](#orphaned)
- [gp_check_missing_files](#missing)
- [gp_check_missing_files_ext](#missing_ext)

Consider it a best practice to check for these conditions prior to expanding the cluster or before offline maintenance.

By default, the views in this module are available to `PUBLIC`.

### <a id="orphaned"></a>gp_check_orphaned_files

The `gp_check_orphaned_files` view scans the default and user-defined tablespaces for orphaned data files. Greenplum Database considers normal data files, files with an underscore (`_`) in the name, and extended numbered files (files that contain a `.<N>` in the name) in this check. `gp_check_orphaned_files` gathers results from the Greenplum Database master and all segments.

|Column|Description|
|------|-----------|
| gp_segment_id | The Greenplum Database segment identifier. |
| tablespace | The identifier of the tablespace in which the orphaned file resides. |
| filename | The file name of the orphaned data file. |
| filepath | The file system path of the orphaned data file, relative to the data directory of the master or segment. |

> **Caution** Use this view as one of many data points to identify orphaned data files. Do not delete files based solely on results from querying this view.


### <a id="missing"></a>gp_check_missing_files

The `gp_check_missing_files` view scans heap and append-optimized, column-oriented tables for missing data files. Greenplum considers only normal data files (files that do not contain a `.` or an `_` in the name) in this check. `gp_check_missing_files` gathers results from the Greenplum Database master and all segments.

|Column|Description|
|------|-----------|
| gp_segment_id | The Greenplum Database segment identifier. |
| tablespace | The identifier of the tablespace in which the table resides. |
| relname | The name of the table that has a missing data file(s). |
| filename | The file name of the missing data file. |


### <a id="missing_ext"></a>gp_check_missing_files_ext

The `gp_check_missing_files_ext` view scans only append-optimized, column-oriented tables for missing extended data files. Greenplum Database considers both normal data files and extended numbered files (files that contain a `.<N>` in the name) in this check. Files that contain an `_` in the name, and `.fsm`, `.vm`, and other supporting files, are not considered. `gp_check_missing_files_ext` gathers results from the Greenplum Database segments only.

|Column|Description|
|------|-----------|
| gp_segment_id | The Greenplum Database segment identifier. |
| tablespace | The identifier of the tablespace in which the table resides. |
| relname | The name of the table that has a missing extended data file(s). |
| filename | The file name of the missing extended data file. |


## <a id="moveorphanfiles"></a>Moving Orphaned Data Files

The `gp_move_orphaned_files()` user-defined function (UDF) moves orphaned files found by the [gp_check_orphaned_files](#orphaned) view into a file system location that you specify.

The function signature is: `gp_move_orphaned_files( <target_directory> TEXT )`.

`<target_directory>` must exist on all segment hosts before you move the files, and the specified directory must be accessible by the `gpadmin` user. If you specify a relative path for `<target_directory>`, it is considered relative to the data directory of the master or segment.

Greenplum Database renames each moved data file to one that reflects the original location of the file in the data directory. The file name format differs depending on the tablespace in which the orphaned file resides:

| Tablespace | Renamed File Format|
|------|-----------|
| default | `seg<num>_base_<database-oid>_<relfilenode>` |
| global | `seg<num>_global_<relfilenode>` |
| user-defined | `seg<num>_pg_tblspc_<tablespace-oid>_<gpdb-version>_<database-oid>_<relfilenode>` |

For example, if a file named `12345` in the default tablespace is orphaned on primary segment 2,

```
SELECT * FROM gp_move_orphaned_files('/home/gpadmin/orphaned');
```

moves and renames the file as follows:

| Original Location | New Location and File Name |
|------|-----------|
| `<data_directory>/base/13700/12345` | `/home/gpadmin/orphaned/seg2_base_13700_12345` |

`gp_move_orphaned_files()` returns both the original and the new file system locations for each file that it moves, and also provides an indication of the success or failure of the move operation.

Once you move the orphaned files, you may choose to remove them or to back them up.

## <a id="examples"></a>Examples

Check for missing and orphaned non-extended files:

``` sql
SELECT * FROM gp_check_missing_files;
SELECT * FROM gp_check_orphaned_files;
```

Check for missing extended data files for append-optimized, column-oriented tables:

``` sql
SELECT * FROM gp_check_missing_files_ext;
```

Move orphaned files to the `/home/gpadmin/orphaned` directory:

``` sql
SELECT * FROM gp_move_orphaned_files('/home/gpadmin/orphaned');
```

## <a id="orphanedbackends"></a> Checking for Orphaned Backends

Greenplum Database identifies a backend as orphaned if a segment backend with a session ID has no corresponding backend with the same session ID on the master.

Greenplum Database provides the following view to help list all orphaned backends that exist cluster-wide:
- [gp_orphaned_backends](#orphanedbackends)

### <a id="orphanedbackends"></a>gp_orphaned_backends
The `gp_orphaned_backends` view provides a cluster-wide list of orphaned backends, displaying the [`pg_stat_activity` ](#pg_stat_activity) information for each.

|Column|Type|References| Description                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
|------|----|----------|------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
|`segment_id`|integer| | Unique identifier of a segment (or master) instance                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
|`datid`|oid|pg_database.oid| Database OID                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
|`datname`|name| | Database name                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
|`pid`|integer| | Process ID of this backend                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
|`sess_id`|integer| | Session ID                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
|`usesysid`|oid|pg_authid.oid| OID of the user logged into this backend                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
|`usename`|name| | Name of the user logged into this backend                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
|`application_name`|text| | Name of the application that is connected to this backend                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
|`client_addr`|inet| | IP address of the client connected to this backend. If this field is null, it indicates either that the client is connected via a Unix socket on the server machine or that this is an internal process such as autovacuum.                                                                                                                                                                                                                                                                                                                                                                                                                                |
|`client_hostname`|text| | Host name of the connected client, as reported by a reverse DNS lookup of client_addr. This field will only be non-null for IP connections, and only when log_hostname is enabled.                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
|`client_port`|integer| | TCP port number that the client is using for communication with this backend, or -1 if a Unix socket is used                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
|`backend_start`|timestamptz| | Time backend process was started                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
|`xact_start`|timestamptz| | Transaction start time                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
|`query_start`|timestamptz| | Time query began execution                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
|`state_change`|timestampz| | Time when the `state` was last changed                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
|`waiting`|boolean| | True if waiting on a lock, false if not waiting                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
|`state`|text| | Current overall state of this backend. Possible values are:<br/><br/>-   `active`: The backend is running a query.<br/><br/>-   `idle`: The backend is waiting for a new client command.<br/><br/>-   `idle in transaction`: The backend is in a transaction, but is not currently running a query.<br/><br/>-   `idle in transaction (aborted)`: This state is similar to idle in transaction, except one of the statements in the transaction caused an error.<br/><br/>-   `fastpath function call`: The backend is running a fast-path function.<br/><br/>-   `disabled`: This state is reported if `track_activities` is deactivated in this backend. |
|`query`|text| | Text of this backend's most recent query. If `state` is active this field shows the currently running query. In all other states, it shows the last query that was run.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
|`waiting_reason`|text| | Reason the server process is waiting. The value can be: lock, replication, or resgroup                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
|`rsgid`|oid|pg_resgroup.oid| Resource group OID or `0`.<br/><br/>See [Note](#rsg_note).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
|`rsgname`|text|pg_resgroup.rsgname| Resource group name or `unknown`.<br/><br/>See [Note](#rsg_note).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
|`rsgqueueduration`|interval| | For a queued query, the total time the query has been queued.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |

## <a id="examples"></a>Example

Check for orphaned backends:

``` sql
SELECT * FROM gp_orphaned_backends;
```

## <a id="aoseg"></a>Checking Append-Optimized Tables

Every append-optimized table has a separate metadata table which includes information such as the number of records in each of the table's file segments. The `gp_toolkit` schema includes a set of diagnostic functions for checking such metadata tables. Refer to [gp_toolkit](../../ref_guide/gp_toolkit.html) for more information.

The `gp_check_functions` module also provides several diagnostic functions for checking append-optimized metadata tables.

### <a id="aosegall"></a>\_\_gp\_aoseg\_all\(\)

This function returns metadata information contained in the append-optimized table's on-disk segment file of all append-optimized table in the current database.

Compared to [gp_toolkit.\_\_gp_aoseg(regclass)](../../ref_guide/gp_toolkit.html), this function is more efficient in retrieving information for all/many append-optimized tables in one single query.

|Column|Description|
|------|-----------|
|aorel|The append-optimized table OID.|
|segment\_id|The database segment ID.|
|segno|The file segment number.|
|eof|The effective end of file for this file segment.|
|tupcount|The total number of tuples in the segment, including invisible tuples.|
|varblockcount|The total number of varblocks in the file segment.|
|eof\_uncompressed|The effective end of file for this file segment.|
|modcount|The number of data modification operations.|
|formatversion|Internally used version number of the file format.|
|state|The state of the file segment. Indicates if the segment is active (1) or ready to be dropped after compaction (2).|

### <a id="aocssegall"></a>\_\_gp\_aocsseg\_all\(\)

This function returns metadata information contained in a column-oriented append-optimized table's on-disk segment file, excluding non-visible rows, of all column-oriented append-optimized tables in the current database. Each row describes a segment for a column in the table.

Compared to [gp_toolkit.\_\_gp_aocsseg(regclass)](../../ref_guide/gp_toolkit.html), this function is more efficient in retrieving information for all/many append-optimized tables in one single query.

|Column|Description|
|------|-----------|
|aocsrel|The column-oriented append-optimized table OID.|
|segment\_id|The database segment ID.|
|segno|The file segment number.|
|column\_num|The column number.|
|physical\_segno|The number of the segment in the segment file.|
|tupcount|The number of rows in the segment, excluding hidden tuples.|
|eof|The effective end of file for the segment.|
|eof\_uncompressed|The end of file for the segment if the data were uncompressed.|
|modcount|A count of data modification operations for the segment.|
|formatversion|Internally used version number of the file format.|
|state|The state of the file segment. Indicates if the segment is active (1) or ready to be dropped after compaction (2).|

### <a id="aosegallsummary"></a>\_\_gp\_aoseg\_all\_summary\(\)

This function returns aggregated metadata information contained in all the on-disk segment files of every append-optimized table \(row-oriented and column-oriented included\) in the current database.

|Column|Description|
|------|-----------|
|rel|The append-optimized table OID.|
|segment\_id|The database segment ID.|
|column\_num|The column number \(only meaningful for column-oriented tables\).|
|tupcount|The total number of tuples in the segment, including invisible tuples.|
|varblockcount|The total number of varblocks in the file segment.|
|eof|The effective end of file for this file segment.|
|eof\_uncompressed|The effective end of file for this file segment.|
|modcount|The number of data modification operations.|
|formatversion|Internally used version number of the file format.|

## <a id="bloatdiag"></a>Checking for Tables that Need Routine VACUUM
### <a id="bloatdiagao"></a>gp\_bloat\_diag/gp\_bloat\_diag\_appendoptimized

This view shows append-optimized tables that have bloat \(the actual number of pages on disk exceeds the expected number of pages given the table statistics\).

The columns displayed by this view are identical to [gp_toolkit.\_\_gp_bloat_diag(regclass)](../../ref_guide/gp_toolkit.html) which shows table bloat information for heap-storage tables. Please refer to the documentation page of [gp_toolkit.\_\_gp_bloat_diag(regclass)](../../ref_guide/gp_toolkit.html) for usage and notes. 

### <a id="bloatestimateao"></a>gp\_bloat\_diag/gp\_bloat\_estimates\_appendoptimized

This view shows unopinionated information about table bloat in all append-optimized tables.

The columns displayed by this view are identical to [gp_toolkit.\_\_gp_bloat_estimates(regclass)](../../ref_guide/gp_toolkit.html) which shows unopinionated table bloat information for heap-storage tables. Please refer to the documentation page of [gp_toolkit.\_\_gp_bloat_diag(regclass)](../../ref_guide/gp_toolkit.html) for usage and notes. 
