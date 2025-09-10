-- For Greenplum specific upgrading sql scripts should go here to ease our pain of merging
-- upstream codes.

-- Update timestamp9 and timestamp9_ntz to have CATEGORY as DATETIME and
SET allow_system_table_mods TO ON;
-- Update on coordinator
UPDATE pg_type SET typcategory = 'D', typispreferred = true WHERE typname = 'timestamp9';
UPDATE pg_type SET typcategory = 'D', typispreferred = true WHERE typname = 'timestamp9_ntz';
UPDATE pg_type SET typcategory = 'D' WHERE typname = 'timestamp9_ltz';
-- Dispatch Update to segments
SET gp_dispatch_system_table_mods TO ON;
UPDATE pg_type SET typcategory = 'D', typispreferred = true WHERE typname = 'timestamp9';
UPDATE pg_type SET typcategory = 'D', typispreferred = true WHERE typname = 'timestamp9_ntz';
UPDATE pg_type SET typcategory = 'D' WHERE typname = 'timestamp9_ltz';
RESET gp_dispatch_system_table_mods;
RESET allow_system_table_mods;
