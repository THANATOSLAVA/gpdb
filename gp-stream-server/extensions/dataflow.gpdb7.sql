------------------------------------------------------------------
-- Setup Formatters
------------------------------------------------------------------

CREATE OR REPLACE FUNCTION text_in() RETURNS record
AS '$libdir/gpfmt_gpss.so', 'text_import'
LANGUAGE C STABLE;

CREATE OR REPLACE FUNCTION dataflow_version() RETURNS text
AS '$libdir/gpss.so', 'gpfmt_version'
LANGUAGE C STABLE;

