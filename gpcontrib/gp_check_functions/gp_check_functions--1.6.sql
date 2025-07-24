-- complain if script is sourced in psql, rather than via CREATE EXTENSION
\echo Use "CREATE EXTENSION gp_check_functions" to load this file. \quit

CREATE OR REPLACE FUNCTION get_tablespace_version_directory_name()
RETURNS text
AS '$libdir/gp_check_functions'
LANGUAGE C;

--
-- __gp_aoseg_all()
--
-- Function to collect aoseg information for ALL ao tables.
-- This is faster than running the existing __gp_aoseg() for each table individually.
--
CREATE OR REPLACE FUNCTION __gp_aoseg_all()
RETURNS TABLE (aorel oid,
	segment_id integer,
    segno integer, eof bigint,
    tupcount bigint,
    varblockcount bigint,
    eof_uncompressed bigint,
    modcount bigint,
    formatversion smallint,
    state smallint)
AS '$libdir/gp_ao_co_diagnostics', 'gp_aoseg_wrapper'
LANGUAGE C STRICT;
GRANT EXECUTE ON FUNCTION __gp_aoseg_all() TO public;

--
-- __gp_aocsseg_all()
--
-- Function to collect aocsseg information for ALL co tables.
-- This is faster than running the existing __gp_aocsseg() for each table individually.
--
CREATE OR REPLACE FUNCTION __gp_aocsseg_all()
RETURNS TABLE(aocsrel oid,
	segment_id integer,
    segno integer,
    column_num smallint,
    physical_segno integer,
    tupcount bigint,
    eof bigint,
    eof_uncompressed bigint,
    modcount bigint,
    formatversion smallint,
    state smallint)
AS '$libdir/gp_ao_co_diagnostics', 'gp_aocsseg_wrapper'
LANGUAGE C STRICT;
GRANT EXECUTE ON FUNCTION __gp_aocsseg_all() TO public;

--
-- __gp_seg_all_summary()
--
-- Function to collect both AO and CO tables' segfile information with one
-- pg_class scan. Different than __gp_aoseg_all() and __gp_aocsseg_all(), 
-- here we summarize all segs for each table (if AO) or each column (for CO) 
-- and just print the summary numbers.
--
-- Note: we take summations of all segfiles for tupcount, varblockcount, eof, 
-- eof_uncompressed and modcount. We assume formatversion is the same for all segfiles.
--
-- In addition, this function EXECUTE ON ALL SEGMENTS for convenience.
--
CREATE OR REPLACE FUNCTION __gp_seg_all_summary()
RETURNS TABLE(rel oid,
	segment_id integer,
    column_num smallint,
    tupcount bigint,
    varblockcount bigint,
    eof bigint,
    eof_uncompressed bigint,
    modcount bigint,
    formatversion smallint)
AS 'gp_check_functions.so', 'gp_seg_all_summary'
LANGUAGE C STRICT EXECUTE ON ALL SEGMENTS;
GRANT EXECUTE ON FUNCTION __gp_seg_all_summary() TO public;

--------------------------------------------------------------------------------
-- @function:
--        __get_ao_segno_list
--
-- @in:
--
-- @out:
--        oid - relation oid
--        int - segment number
--        eof - eof of the segment file
--
-- @doc:
--        UDF to retrieve AO segment file numbers for each ao_row table
--
--------------------------------------------------------------------------------

CREATE OR REPLACE FUNCTION __get_ao_segno_list()
RETURNS TABLE (relid oid, segno int, eof bigint) AS
$$
DECLARE
  table_name text;
  rec record;
  cur refcursor;
  row record;
BEGIN
  -- iterate over the aoseg relations
  FOR rec IN SELECT tc.oid tableoid, tc.relname, ns.nspname
             FROM pg_appendonly a 
             JOIN pg_class tc ON a.relid = tc.oid 
             JOIN pg_namespace ns ON tc.relnamespace = ns.oid
             WHERE tc.relstorage = 'a' 
  LOOP
    table_name := rec.relname;
    -- Fetch and return each row from the aoseg table
    BEGIN
      OPEN cur FOR EXECUTE format('SELECT segno, eof '
                                  'FROM gp_toolkit.__gp_aoseg(''%I.%I'') ',
                                   rec.nspname, rec.relname);
      SELECT rec.tableoid INTO relid;
      LOOP
        FETCH cur INTO row;
        EXIT WHEN NOT FOUND;
        segno := row.segno;
        eof := row.eof;
        IF segno <> 0 THEN -- there's no '.0' file, it means the file w/o extension
          RETURN NEXT;
        END IF;
      END LOOP;
      CLOSE cur;
    EXCEPTION
      -- If failed to open the aoseg table (e.g. the table itself is missing), continue
      WHEN OTHERS THEN
      RAISE WARNING 'Failed to get aoseg info for %: %', table_name, SQLERRM;
    END;
  END LOOP;
  RETURN;
