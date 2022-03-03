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
-- Setup Types
------------------------------------------------------------------
CREATE TYPE gp_json;

CREATE OR REPLACE FUNCTION gp_json_in(cstring) RETURNS gp_json
AS '$libdir/gpfmt_gpss.so', 'gp_json_in'
LANGUAGE C STABLE STRICT;

CREATE OR REPLACE FUNCTION gp_json_out(gp_json) RETURNS cstring
AS '$libdir/gpfmt_gpss.so', 'gp_json_out'
LANGUAGE C STABLE STRICT;

CREATE OR REPLACE FUNCTION gp_json_recv(internal) RETURNS gp_json
AS '$libdir/gpfmt_gpss.so', 'gp_json_recv'
LANGUAGE C STABLE STRICT;

CREATE OR REPLACE FUNCTION gp_json_send(gp_json) RETURNS bytea
AS '$libdir/gpfmt_gpss.so', 'gp_json_send'
LANGUAGE C STABLE STRICT;

CREATE TYPE gp_json (
    INPUT = gp_json_in,
    OUTPUT = gp_json_out,
    SEND = gp_json_send,
    RECEIVE = gp_json_recv
);

CREATE OR REPLACE FUNCTION json_to_gp_json(json) RETURNS gp_json
AS '$libdir/gpfmt_gpss.so', 'json_to_gp_json'
LANGUAGE C STABLE STRICT;

CREATE CAST (gp_json AS json) WITHOUT FUNCTION AS IMPLICIT;
-- as gp_json_in is more strict than json_in, so we use "WITH FUNCTION" here
CREATE CAST (json AS gp_json) WITH FUNCTION json_to_gp_json(json);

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
