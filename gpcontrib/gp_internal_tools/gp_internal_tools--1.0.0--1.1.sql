-- complain if script is sourced in psql, rather than via ALTER EXTENSION
\echo Use "ALTER EXTENSION gp_internal_tools UPDATE TO '1.1'" to load this file. \quit

CREATE FUNCTION pg_catalog.gp_backend_info(OUT id integer,
                                           OUT type "char",
                                           OUT content integer,
                                           OUT host text,
                                           OUT port integer,
                                           OUT pid integer)
RETURNS SETOF record
AS '$libdir/gp_backend_info.so', 'gp_backend_info'
IMMUTABLE LANGUAGE C STRICT EXECUTE ON MASTER;
