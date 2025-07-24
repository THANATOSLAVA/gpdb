-- complain if script is sourced in psql, rather than via ALTER EXTENSION
\echo Use "ALTER EXTENSION gp_check_functions UPDATE TO '1.6'" to load this file. \quit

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