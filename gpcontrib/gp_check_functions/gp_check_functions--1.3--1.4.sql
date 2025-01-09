-- complain if script is sourced in psql, rather than via ALTER EXTENSION
\echo Use "ALTER EXTENSION gp_check_functions UPDATE TO '1.4'" to load this file. \quit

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
                SUM(eof_uncompressed)/SUM(eof) AS ao_compress_ratio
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
