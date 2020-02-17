------------------------------------------------------------------
-- Setup Formatters
------------------------------------------------------------------

CREATE OR REPLACE FUNCTION delimited_in() RETURNS record
AS '$libdir/gpfmt_gpss.so', 'delimited_import'
LANGUAGE C STABLE;

CREATE OR REPLACE FUNCTION json_in() RETURNS record
AS '$libdir/gpfmt_gpss.so', 'json_import'
LANGUAGE C STABLE;

CREATE OR REPLACE FUNCTION avro_in() RETURNS record
AS '$libdir/gpfmt_gpss.so', 'avro_import'
LANGUAGE C STABLE;

CREATE OR REPLACE FUNCTION confluent_avro_in() RETURNS record
AS '$libdir/gpfmt_gpss.so','confluent_avro_import'
LANGUAGE C STABLE;

CREATE OR REPLACE FUNCTION kafka_in() RETURNS record
AS '$libdir/gpfmt_gpss.so','kafka_import'
LANGUAGE C STABLE;

CREATE OR REPLACE FUNCTION protobuf_in() RETURNS record
AS '$libdir/gpfmt_protobuf.so', 'formatter_import'
LANGUAGE C STABLE;

CREATE OR REPLACE FUNCTION protobuf_out(record) RETURNS bytea
AS '$libdir/gpfmt_protobuf.so', 'formatter_export'
LANGUAGE C STABLE;

CREATE OR REPLACE FUNCTION binary_in() RETURNS record
AS '$libdir/gpfmt_gpss.so', 'binary_import'
LANGUAGE C STABLE;

CREATE OR REPLACE FUNCTION gpfmt_version() RETURNS text
AS '$libdir/gpss.so', 'gpfmt_version'
LANGUAGE C STABLE;
