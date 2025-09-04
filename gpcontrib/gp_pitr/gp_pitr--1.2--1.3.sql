/* gpcontrib/gp_pitr/gp_pitr--1.2--1.3.sql */

-- complain if script is sourced in psql, rather than via ALTER EXTENSION
\echo Use "ALTER EXTENSION gp_pitr UPDATE TO '1.3'" to load this file. \quit

CREATE OR REPLACE FUNCTION gp_cleanup_unused_rp_snapshots(varchar DEFAULT '')
	RETURNS integer
AS '$libdir/gp_pitr', 'gp_cleanup_unused_rp_snapshots'
	LANGUAGE C VOLATILE;

GRANT EXECUTE ON FUNCTION gp_cleanup_unused_rp_snapshots(varchar) TO public;
