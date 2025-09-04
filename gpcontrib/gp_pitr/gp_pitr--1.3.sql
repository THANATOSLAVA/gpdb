/* gpcontrib/gp_pitr/gp_pitr--1.2.sql */

-- complain if script is sourced in psql, rather than via CREATE EXTENSION
\echo Use "CREATE EXTENSION gp_pitr" to load this file. \quit

CREATE FUNCTION gp_create_restore_point(
    IN restore_point_name text,
    OUT gp_segment_id smallint, OUT restore_lsn pg_lsn
)
    RETURNS SETOF record
AS '$libdir/gp_pitr', 'gp_create_restore_point'
LANGUAGE C VOLATILE STRICT EXECUTE ON MASTER;

COMMENT ON FUNCTION gp_create_restore_point(text) IS 'Create a named restore point on all segments';

REVOKE EXECUTE ON FUNCTION gp_create_restore_point(text) FROM public;

-- pg_switch_xlog wrapper functions to switch WAL segment files on Greenplum cluster-wide
CREATE FUNCTION gp_switch_wal(
    OUT gp_segment_id smallint, OUT pg_switch_wal pg_lsn, OUT pg_walfile_name text
)
    RETURNS SETOF record
AS '$libdir/gp_pitr', 'gp_switch_wal'
LANGUAGE C VOLATILE EXECUTE ON MASTER;

COMMENT ON FUNCTION gp_switch_wal() IS 'Switch WAL segment files on all segments';

REVOKE EXECUTE ON FUNCTION gp_switch_wal() FROM public;

CREATE VIEW gp_stat_archiver AS
SELECT -1 AS gp_segment_id, * FROM pg_stat_archiver
UNION
SELECT gp_execution_segment() AS gp_segment_id, * FROM gp_dist_random('pg_stat_archiver');

GRANT SELECT ON gp_stat_archiver TO PUBLIC;

CREATE OR REPLACE FUNCTION pg_control_system(OUT pg_control_version integer,
                                  OUT catalog_version_no integer,
                                  OUT system_identifier bigint,
                                  OUT pg_control_last_modified timestamp with time zone)
    RETURNS SETOF record
AS '$libdir/gp_pitr', 'pg_control_system'
LANGUAGE C VOLATILE STRICT;

CREATE OR REPLACE FUNCTION pg_control_checkpoint(OUT checkpoint_lsn pg_lsn,
                                      OUT previous_checkpoint_lsn pg_lsn,
                                      OUT redo_lsn pg_lsn,
                                      OUT redo_wal_file text,
                                      OUT timeline_id integer,
                                      OUT prev_timeline_id integer,
                                      OUT full_page_writes boolean,
                                      OUT next_xid text,
                                      OUT next_oid oid,
                                      OUT next_multixact_id xid,
                                      OUT next_multi_offset xid,
                                      OUT oldest_xid xid,
                                      OUT oldest_xid_dbid oid,
                                      OUT oldest_active_xid xid,
                                      OUT oldest_multi_xid xid,
                                      OUT oldest_multi_dbid oid,
                                      OUT checkpoint_time timestamp with time zone)
    RETURNS SETOF record
AS '$libdir/gp_pitr', 'pg_control_checkpoint'
LANGUAGE C VOLATILE STRICT;

CREATE OR REPLACE FUNCTION pg_control_recovery(OUT min_recovery_end_lsn pg_lsn,
                                    OUT min_recovery_end_timeline integer,
                                    OUT backup_start_lsn pg_lsn,
                                    OUT backup_end_lsn pg_lsn,
                                    OUT end_of_backup_record_required boolean)
    RETURNS SETOF record
AS '$libdir/gp_pitr', 'pg_control_recovery'
LANGUAGE C VOLATILE STRICT;

CREATE OR REPLACE FUNCTION pg_control_init(OUT max_data_alignment integer,
                                OUT database_block_size integer,
                                OUT blocks_per_segment integer,
                                OUT wal_block_size integer,
                                OUT bytes_per_wal_segment integer,
                                OUT max_identifier_length integer,
                                OUT max_index_columns integer,
                                OUT max_toast_chunk_size integer,
                                OUT large_object_chunk_size integer,
                                OUT bigint_timestamps boolean,
                                OUT float4_pass_by_value boolean,
                                OUT float8_pass_by_value boolean,
                                OUT data_page_checksum_version integer)
    RETURNS SETOF record
AS '$libdir/gp_pitr', 'pg_control_init'
LANGUAGE C VOLATILE STRICT;

CREATE OR REPLACE VIEW gp_stat_database_conflicts AS
SELECT gp_execution_segment() as gp_segment_id, * FROM
gp_dist_random('pg_stat_database_conflicts')
UNION ALL
SELECT -1 as gp_segment_id, * from pg_stat_database_conflicts;

CREATE OR REPLACE FUNCTION gp_cleanup_unused_rp_snapshots(varchar DEFAULT '')
	RETURNS integer
AS '$libdir/gp_pitr', 'gp_cleanup_unused_rp_snapshots'
LANGUAGE C VOLATILE;

GRANT EXECUTE ON FUNCTION gp_cleanup_unused_rp_snapshots(varchar) TO public;
