-- This file contains Greenplum specific utilities that the upstream maintainer
-- doesn't like. E.g., the timestamp9tz data type.
-- See: https://github.com/fvannee/timestamp9/issues/9
--
-- For Greenplum specific utilities should go here to ease our pain of merging
-- upstream codes.

-- timestamp9_ltz is just an alias of timestamp9 data type.
CREATE DOMAIN timestamp9_ltz AS timestamp9;
