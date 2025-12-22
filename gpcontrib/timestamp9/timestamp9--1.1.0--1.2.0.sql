DROP OPERATOR CLASS hash_timestamp9_ops USING hash;

CREATE OPERATOR CLASS hash_timestamp9_ops
DEFAULT FOR TYPE timestamp9 USING hash FAMILY integer_ops AS
	OPERATOR 1 =,
	FUNCTION 1 hash_timestamp9(timestamp9);

DROP CAST (bigint AS timestamp9);

CREATE OR REPLACE FUNCTION bigint_to_timestamp9(bigint) RETURNS timestamp9 AS
'$libdir/timestamp9'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;

CREATE CAST (bigint AS timestamp9)
WITH FUNCTION  bigint_to_timestamp9(bigint) AS IMPLICIT;
-- For Greenplum specific upgrading sql scripts should go here to ease our pain of merging
-- upstream codes.

-- timestamp9_ltz is just an alias of timestamp9 data type.
CREATE DOMAIN timestamp9_ltz AS timestamp9;

-- Definition for timestamp9_ntz.
CREATE OR REPLACE FUNCTION timestamp9_ntz_in(cstring) RETURNS timestamp9_ntz AS
'$libdir/timestamp9'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;
CREATE OR REPLACE FUNCTION timestamp9_ntz_out(timestamp9_ntz) RETURNS cstring AS
'$libdir/timestamp9'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;
CREATE OR REPLACE FUNCTION timestamp9_ntz_recv(internal) RETURNS timestamp9_ntz AS
'$libdir/timestamp9'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;
CREATE OR REPLACE FUNCTION timestamp9_ntz_send(timestamp9_ntz) RETURNS bytea AS
'$libdir/timestamp9'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;

CREATE TYPE timestamp9_ntz (
       INPUT = timestamp9_ntz_in,
       OUTPUT = timestamp9_ntz_out,
       RECEIVE = timestamp9_ntz_recv,
       SEND = timestamp9_ntz_send,
       INTERNALLENGTH = 8,
       PASSEDBYVALUE,
       ALIGNMENT = double,
       STORAGE = plain
);

CREATE OR REPLACE FUNCTION timestamp9_ntz_to_timestamp9_ltz(timestamp9_ntz) RETURNS timestamp9 AS
'$libdir/timestamp9'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;

CREATE CAST (timestamp9_ntz AS timestamp9)
WITH FUNCTION timestamp9_ntz_to_timestamp9_ltz(timestamp9_ntz) AS ASSIGNMENT;

CREATE OR REPLACE FUNCTION timestamp9_ltz_to_timestamp9_ntz(timestamp9) RETURNS timestamp9_ntz AS
'$libdir/timestamp9'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;

CREATE CAST (timestamp9 AS timestamp9_ntz)
WITH FUNCTION timestamp9_ltz_to_timestamp9_ntz(timestamp9) AS ASSIGNMENT;

CREATE OR REPLACE FUNCTION timestamp9_ntz_to_timestamptz(timestamp9_ntz) RETURNS timestamptz AS
'$libdir/timestamp9'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;

CREATE CAST (timestamp9_ntz AS timestamptz)
WITH FUNCTION timestamp9_ntz_to_timestamptz(timestamp9_ntz) AS ASSIGNMENT;

CREATE OR REPLACE FUNCTION timestamptz_to_timestamp9_ntz(timestamptz) RETURNS timestamp9_ntz AS
'$libdir/timestamp9'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;

CREATE CAST (timestamptz AS timestamp9_ntz)
WITH FUNCTION timestamptz_to_timestamp9_ntz(timestamptz) AS IMPLICIT;

CREATE OR REPLACE FUNCTION timestamp9_ntz_to_timestamp(timestamp9_ntz) RETURNS timestamp AS
'$libdir/timestamp9'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;

CREATE CAST (timestamp9_ntz AS timestamp)
WITH FUNCTION timestamp9_ntz_to_timestamp(timestamp9_ntz) AS ASSIGNMENT;

