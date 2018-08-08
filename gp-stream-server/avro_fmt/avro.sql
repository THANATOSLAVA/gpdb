------------------------------------------------------------------
-- fixedwidth Formatters
------------------------------------------------------------------

CREATE OR REPLACE FUNCTION avro_in() RETURNS record
AS '$libdir/gpfmt_avro.so', 'avro_import'
LANGUAGE C STABLE;
