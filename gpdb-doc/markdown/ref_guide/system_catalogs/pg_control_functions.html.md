---
title: pg_control_functions
---

The following functions print essential metadata information such as the catalog version. They also show information about write-ahead logging and checkpoint processing. This information is cluster-wide, and not specific to any one database. They provide most of the same information, from the same source, as pg_controldata, although in a form better suited to SQL functions.

|Function|Return Type|Description|
|------|-----------|-----------|
| pg_control_system() | record | Returns information about current control file state. |
| pg_control_checkpoint() | record | Returns information about current checkpoint state. |
| pg_control_recovery() | record | Returns information about recovery state. |
| pg_control_init() | record | Returns information about cluster initialization state. |

pg_control_system

|Column|Type|
|------|----|
| pg_control_version | integer |
| catalog_version_no | integer |
| system_identifier | bigint |
| pg_control_last_modified | timestamp with time zone |

pg_control_checkpoint

|Column|Type|
|------|----|
| checkpoint_lsn | pg_lsn |
| previous_checkpoint_lsn | pg_lsn |
| redo_lsn | pg_lsn |
| redo_wal_file | text |
| timeline_id | integer |
| prev_timeline_id | integer |
| full_page_writes | boolean |
| next_xid | text |
| next_oid | oid |
| next_multixact_id | xid |
| next_multi_offset | xid |
| oldest_xid | xid |
| oldest_xid_dbid | oid |
| oldest_active_xid | xid |
| oldest_multi_xid | xid |
| oldest_multi_dbid | oid |
| checkpoint_time | timestamp with time zone |

pg_control_recovery

|Column|Type|
|------|----|
| min_recovery_end_lsn | pg_lsn |
| min_recovery_end_timeline | integer |
| backup_start_lsn | pg_lsn |
| backup_end_lsn | pg_lsn |
| end_of_backup_record_required | boolean |

pg_control_init

|Column|Type|
|------|---|
| max_data_alignment | integer |
| database_block_size | integer |
| blocks_per_segment | integer |
| wal_block_size | integer |
| bytes_per_wal_segment | integer |
| max_identifier_length | integer |
| max_index_columns | integer |
| max_toast_chunk_size | integer |
| large_object_chunk_size | integer |
| bigint_timestamps | boolean |
| float4_pass_by_value | boolean |
| float8_pass_by_value | boolean |
| data_page_checksum_version | integer |

> **Note** As these are not `pg_catalog` functions, you must run the following command to make them available:

```
CREATE EXTENSION gp_pitr;
```

**Parent topic:** [System Catalogs Definitions](../system_catalogs/catalog_ref-html.html)
