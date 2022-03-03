------------------------------------------------------------------
-- Setup Formatters
------------------------------------------------------------------

CREATE OR REPLACE FUNCTION text_in() RETURNS record
AS '$libdir/gpfmt_gpss.so', 'text_import'
LANGUAGE C STABLE;

CREATE OR REPLACE FUNCTION dataflow_version() RETURNS text
AS '$libdir/gpss.so', 'gpfmt_version'
LANGUAGE C STABLE;

------------------------------------------------------------------
-- Setup S3Protocol
------------------------------------------------------------------

CREATE OR REPLACE FUNCTION read_from_s3() RETURNS integer AS
	'$libdir/gpcloud.so', 's3_import' LANGUAGE C STABLE;
CREATE OR REPLACE FUNCTION write_to_s3() RETURNS integer AS
	'$libdir/gpcloud.so', 's3_export' LANGUAGE C STABLE;

CREATE PROTOCOL s3 (
	readfunc = read_from_s3,
	writefunc = write_to_s3
);
