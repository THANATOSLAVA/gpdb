---
title: gp_stat_database_conflicts 
---

The `gp_stat_database_conflicts` view will contain one row per segment per database, showing database-wide statistics about query cancels occurring due to conflicts. This view will only contain information on a [Disaster Recovery cluster under Read Replica Mode](https://techdocs.broadcom.com/us/en/vmware-tanzu/data-solutions/tanzu-greenplum-disaster-recovery/1-2/gp-disaster-recovery/read_replica.html)

|column|type|description|
|------|----|-----------|
|`gp_segment_id`|integer|Unique identifier of a segment (or coordinator) instance.|
|`datid`|oid|OID of a database.|
|`datname`|name|Name of this database.|
|`confl_tablespace`|bigint|Number of queries in this database that have been canceled due to dropped tablespaces.|
|`confl_lock`|bigint|Number of queries in this database that have been canceled due to lock timeouts.|
|`confl_snapshot`|bigint|Number of queries in this database that have been canceled due to old snapshots.|
|`confl_bufferpin`|bigint|Number of queries in this database that have been canceled due to pinned buffers.|
|`confl_deadlock`|bigint|Number of queries in this database that have been canceled due to deadlocks.|

> **Note** As this is not a `pg_catalog` view, you must run the following command to make this view available:

```
CREATE EXTENSION gp_pitr;
```

**Parent topic:** [System Catalogs Definitions](../system_catalogs/catalog_ref-html.html)
