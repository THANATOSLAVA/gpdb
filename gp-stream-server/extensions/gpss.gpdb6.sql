------------------------------------------------------------------
-- Setup Formatters
------------------------------------------------------------------

CREATE OR REPLACE FUNCTION delimited_in() RETURNS record
AS '$libdir/gpfmt_gpss.so', 'delimited_import'
LANGUAGE C STABLE;

CREATE OR REPLACE FUNCTION text_in() RETURNS record
AS '$libdir/gpfmt_gpss.so', 'text_import'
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

CREATE OR REPLACE FUNCTION multi_container_in() RETURNS record
AS '$libdir/gpfmt_gpss.so','multi_container_import'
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

-- Creates UDF 'gp_read_persistent_error_log' for gpdb5 & gpdb6 if they support persistent
-- error log. It does nothing for gpdb7 since the UDF has been created by default on gpdb7.
DO $$
    DECLARE
    -- Get the GP version string like 6.13.0 and split it into arrays by separator '.'.
    ver integer[] := (
        SELECT REGEXP_SPLIT_TO_ARRAY(
            (SELECT REGEXP_MATCHES(
                    (SELECT VERSION()),
                    'Greenplum Database (\d+\.\d+\.\d+)'))[1],
            E'\\.')
    );
    major_ver integer := ver[1];
    minor_ver integer := ver[2];
    -- Query the function existence.
    func_exists boolean := (
        SELECT EXISTS(
            SELECT * FROM pg_proc WHERE proname='gp_read_persistent_error_log'));
BEGIN
    IF func_exists THEN
        RAISE NOTICE '''gp_read_persistent_error_log'' exists. Skip function creation';
        RETURN;
    END IF;
    -- The create statements are different for gpdb5 & gpdb6.
    IF major_ver = 6 AND minor_ver >= 6 THEN
        SET search_path = public;
        CREATE OR REPLACE FUNCTION gp_read_persistent_error_log(
            exttable text,
            OUT cmdtime timestamptz,
            OUT relname text,
            OUT filename text,
            OUT linenum int4,
            OUT bytenum int4,
            OUT errmsg text,
            OUT rawdata text,
            OUT rawbytes bytea
        )
        RETURNS SETOF record
        AS '$libdir/gpexterrorhandle', 'gp_read_persistent_error_log'
        LANGUAGE C STRICT VOLATILE EXECUTE ON ALL SEGMENTS;
    END IF;
END$$;
------------------------------------------------------------------
-- Setup Types
------------------------------------------------------------------
CREATE TYPE gp_jsonb;

CREATE OR REPLACE FUNCTION gp_jsonb_in(cstring) RETURNS gp_jsonb
AS '$libdir/gpfmt_gpss.so', 'gp_jsonb_in'
LANGUAGE C STABLE;

CREATE OR REPLACE FUNCTION gp_jsonb_out(gp_jsonb) RETURNS cstring
AS '$libdir/gpfmt_gpss.so', 'gp_jsonb_out'
LANGUAGE C STABLE;

CREATE OR REPLACE FUNCTION gp_jsonb_recv(internal) RETURNS gp_jsonb
AS '$libdir/gpfmt_gpss.so', 'gp_jsonb_recv'
LANGUAGE C STABLE;

CREATE OR REPLACE FUNCTION gp_jsonb_send(gp_jsonb) RETURNS bytea
AS '$libdir/gpfmt_gpss.so', 'gp_jsonb_send'
LANGUAGE C STABLE;

CREATE TYPE gp_jsonb (
    INPUT = gp_jsonb_in,
    OUTPUT = gp_jsonb_out,
    SEND = gp_jsonb_send,
    RECEIVE = gp_jsonb_recv
);


CREATE CAST (gp_jsonb AS jsonb) WITHOUT FUNCTION AS IMPLICIT;
CREATE CAST (jsonb AS gp_jsonb) WITHOUT FUNCTION;
CREATE CAST (gp_jsonb AS json) WITH INOUT AS ASSIGNMENT;
CREATE CAST (json AS gp_jsonb) WITH INOUT;
