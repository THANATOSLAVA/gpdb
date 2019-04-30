------------------------------------------------------------------
-- Setup Formatters
------------------------------------------------------------------

CREATE OR REPLACE FUNCTION avro_in() RETURNS record
AS '$libdir/gpfmt_avro.so', 'avro_import'
LANGUAGE C STABLE;

CREATE OR REPLACE FUNCTION confluent_avro_in() RETURNS record
AS '$libdir/gpfmt_confluent_avro.so','confluent_avro_import'
LANGUAGE C STABLE;