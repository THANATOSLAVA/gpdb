-- For Greenplum specific upgrading sql scripts should go here to ease our pain of merging
-- upstream codes.

-- timestamp9_ltz is just an alias of timestamp9 data type.
CREATE DOMAIN timestamp9_ltz AS timestamp9;