END;
$$
LANGUAGE plpgsql;

GRANT EXECUTE ON FUNCTION __get_ao_segno_list() TO public;

--------------------------------------------------------------------------------
-- @function:
--        __get_aoco_segno_list
--
-- @in:
--
-- @out:
--        oid - relation oid
--        int - segment number
--        eof - eof of the segment file
--
-- @doc:
--        UDF to retrieve AOCO segment file numbers for each ao_column table
--
--------------------------------------------------------------------------------

CREATE OR REPLACE FUNCTION __get_aoco_segno_list()
RETURNS TABLE (relid oid, segno int, eof bigint) AS
$$
DECLARE
  table_name text;
  rec record;
  cur refcursor;
  row record;
BEGIN
  -- iterate over the aocoseg relations
  FOR rec IN SELECT tc.oid tableoid, tc.relname, ns.nspname
             FROM pg_appendonly a
             JOIN pg_class tc ON a.relid = tc.oid
             JOIN pg_namespace ns ON tc.relnamespace = ns.oid
             WHERE tc.relstorage = 'c'
  LOOP
    table_name := rec.relname;
    -- Fetch and return each extended segno corresponding to attnum and segno in the aocoseg table
    BEGIN
      OPEN cur FOR EXECUTE format('SELECT physical_segno as segno, eof '
                                  'FROM gp_toolkit.__gp_aocsseg(''%I.%I'') ',
                                   rec.nspname, rec.relname);
      SELECT rec.tableoid INTO relid;
      LOOP
        FETCH cur INTO row;
        EXIT WHEN NOT FOUND;
        segno := row.segno;
        eof := row.eof;
        IF segno <> 0 THEN -- there's no '.0' file, it means the file w/o extension
          RETURN NEXT;
        END IF;
      END LOOP;
      CLOSE cur;
    EXCEPTION
      -- If failed to open the aocoseg table (e.g. the table itself is missing), continue
      WHEN OTHERS THEN
      RAISE WARNING 'Failed to get aocsseg info for %: %', table_name, SQLERRM;
    END;
  END LOOP;
  RETURN;
END;
$$
LANGUAGE plpgsql;

GRANT EXECUTE ON FUNCTION __get_aoco_segno_list() TO public;

--------------------------------------------------------------------------------
-- @view:
--        __get_exist_files
--
-- @doc:
--        Retrieve a list of all existing data files in the default
--        and user tablespaces.
--
--------------------------------------------------------------------------------
-- return the list of existing files in the database
CREATE OR REPLACE VIEW __get_exist_files AS
WITH Tablespaces AS (
-- 1. The default tablespace
    SELECT 0 AS tablespace, 'base/' || d.oid::text AS dirname
    FROM pg_database d
    WHERE d.datname = current_database()
    UNION
-- 2. The global tablespace
    SELECT 1664 AS tablespace, 'global/' AS dirname
    UNION
-- 3. The user-defined tablespaces
    SELECT ts.oid AS tablespace,
       'pg_tblspc/' || ts.oid::text || '/' || get_tablespace_version_directory_name() || '/' ||
         (SELECT d.oid::text FROM pg_database d WHERE d.datname = current_database()) AS dirname
    FROM pg_tablespace ts
    WHERE ts.oid > 1664
)
SELECT tablespace, files.filename, dirname || '/' || files.filename AS filepath
FROM Tablespaces, pg_ls_dir(dirname) AS files(filename);

GRANT SELECT ON __get_exist_files TO public;

--------------------------------------------------------------------------------
-- @view:
--        __get_expect_files
--
-- @doc:
--        Retrieve a list of expected data files in the database,
--        using the knowledge from catalogs. This does not include
--        any extended data files, nor does it include external,
--        foreign or virtual tables.
--
--------------------------------------------------------------------------------
CREATE OR REPLACE VIEW __get_expect_files AS
SELECT s.reltablespace AS tablespace, s.relname, s.relstorage,
       (CASE WHEN s.relfilenode != 0 THEN s.relfilenode ELSE pg_relation_filenode(s.oid) END)::text AS filename
