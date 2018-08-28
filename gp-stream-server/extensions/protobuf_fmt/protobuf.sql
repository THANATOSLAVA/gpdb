------------------------------------------------------------------
-- fixedwidth Formatters
------------------------------------------------------------------

CREATE OR REPLACE FUNCTION protobuf_in() RETURNS record
AS '$libdir/gpfmt_protobuf.so', 'formatter_import'
LANGUAGE C STABLE;

CREATE OR REPLACE FUNCTION protobuf_out(record) RETURNS bytea
AS '$libdir/gpfmt_protobuf.so', 'formatter_export'
LANGUAGE C STABLE;
