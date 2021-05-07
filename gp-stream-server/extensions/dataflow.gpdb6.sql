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
CREATE TYPE gp_jsonb;

CREATE OR REPLACE FUNCTION gp_jsonb_in(cstring) RETURNS gp_jsonb
AS '$libdir/gpfmt_gpss.so', 'gp_jsonb_in'
LANGUAGE C STABLE STRICT;

CREATE OR REPLACE FUNCTION gp_jsonb_out(gp_jsonb) RETURNS cstring
AS '$libdir/gpfmt_gpss.so', 'gp_jsonb_out'
LANGUAGE C STABLE STRICT;

CREATE OR REPLACE FUNCTION gp_jsonb_recv(internal) RETURNS gp_jsonb
AS '$libdir/gpfmt_gpss.so', 'gp_jsonb_recv'
LANGUAGE C STABLE STRICT;

CREATE OR REPLACE FUNCTION gp_jsonb_send(gp_jsonb) RETURNS bytea
AS '$libdir/gpfmt_gpss.so', 'gp_jsonb_send'
LANGUAGE C STABLE STRICT;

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
