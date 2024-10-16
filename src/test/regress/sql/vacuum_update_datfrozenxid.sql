-- This test asserts if we are updating the datfrozenxid of the database (and
-- how many times), when we are vacuuming a single relation, and when we are
-- vacuuming an entire database.

-- Create a dedicated database to conduct the test in.
CREATE DATABASE vacuum_update_dat;
\c vacuum_update_dat
CREATE EXTENSION gp_inject_fault;

--
-- Heap table
--

CREATE TABLE update_dat_heap(i int);
INSERT INTO update_dat_heap SELECT generate_series(1, 10);
DELETE FROM update_dat_heap;
SELECT gp_inject_fault_infinite('vac_update_datfrozenxid', 'skip', dbid) FROM
    gp_segment_configuration WHERE role = 'p';
VACUUM update_dat_heap;
-- The datfrozenxid should have been updated exactly ONCE on each primary.
SELECT gp_inject_fault('vac_update_datfrozenxid', 'status', dbid) FROM
    gp_segment_configuration WHERE role = 'p';
SELECT gp_inject_fault('vac_update_datfrozenxid', 'reset', dbid) FROM
    gp_segment_configuration WHERE role = 'p';

--
-- AO table
--

CREATE TABLE update_dat_ao(i int) WITH (appendonly=true);
INSERT INTO update_dat_ao SELECT generate_series(1, 10);
DELETE FROM update_dat_ao;

SELECT gp_inject_fault_infinite('vac_update_datfrozenxid', 'skip', dbid) FROM
    gp_segment_configuration WHERE role = 'p';
VACUUM update_dat_ao;
-- The datfrozenxid should have been updated exactly ONCE on each primary.
SELECT gp_inject_fault('vac_update_datfrozenxid', 'status', dbid) FROM
    gp_segment_configuration WHERE role = 'p';
SELECT gp_inject_fault('vac_update_datfrozenxid', 'reset', dbid) FROM
    gp_segment_configuration WHERE role = 'p';

--
-- Database
--

SELECT gp_inject_fault_infinite('vac_update_datfrozenxid', 'skip', dbid) FROM
    gp_segment_configuration WHERE role = 'p';
VACUUM;
-- Unfortunately, due to the way that database-wide VACUUM gets dispatched (one
-- dispatch per table) in the database, we will have multiple updates of datfrozenxid
-- on the segments (one for each vacuum-able table in the database).
SELECT count(*) FROM pg_class WHERE relkind = 'r' and relstorage != 'x';
SELECT gp_inject_fault('vac_update_datfrozenxid', 'status', dbid) FROM
    gp_segment_configuration WHERE role = 'p';
SELECT gp_inject_fault('vac_update_datfrozenxid', 'reset', dbid) FROM
    gp_segment_configuration WHERE role = 'p';
