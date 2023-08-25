DROP CAST IF EXISTS (timestamp9_ntz AS timestamp);
DROP FUNCTION IF EXISTS timestamp9_ntz_to_timestamp(timestamp9_ntz);

-- Re-create the cast.
CREATE OR REPLACE FUNCTION timestamp9_ntz_to_timestamp(timestamp9_ntz, int, boolean) RETURNS timestamp AS
'$libdir/timestamp9'
LANGUAGE c IMMUTABLE STRICT LEAKPROOF;

CREATE CAST (timestamp9_ntz AS timestamp)
WITH FUNCTION timestamp9_ntz_to_timestamp(timestamp9_ntz, int, boolean) AS IMPLICIT;
