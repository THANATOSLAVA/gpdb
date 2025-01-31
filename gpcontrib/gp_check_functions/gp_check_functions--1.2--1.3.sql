-- complain if script is sourced in psql, rather than via ALTER EXTENSION
\echo Use "ALTER EXTENSION gp_check_functions UPDATE TO '1.3'" to load this file. \quit

--------------------------------------------------------------------------------
-- @view:
--        gp_orphaned_backends
--
-- @doc:
--        List all orphaned backends on a segment.
--        An orphaned backend refers to a backend on a segment
--        with a session ID that no longer has a corresponding
--        backend with the same session ID on the coordinator.
--------------------------------------------------------------------------------
CREATE OR REPLACE VIEW gp_orphaned_backends AS
SELECT *
FROM
	(
		SELECT gp_execution_segment() AS segment_id, *
		FROM gp_dist_random('pg_stat_activity')
	) AS seg
WHERE NOT EXISTS
		(
			SELECT 1
			FROM pg_stat_activity AS coord
			WHERE seg.sess_id = coord.sess_id
		);