CREATE OR REPLACE FUNCTION timestamp_to_timestamp9_ntz(timestamp) RETURNS timestamp9_ntz AS
'$libdir/timestamp9'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;

CREATE CAST (timestamp AS timestamp9_ntz)
WITH FUNCTION timestamp_to_timestamp9_ntz(timestamp) AS IMPLICIT;


CREATE OR REPLACE FUNCTION timestamp9_ntz_to_date(timestamp9_ntz) RETURNS date AS
'$libdir/timestamp9'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;

CREATE CAST (timestamp9_ntz AS date)
WITH FUNCTION timestamp9_ntz_to_date(timestamp9_ntz) AS ASSIGNMENT;

CREATE OR REPLACE FUNCTION date_to_timestamp9_ntz(date) RETURNS timestamp9_ntz AS
'$libdir/timestamp9'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;

CREATE CAST (date AS timestamp9_ntz)
WITH FUNCTION date_to_timestamp9_ntz(date) AS IMPLICIT;


CREATE CAST (timestamp9_ntz AS bigint)
WITHOUT FUNCTION AS ASSIGNMENT;

CREATE OR REPLACE FUNCTION bigint_to_timestamp9_ntz(bigint) RETURNS timestamp9_ntz AS
'$libdir/timestamp9'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;

CREATE CAST (bigint AS timestamp9_ntz)
WITH FUNCTION bigint_to_timestamp9_ntz(bigint) AS IMPLICIT;


CREATE OR REPLACE FUNCTION timestamp9_ntz_lt(timestamp9_ntz, timestamp9_ntz) RETURNS bool AS
'MODULE_PATHNAME'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;
CREATE OPERATOR < (
	LEFTARG = timestamp9_ntz,
	RIGHTARG = timestamp9_ntz,
	PROCEDURE = timestamp9_ntz_lt,
	COMMUTATOR = >,
	NEGATOR = >=,
	RESTRICT = scalarltsel,
	JOIN = scalarltjoinsel
);

CREATE OR REPLACE FUNCTION timestamp9_ntz_le(timestamp9_ntz, timestamp9_ntz) RETURNS bool AS
'MODULE_PATHNAME'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;
CREATE OPERATOR <= (
	LEFTARG = timestamp9_ntz,
	RIGHTARG = timestamp9_ntz,
	PROCEDURE = timestamp9_ntz_le,
	COMMUTATOR = >=,
	NEGATOR = >,
	RESTRICT = scalarltsel,
	JOIN = scalarltjoinsel
);

CREATE OR REPLACE FUNCTION timestamp9_ntz_gt(timestamp9_ntz, timestamp9_ntz) RETURNS bool AS
'MODULE_PATHNAME'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;
CREATE OPERATOR > (
	LEFTARG = timestamp9_ntz,
	RIGHTARG = timestamp9_ntz,
	PROCEDURE = timestamp9_ntz_gt,
	COMMUTATOR = <,
	NEGATOR = <=,
	RESTRICT = scalargtsel,
	JOIN = scalargtjoinsel
);

CREATE OR REPLACE FUNCTION timestamp9_ntz_ge(timestamp9_ntz, timestamp9_ntz) RETURNS bool AS
'MODULE_PATHNAME'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;
CREATE OPERATOR >= (
	LEFTARG = timestamp9_ntz,
	RIGHTARG = timestamp9_ntz,
	PROCEDURE = timestamp9_ntz_ge,
	COMMUTATOR = <=,
	NEGATOR = <,
	RESTRICT = scalargtsel,
	JOIN = scalargtjoinsel
);

CREATE OR REPLACE FUNCTION timestamp9_ntz_eq(timestamp9_ntz, timestamp9_ntz) RETURNS bool AS
'MODULE_PATHNAME'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;
CREATE OPERATOR = (
	LEFTARG = timestamp9_ntz,
	RIGHTARG = timestamp9_ntz,
	PROCEDURE = timestamp9_ntz_eq,
	COMMUTATOR = =,
	NEGATOR = <>,
	RESTRICT = eqsel,
	JOIN = eqjoinsel,
	HASHES,
	MERGES
);

