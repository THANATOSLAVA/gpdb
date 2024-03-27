--
-- Hot Standby tests
--
-- hs_primary_setup.sql
--

drop table if exists hs1;
create table hs1 (col1 integer primary key);
insert into hs1 values (1);

drop table if exists hs2;
create table hs2 (col1 integer primary key);
insert into hs2 values (12);
insert into hs2 values (13);

drop table if exists hs3;
create table hs3 (col1 integer primary key);
insert into hs3 values (113);
insert into hs3 values (114);
insert into hs3 values (115);

DROP sequence if exists hsseq;
create sequence hsseq;

-- start_ignore
SELECT pg_switch_xlog();

-- GPDB: enable hot_standby for this cluster
\! gpconfig -c wal_level -v hot_standby --skipvalidation;
-- restart so that the control file can be updated with the updated wal_level. We can't set hot_standby to 'on' without this
\! gpstop -ar;
\! gpconfig -c hot_standby -v on --skipvalidation;
-- also, don't use restore point based snapshot isolation in these tests
\! gpconfig -c gp_hot_standby_snapshot_mode -v inconsistent;
\! gpstop -ar;

-- end_ignore
