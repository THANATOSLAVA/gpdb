/* gpcontrib/gp_count_cores/gp_count_cores--1.0.0--1.1.0.sql */

-- complain if script is sourced in psql, rather than via ALTER EXTENSION
\echo Use "ALTER EXTENSION gp_count_cores UPDATE TO '1.1.0'" to load this file. \quit

alter view gp_num_physical_cores rename to gp_num_cores;
alter view gp_num_physical_cores_segments rename to gp_num_cores_segments;
alter view gp_num_physical_cores_per_host rename to gp_num_cores_per_server;