CREATE OR REPLACE FUNCTION timestamp9_ntz_ne(timestamp9_ntz, timestamp9_ntz) RETURNS bool AS
'MODULE_PATHNAME'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;
CREATE OPERATOR <> (
	LEFTARG = timestamp9_ntz,
	RIGHTARG = timestamp9_ntz,
	PROCEDURE = timestamp9_ntz_ne,
	COMMUTATOR = <>,
	NEGATOR = =,
	RESTRICT = neqsel,
	JOIN = neqjoinsel,
	MERGES
);

CREATE OR REPLACE FUNCTION bt_timestamp9_ntz_cmp(timestamp9_ntz, timestamp9_ntz) RETURNS int AS
'MODULE_PATHNAME'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;

CREATE OPERATOR CLASS btree_timestamp9_ntz_ops
DEFAULT FOR TYPE timestamp9_ntz USING btree FAMILY integer_ops AS
	OPERATOR 1 <,
	OPERATOR 2 <=,
	OPERATOR 3 =,
	OPERATOR 4 >=,
	OPERATOR 5 >,
	FUNCTION 1 bt_timestamp9_ntz_cmp(timestamp9_ntz, timestamp9_ntz);

CREATE OR REPLACE FUNCTION hash_timestamp9_ntz(timestamp9_ntz) RETURNS integer AS
'hashint8'
LANGUAGE internal IMMUTABLE STRICT LEAKPROOF;

CREATE OPERATOR CLASS hash_timestamp9_ntz_ops
DEFAULT FOR TYPE timestamp9_ntz USING hash FAMILY integer_ops AS
	OPERATOR 1 =,
	FUNCTION 1 hash_timestamp9_ntz(timestamp9_ntz);

CREATE FUNCTION timestamp9_ntz_larger(timestamp9_ntz, timestamp9_ntz) RETURNS timestamp9_ntz AS
'$libdir/timestamp9'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;

CREATE AGGREGATE max(timestamp9_ntz) (
	SFUNC = timestamp9_ntz_larger,
	STYPE = timestamp9_ntz,
	SORTOP = >
);

CREATE FUNCTION timestamp9_ntz_smaller(timestamp9_ntz, timestamp9_ntz) RETURNS timestamp9_ntz AS
'$libdir/timestamp9'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;
CREATE AGGREGATE min(timestamp9_ntz) (
	SFUNC = timestamp9_ntz_smaller,
	STYPE = timestamp9_ntz,
	SORTOP = <
);

CREATE FUNCTION timestamp9_ntz_interval_pl(timestamp9_ntz, interval) RETURNS timestamp9_ntz AS
'$libdir/timestamp9'
	LANGUAGE c IMMUTABLE STRICT LEAKPROOF;
CREATE OPERATOR + (
	LEFTARG = timestamp9_ntz,
	RIGHTARG = interval,
	PROCEDURE = timestamp9_ntz_interval_pl,
	COMMUTATOR = +
	);

CREATE FUNCTION interval_timestamp9_ntz_pl(interval, timestamp9_ntz) RETURNS timestamp9_ntz AS
'$libdir/timestamp9'
	LANGUAGE c IMMUTABLE STRICT LEAKPROOF;
CREATE OPERATOR + (
	LEFTARG = interval,
	RIGHTARG = timestamp9_ntz,
	PROCEDURE = interval_timestamp9_ntz_pl,
	COMMUTATOR = +
	);

CREATE FUNCTION timestamp9_ntz_interval_mi(timestamp9_ntz, interval) RETURNS timestamp9_ntz AS
'$libdir/timestamp9'
	LANGUAGE c IMMUTABLE STRICT LEAKPROOF;
CREATE OPERATOR - (
	LEFTARG = timestamp9_ntz,
	RIGHTARG = interval,
	PROCEDURE = timestamp9_ntz_interval_mi
	);
