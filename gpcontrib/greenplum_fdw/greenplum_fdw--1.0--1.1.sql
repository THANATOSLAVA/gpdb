/* contrib/greenplum_fdw/greenplum_fdw--1.0--1.1.sql */

-- complain if script is sourced in psql, rather than via ALTER EXTENSION
\echo Use "ALTER EXTENSION greenplum_fdw UPDATE TO '1.1'" to load this file. \quit

CREATE FUNCTION get_ipaddr_by_hostname(hostname text, port integer)
RETURNS TABLE (ipaddr text)
AS 'MODULE_PATHNAME'
LANGUAGE C VOLATILE STRICT;