FROM pg_class s
WHERE s.relstorage NOT IN ('x', 'v', 'f');

GRANT SELECT ON __get_expect_files TO public;

--------------------------------------------------------------------------------
-- @view:
--        __get_expect_files_ext
--
-- @doc:
--        Retrieve a list of expected data files in the database,
--        using the knowledge from catalogs. This includes all
--        the extended data files for AO/CO tables, nor does it
--        include external, foreign or virtual tables.
--        Also ignore AO segments w/ eof=0. They might be created just for
--        modcount whereas no data has ever been inserted to the seg.
--        Or, they could be created when a seg has only aborted rows.
--        In both cases, we can ignore these segs, because no matter
--        whether the data files exist or not, the rest of the system
--        can handle them gracefully.
--
--------------------------------------------------------------------------------
CREATE OR REPLACE VIEW __get_expect_files_ext AS
SELECT s.reltablespace AS tablespace, s.relname, s.relstorage,
       (CASE WHEN s.relfilenode != 0 THEN s.relfilenode ELSE pg_relation_filenode(s.oid) END)::text AS filename
FROM pg_class s 
WHERE s.relstorage NOT IN ('x', 'v', 'f')
UNION
-- AO extended files (other than segfile 0)
SELECT c.reltablespace AS tablespace, c.relname, c.relstorage,
       format(c.relfilenode::text || '.' || s.segno::text) AS filename
FROM __gp_aoseg_all() s
JOIN pg_class c ON s.aorel = c.oid
WHERE s.eof >0 AND s.segno != 0 AND c.relstorage NOT IN ('x', 'v', 'f')
UNION
-- CO extended files (other than segfile 0)
SELECT c.reltablespace AS tablespace, c.relname, c.relstorage,
       format(c.relfilenode::text || '.' || s.segno::text) AS filename
FROM __gp_aocsseg_all() s
JOIN pg_class c ON s.aocsrel = c.oid
WHERE s.eof > 0 AND s.segno != 0 AND c.relstorage NOT IN ('x', 'v', 'f');

GRANT SELECT ON __get_expect_files_ext TO public;

--------------------------------------------------------------------------------
-- @view:
--        __check_orphaned_files
--
-- @doc:
--        Check orphaned data files on default and user tablespaces.
--        A file is considered orphaned if its main relfilenode is not expected
--        to exist. For example, '12345.1' is an orphaned file if there is no
--        table has relfilenode=12345, but not otherwise.
--        Therefore, this view counts for file extension as well and we do not
--        need a "_ext" view like the missing file view.
--
--------------------------------------------------------------------------------
CREATE OR REPLACE VIEW __check_orphaned_files AS
SELECT f1.tablespace, f1.filename, f1.filepath, pg_catalog.gp_execution_segment() AS gp_segment_id
from __get_exist_files f1
LEFT JOIN __get_expect_files f2
ON f1.tablespace = f2.tablespace AND substring(f1.filename from '[0-9]+') = f2.filename
WHERE f2.tablespace IS NULL
  AND f1.filename SIMILAR TO '[0-9]+(\.)?(\_)?%';


GRANT SELECT ON __check_orphaned_files TO public;

