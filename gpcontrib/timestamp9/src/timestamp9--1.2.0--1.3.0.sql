DROP CAST IF EXISTS (timestamp9 AS timestamptz);
DROP FUNCTION IF EXISTS timestamp9_to_timestamptz(timestamp9);

-- Re-create the cast.
CREATE OR REPLACE FUNCTION timestamp9_to_timestamptz(timestamp9, int, boolean) RETURNS timestamptz AS
'$libdir/timestamp9'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;

CREATE CAST (timestamp9 AS timestamptz)
WITH FUNCTION timestamp9_to_timestamptz(timestamp9, int, boolean) AS IMPLICIT;
