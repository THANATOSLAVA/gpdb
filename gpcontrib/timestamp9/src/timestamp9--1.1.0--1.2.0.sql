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
