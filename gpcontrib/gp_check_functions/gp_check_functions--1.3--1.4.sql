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