--------------------------------------------------------------------------------
-- @function:
--        __gp_check_orphaned_files_func
--
-- @in:
--
-- @out:
--        gp_segment_id int - segment content ID
--        tablespace oid - tablespace OID
--        filename text - name of the orphaned file
--        filepath text - relative path of the orphaned file in data directory
--
-- @doc:
--        (Internal UDF, shouldn't be exposed)
--        UDF to retrieve orphaned files and their paths
--
--------------------------------------------------------------------------------

-- NOTE: this function does the same lock and checks as gp_move_orphaned_files(),
-- and it needs to be that way. 
CREATE OR REPLACE FUNCTION __gp_check_orphaned_files_func()
RETURNS TABLE (
    gp_segment_id int,
    tablespace oid,
    filename text,
    filepath text
)
LANGUAGE plpgsql AS $$
BEGIN
    BEGIN
        -- lock pg_class so that no one will be adding/altering relfilenodes
        LOCK TABLE pg_class IN SHARE MODE NOWAIT;

        -- make sure no other active/idle transaction is running
        IF EXISTS (
            SELECT 1
            FROM (SELECT * from pg_stat_activity UNION ALL SELECT * FROM gp_dist_random('pg_stat_activity'))q
            WHERE
            sess_id <> -1
            AND sess_id <> current_setting('gp_session_id')::int -- Exclude the current session
            AND state <> 'idle' -- Exclude idle session like GDD
        ) THEN
            RAISE EXCEPTION 'There is a client session running on one or more segment. Aborting...';
        END IF;

        -- force checkpoint to make sure we do not include files that are normally pending delete
        CHECKPOINT;

        RETURN QUERY 
        SELECT v.gp_segment_id, v.tablespace, v.filename, v.filepath
        FROM gp_dist_random('__check_orphaned_files') v
        UNION ALL
        SELECT -1 AS gp_segment_id, v.tablespace, v.filename, v.filepath
        FROM __check_orphaned_files v;
    EXCEPTION
        WHEN lock_not_available THEN
            RAISE EXCEPTION 'cannot obtain SHARE lock on pg_class';
        WHEN OTHERS THEN
            RAISE;
    END;

    RETURN;
END;
$$;

GRANT EXECUTE ON FUNCTION __gp_check_orphaned_files_func() TO public;

--------------------------------------------------------------------------------
-- @function:
--        gp_move_orphaned_files
--
-- @in:
--        target_location text - directory where we move the orphaned files to
--
-- @out:
--        gp_segment_id int - segment content ID
--        move_success bool - whether the move attempt succeeded
--        oldpath text - filepath (name included) of the orphaned file before moving
--        newpath text - filepath (name included) of the orphaned file after moving
--
-- @doc:
--        UDF to move orphaned files to a designated location
--
--------------------------------------------------------------------------------

-- NOTE: this function does the same lock and checks as __gp_check_orphaned_files_func(),
-- and it needs to be that way. 
CREATE FUNCTION gp_move_orphaned_files(target_location TEXT) RETURNS TABLE (
    gp_segment_id INT,
    move_success BOOL,
    oldpath TEXT,
    newpath TEXT
)
LANGUAGE plpgsql AS $$
BEGIN
    -- lock pg_class so that no one will be adding/altering relfilenodes
    LOCK TABLE pg_class IN SHARE MODE NOWAIT;

    -- make sure no other active/idle transaction is running
    IF EXISTS (
        SELECT 1
        FROM (SELECT * from pg_stat_activity UNION ALL SELECT * FROM gp_dist_random('pg_stat_activity'))q
        WHERE
        sess_id <> -1
        AND sess_id <> current_setting('gp_session_id')::int -- Exclude the current session
        AND state <> 'idle' -- Exclude idle session like GDD
    ) THEN
        RAISE EXCEPTION 'There is a client session running on one or more segment. Aborting...';
    END IF;

    -- force checkpoint to make sure we do not include files that are normally pending delete
    CHECKPOINT;

    RETURN QUERY
    SELECT
        q.gp_segment_id,
        q.move_success,
        q.oldpath,
        q.newpath
    FROM (
        SELECT s1.gp_segment_id, s1.oldpath, s1.newpath, pg_file_rename(s1.oldpath, s1.newpath, NULL) AS move_success
        FROM
        (
            SELECT
                o.gp_segment_id,
                s.setting || '/' || o.filepath as oldpath,
                target_location || '/seg' || o.gp_segment_id::text || '_' || REPLACE(o.filepath, '/', '_') as newpath
            FROM __check_orphaned_files o, pg_settings s
            WHERE s.name = 'data_directory'
        ) s1
        UNION ALL
        -- Segments
        SELECT s2.gp_segment_id, s2.oldpath, s2.newpath, pg_file_rename(s2.oldpath, s2.newpath, NULL) AS move_success
        FROM
        (
            SELECT
                o.gp_segment_id,
                s.setting || '/' || o.filepath as oldpath,
                target_location || '/seg' || o.gp_segment_id::text || '_' || REPLACE(o.filepath, '/', '_') as newpath
            FROM gp_dist_random('__check_orphaned_files') o
            JOIN (SELECT gp_execution_segment() as gp_segment_id, * FROM gp_dist_random('pg_settings')) s on o.gp_segment_id = s.gp_segment_id
            WHERE s.name = 'data_directory'
        ) s2
    ) q
    ORDER BY q.gp_segment_id, q.oldpath;
EXCEPTION
    WHEN lock_not_available THEN
        RAISE EXCEPTION 'cannot obtain SHARE lock on pg_class';
    WHEN OTHERS THEN
        RAISE;
END;
$$;

--------------------------------------------------------------------------------
-- @view:
--        __check_missing_files
--
-- @doc:
--        Check missing data files on default and user tablespaces,
--        not including extended files.
--
--------------------------------------------------------------------------------
CREATE OR REPLACE VIEW __check_missing_files AS
SELECT f1.tablespace, f1.relname, f1.filename
from __get_expect_files f1
LEFT JOIN __get_exist_files f2
ON f1.tablespace = f2.tablespace AND f1.filename = f2.filename
WHERE f2.tablespace IS NULL
  AND f1.filename SIMILAR TO '[0-9]+';

GRANT SELECT ON __check_missing_files TO public;

--------------------------------------------------------------------------------
-- @view:
--        __check_missing_files_ext
--
-- @doc:
--        Check missing data files on default and user tablespaces,
--        including extended files.
--
--------------------------------------------------------------------------------
CREATE OR REPLACE VIEW __check_missing_files_ext AS
SELECT f1.tablespace, f1.relname, f1.filename
FROM __get_expect_files_ext f1
LEFT JOIN __get_exist_files f2
ON f1.tablespace = f2.tablespace AND f1.filename = f2.filename
WHERE f2.tablespace IS NULL
  AND f1.filename SIMILAR TO '[0-9]+(\.[0-9]+)?';

GRANT SELECT ON __check_missing_files_ext TO public;

--------------------------------------------------------------------------------
-- @view:
--        gp_check_orphaned_files
--
-- @doc:
--        User-facing view of __check_orphaned_files. 
--        Gather results from coordinator and all segments.
--
--------------------------------------------------------------------------------
CREATE OR REPLACE VIEW gp_check_orphaned_files AS 
SELECT * FROM __gp_check_orphaned_files_func();

GRANT SELECT ON gp_check_orphaned_files TO public;

--------------------------------------------------------------------------------
-- @view:
--        gp_check_missing_files
--
-- @doc:
--        User-facing view of __check_missing_files. 
--        Gather results from coordinator and all segments.
--
--------------------------------------------------------------------------------
CREATE OR REPLACE VIEW gp_check_missing_files AS 
SELECT pg_catalog.gp_execution_segment() AS gp_segment_id, *
FROM gp_dist_random('__check_missing_files')
UNION ALL 
SELECT -1 AS gp_segment_id, *
FROM __check_missing_files;

GRANT SELECT ON gp_check_missing_files TO public;

--------------------------------------------------------------------------------
-- @view:
--        gp_check_missing_files_ext
--
-- @doc:
--        User-facing view of __check_missing_files_ext.
--        Gather results from coordinator and all segments.
--
--------------------------------------------------------------------------------
CREATE OR REPLACE VIEW gp_check_missing_files_ext AS 
SELECT pg_catalog.gp_execution_segment() AS gp_segment_id, *
FROM gp_dist_random('__check_missing_files_ext')
UNION ALL 
SELECT -1 AS gp_segment_id, *
FROM __check_missing_files; -- not checking ext on coordinator

GRANT SELECT ON gp_check_missing_files_ext TO public;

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

GRANT SELECT ON gp_orphaned_backends TO public;

--
-- __gp_aoseg_all()
--
-- Function to collect aoseg information for ALL ao tables.
-- This is faster than running the existing __gp_aoseg() for each table individually.
--
CREATE OR REPLACE FUNCTION __gp_aoseg_all()
RETURNS TABLE (aorel oid,
	segment_id integer,
    segno integer, eof bigint,
    tupcount bigint,
    varblockcount bigint,
    eof_uncompressed bigint,
    modcount bigint,
    formatversion smallint,
    state smallint)
AS '$libdir/gp_ao_co_diagnostics', 'gp_aoseg_wrapper'
LANGUAGE C STRICT;
GRANT EXECUTE ON FUNCTION __gp_aoseg_all() TO public;

--
-- __gp_aocsseg_all()
--
-- Function to collect aocsseg information for ALL co tables.
-- This is faster than running the existing __gp_aocsseg() for each table individually.
--
CREATE OR REPLACE FUNCTION __gp_aocsseg_all()
RETURNS TABLE(aocsrel oid,
	segment_id integer,
    segno integer,
    column_num smallint,
    physical_segno integer,
    tupcount bigint,
    eof bigint,
    eof_uncompressed bigint,
    modcount bigint,
    formatversion smallint,
    state smallint)
AS '$libdir/gp_ao_co_diagnostics', 'gp_aocsseg_wrapper'
LANGUAGE C STRICT;
GRANT EXECUTE ON FUNCTION __gp_aocsseg_all() TO public;

--
-- __gp_seg_all_summary()
--
-- Function to collect both AO and CO tables' segfile information with one
-- pg_class scan. Different than __gp_aoseg_all() and __gp_aocsseg_all(), 
-- here we summarize all segs for each table (if AO) or each column (for CO) 
-- and just print the summary numbers.
--
-- Note: we take summations of all segfiles for tupcount, varblockcount, eof, 
-- eof_uncompressed and modcount. We assume formatversion is the same for all segfiles.
--
-- In addition, this function EXECUTE ON ALL SEGMENTS for convenience.
--
CREATE OR REPLACE FUNCTION __gp_seg_all_summary()
RETURNS TABLE(rel oid,
	segment_id integer,
    column_num smallint,
    tupcount bigint,
    varblockcount bigint,
    eof bigint,
    eof_uncompressed bigint,
    modcount bigint,
    formatversion smallint)
AS 'gp_check_functions.so', 'gp_seg_all_summary'
LANGUAGE C STRICT EXECUTE ON ALL SEGMENTS;
GRANT EXECUTE ON FUNCTION __gp_seg_all_summary() TO public;

--
-- __get_expect_files_ext
--
-- View to get list of expected relation files.
-- Compared to the previous version, this takes advantage of the new __gp_aoseg_all()
-- and __gp_aocsseg_all() functions which speed up the query.
--
CREATE OR REPLACE VIEW __get_expect_files_ext AS
SELECT s.reltablespace AS tablespace, s.relname, s.relstorage,
       (CASE WHEN s.relfilenode != 0 THEN s.relfilenode ELSE pg_relation_filenode(s.oid) END)::text AS filename
FROM pg_class s 
WHERE s.relstorage NOT IN ('x', 'v', 'f')
UNION
-- AO extended files (other than segfile 0)
SELECT c.reltablespace AS tablespace, c.relname, c.relstorage,
       format(c.relfilenode::text || '.' || s.segno::text) AS filename
FROM __gp_aoseg_all() s
JOIN pg_class c ON s.aorel = c.oid
WHERE s.eof >0 AND s.segno != 0 AND c.relstorage NOT IN ('x', 'v', 'f')
UNION
-- CO extended files (other than segfile 0)
SELECT c.reltablespace AS tablespace, c.relname, c.relstorage,
       format(c.relfilenode::text || '.' || s.segno::text) AS filename
FROM __gp_aocsseg_all() s
JOIN pg_class c ON s.aocsrel = c.oid
WHERE s.eof > 0 AND s.segno != 0 AND c.relstorage NOT IN ('x', 'v', 'f');

--------------------------------------------------------------------------------
-- @view:
--        gp_bloat_expected_pages_appendoptimized
--
-- @doc:
--        View to get expected pages of each AO/CO table.
--        Similar to gp_toolkit.gp_bloat_expected_pages, but this one specifically
--        supports AO/CO tables.
--
--        To estimate for AO tables: similar to heap tables, multiply reltuples with
--        (data width + tuple header). Only difference is the tuple header length: 4
--        fixed bytes (PRIVATE_mt_len) + 2 null bitmap bytes.
--
--        To estimate for CO tables: the data portion is the same. But for the header
--        portion, there's no tuple header so we estimate the datumstreamblock header
--        length, which is 16 bytes (DatumStreamBlock_Orig/DatumStreamBlock_Dense) +
--        nullbitmap size (which is one-bit-per-tuple).
--        Note that, we assume all varblocks are full.
--
--        In addition, both AO/CO tables take file-level compression into consideration.
--
--        Note that, this view is not placed under gp_toolkit schema like 
--        gp_toolkit.gp_bloat_expected_pages, because it would be confusing for
--        customer to have different gp_check_functions objects belong to
--        different schemas.
--------------------------------------------------------------------------------
CREATE OR REPLACE VIEW gp_bloat_expected_pages_appendoptimized AS
SELECT btdrelid,
       btdrelpages,
       GREATEST(btdexppages, numsegments) AS btdexppages
FROM
  (SELECT oid AS btdrelid,
          pgc.relpages AS btdrelpages,
          CASE
              -- AO: expected pages
              --      = total_data_size / block_size_adjusted_for_compression
              --      = (reltuples * (tuple_header + nullbitmap + tuple_width)) / page_size_decompressed
              --      = (reltuples * ((4 + 2) + tuple_width)) / page_size_decompressed 
              WHEN pgc.relstorage = 'a' THEN CEIL((pgc.reltuples * (6 + tuple_width))::numeric / page_size_decompressed)
              -- CO: expected pages
              --      = (sum_headers + sum_nullbitmaps + sum_tuple_widths)
              --              / block_size_adjusted_for_compression
              --      = (num_varblocks * header_width + reltuples * relnatts / 8 +
              --              reltuples * tuple_width) / page_size_decompressed
              --      = (reltuples / ao_block_size * 16 + reltuples * relnatts / 8 +
              --              reltuples * tuple_width) / page_size_decompressed
              WHEN pgc.relstorage = 'c' THEN
              CEIL
                (
                  (
                    -- header, we're assuming the AO/CO table-level block_size is 32768
                    (pgc.reltuples * tuple_width)::numeric / 32768 * 16
                    -- nullbitmap
                    + pgc.reltuples * pgc.relnatts / 8
                    -- data
                    + (pgc.reltuples * tuple_width)::numeric
                  ) / page_size_decompressed
                )
          END AS btdexppages,

     (SELECT numsegments
      FROM gp_toolkit.__gp_number_of_segments) AS numsegments
   FROM
     (SELECT pgc.oid,
             pgc.relstorage,
             pgc.relnatts,
             pgc.reltuples,
             pgc.relpages,
             -- we safely assume that the GUC 'block_size' = 32768
             32768 * ao_compress_ratio AS page_size_decompressed
      FROM pg_class pgc
      LEFT JOIN
        (SELECT rel,
                CASE WHEN SUM(eof) > 0 THEN SUM(eof_uncompressed)/SUM(eof) ELSE 1 END AS ao_compress_ratio
         FROM __gp_seg_all_summary()
         GROUP BY rel) ao ON pgc.oid = ao.rel
      WHERE pgc.relstorage in ('a', 'c') AND pgc.relkind NOT IN ('p')-- partitioned tables have no data
) AS pgc
   LEFT OUTER JOIN
     (SELECT starelid,
             SUM(stawidth * (1.0 - stanullfrac)) AS tuple_width
      FROM pg_statistic pgs
      GROUP BY 1) AS btwcols ON pgc.oid = btwcols.starelid
   WHERE starelid IS NOT NULL) AS subq;

GRANT SELECT ON gp_bloat_expected_pages_appendoptimized TO public;

--------------------------------------------------------------------------------
-- @function:
--        gp_bloat_diag_appendoptimized
--
-- @in:
--        btdrelpages int - actual number of pages according to statistics
--        btexppages numeric - expected number of pages
--
-- @out:
--        bltidx int - bloat indicator
--        bltdiag text - textual version of bloat indicator
--
-- @doc:
--        Function to get bloat diagnosis text based on the diagnosis index.
--        Compared to gp_toolkit.gp_bloat_diag, we do not take whether a table
--        is AO/CO as an argument, since both are supported in bloat diag now.
--------------------------------------------------------------------------------
CREATE OR REPLACE FUNCTION gp_bloat_diag_appendoptimized(btdrelpages int, btdexppages numeric, OUT bltidx int, OUT bltdiag text) AS $$
    select
        bloatidx,
        case
            when bloatidx = 0
                then 'no bloat detected'::text
            when bloatidx = 1
                then 'moderate amount of bloat suspected'::text
            when bloatidx = 2
                then 'significant amount of bloat suspected'::text
            when bloatidx = -1
                then 'diagnosis inconclusive or no bloat suspected'::text
        end as bloatdiag
    from
    (
        select
            case
                when $1 < 10 and $2 = 0 then -1
                when $2 = 0 then 2
                when $1 < $2 then 0
                when ($1/$2)::numeric > 10 then 2
                when ($1/$2)::numeric > 3 then 1
                else -1
            end as bloatidx
    ) as bloatmapping
$$ LANGUAGE SQL READS SQL DATA;

GRANT EXECUTE ON FUNCTION gp_bloat_diag_appendoptimized(int, numeric, OUT int, OUT text) TO public;

--------------------------------------------------------------------------------
-- @function:
--        gp_bloat_diag_appendoptimized
--
-- @doc:
--        View to get bloated tables currently diagnosed.
--        Comprared to gp_toolkit.gp_bloat_diag, this supports AO/CO tables too.
--
--------------------------------------------------------------------------------
CREATE OR REPLACE VIEW gp_bloat_diag_appendoptimized AS
SELECT btdrelid AS bdirelid,
       fnnspname AS bdinspname,
       fnrelname AS bdirelname,
       btdrelpages AS bdirelpages,
       btdexppages AS bdiexppages,
       bltdiag(bd) AS bdidiag
FROM
  (SELECT fn.*,
          beg.*,
          gp_bloat_diag_appendoptimized(btdrelpages::int, btdexppages::numeric) AS bd
   FROM gp_bloat_expected_pages_appendoptimized beg,
        pg_catalog.pg_class pgc,
        gp_toolkit.__gp_fullname fn
   WHERE beg.btdrelid = pgc.oid
     AND pgc.oid = fn.fnoid) AS bloatsummary
WHERE bltidx(bd) > 0;

GRANT SELECT ON gp_bloat_diag_appendoptimized TO public;

--------------------------------------------------------------------------------
-- @view:
--        gp_bloat_estimates
--
-- @doc:
--        Detailed report about bloat in terms of unused space in a heap table.
--
--        Like gp_bloat_diag, bloat in terms of unused space is reported as an
--        estimate - both the actual number of pages (based on relpages) and the
--        expected number of pages (based on forecasting size by multiplying
--        the average width of the relation with reltuples), are estimates.
--
--        Unlike gp_bloat_diag, this view doesn't opine about whether a table is
--        bloated "enough" to be reported. Whether the bloat is significant or
--        not is left for the user to decide.
--
--------------------------------------------------------------------------------
CREATE VIEW gp_bloat_estimates
AS
SELECT
    n.nspname AS schemaname,
    c.relname AS tablename,
    c.reloptions AS reloptions,
    ep.btdrelpages AS approx_actual_pages,
    ep.btdexppages AS expected_pages,
    CASE WHEN
        ep.btdrelpages > ep.btdexppages
        THEN (ep.btdrelpages - ep.btdexppages) * current_setting('block_size')::numeric
        ELSE 0
        END AS estimated_unused_space
FROM
    pg_class c
    LEFT JOIN pg_namespace n ON c.relnamespace = n.oid
    JOIN pg_stat_all_tables a ON c.oid = a.relid
    JOIN gp_toolkit.gp_bloat_expected_pages ep ON ep.btdrelid = c.oid;

GRANT SELECT ON TABLE gp_bloat_estimates TO public;

--------------------------------------------------------------------------------
-- @view:
--        gp_toolkit.gp_bloat_estimates_appendoptimized
--
-- @doc:
--        Detailed report about bloat in AO and CO tables. Both types of bloat are
--        accounted for: bloat in terms of dead tuples vs live tuples, and bloat
--        in terms of unused space.
--
--        Similar to gp_toolkit.gp_bloat_estimates, but just works for AO/CO tables
--        instead of heap tables. The implementation is almost identical except that
--        it is calling gp_bloat_expected_pages_appendoptimized_appendoptimized
--        instead of gp_bloat_expected_pages.
--
--        Compared to gp_bloat_diag_appendoptimized:
--
--        Like gp_bloat_diag_appendoptimized, bloat in terms of unused space is reported as
--        an estimate - both the actual number of pages (based on relpages) and the
--        expected number of pages (based on forecasting size by multiplying
--        the average width of the relation with reltuples), are estimates.
--
--        Unlike gp_bloat_diag_appendoptimized, this view doesn't opine about whether a table
--        is bloated "enough" to be reported. Whether the bloat is significant or
--        not is left for the user to decide.
--
--------------------------------------------------------------------------------
CREATE VIEW gp_bloat_estimates_appendoptimized
AS
SELECT
    n.nspname AS schemaname,
    c.relname AS tablename,
    c.reloptions AS reloptions,
    ep.btdrelpages AS approx_actual_pages,
    ep.btdexppages AS expected_pages,
    CASE WHEN
        ep.btdrelpages > ep.btdexppages
        THEN (ep.btdrelpages - ep.btdexppages) * current_setting('block_size')::numeric
        ELSE 0
        END AS estimated_unused_space
FROM
    pg_class c
    LEFT JOIN pg_namespace n ON c.relnamespace = n.oid
    JOIN pg_stat_all_tables a ON c.oid = a.relid
    JOIN gp_bloat_expected_pages_appendoptimized ep ON ep.btdrelid = c.oid;

GRANT SELECT ON TABLE gp_bloat_estimates_appendoptimized TO public;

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
