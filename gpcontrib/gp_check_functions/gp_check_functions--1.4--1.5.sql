-- complain if script is sourced in psql, rather than via ALTER EXTENSION
\echo Use "ALTER EXTENSION gp_check_functions UPDATE TO '1.5'" to load this file. \quit

-- @function:
--        __gp_resgroup_get_bypassed_sessions
--
-- @out:
--        sess_id int - session id
--        rsgid oid - resource group oid
--
-- @doc:
--        UDF to retrieve sessions that have bypassed resource group assignment
--
--------------------------------------------------------------------------------

CREATE OR REPLACE FUNCTION __gp_resgroup_get_bypassed_sessions()
RETURNS TABLE (sess_id int,
    rsgid oid)
AS 'gp_check_functions.so','gp_resgroup_get_bypassed_sessions'
LANGUAGE C STRICT;
GRANT EXECUTE ON FUNCTION __gp_resgroup_get_bypassed_sessions() TO public;

--------------------------------------------------------------------------------
-- @view:
--        gp_resgroup_bypassed_queries
--
-- @doc:
--        Retrieve queries that have bypassed resource group assignment.
--
--------------------------------------------------------------------------------
CREATE OR REPLACE VIEW gp_resgroup_bypassed_queries AS
SELECT a.datname, a.usename, a.query, a.rsgname
FROM pg_stat_activity a
JOIN __gp_resgroup_get_bypassed_sessions() b
ON a.sess_id = b.sess_id;
