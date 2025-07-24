--
-- Test for the gp_bloat_diag view
--

-- use a dedicated database so not affected by other tests
drop database if exists bloat_diag_db;
create database bloat_diag_db;
\c bloat_diag_db

create extension gp_check_functions;

-- create different types of tables and generate significant bloat for each
create table bloatdiag_heap1(a int, b int, c int, d int);
create table bloatdiag_ao1(a int, b int, c int, d int) with (appendoptimized=true);
create table bloatdiag_co1(a int, b int, c int, d int) with (appendoptimized=true, orientation=column);
insert into bloatdiag_heap1 select i,i,123,NULL from generate_series(1,100000)i;
insert into bloatdiag_ao1 select i,i,123,NULL from generate_series(1,100000)i;
insert into bloatdiag_co1 select i,i,123,NULL from generate_series(1,100000)i;
delete from bloatdiag_heap1 where a % 20 > 0;
delete from bloatdiag_ao1 where a % 20 > 0;
delete from bloatdiag_co1 where a % 20 > 0;

create table bloatdiag_heap2(a int, b text);
create table bloatdiag_ao2(a int, b text) with (appendoptimized=true);
create table bloatdiag_co2(a int, b text) with (appendoptimized=true, orientation=column);
insert into bloatdiag_heap2 select *,repeat('a',1000) from generate_series(1,100000);
insert into bloatdiag_ao2 select *,repeat('a',1000) from generate_series(1,100000);
insert into bloatdiag_co2 select *,repeat('a',1000) from generate_series(1,100000);
delete from bloatdiag_heap2 where a % 20 > 0;
delete from bloatdiag_ao2 where a % 20 > 0;
delete from bloatdiag_co2 where a % 20 > 0;

create table bloatdiag_ao3(a int, b text) with (appendoptimized=true, compresslevel=5);
create table bloatdiag_co3(a int, b text) with (appendoptimized=true, orientation=column, compresslevel=5);
insert into bloatdiag_ao3 select *,repeat('a',1000) from generate_series(1,100000);
insert into bloatdiag_co3 select *,repeat('a',1000) from generate_series(1,100000);
delete from bloatdiag_ao3 where a % 20 > 0;
delete from bloatdiag_co3 where a % 20 > 0;

-- also create some table w/o significant bloat
create table bloatdiag_heap4(a int, b text);
create table bloatdiag_ao4(a int, b text) with (appendoptimized=true);
create table bloatdiag_co4(a int, b text) with (appendoptimized=true, orientation=column);
insert into  bloatdiag_heap4 select *,repeat('a',1000) from generate_series(1,100000);
insert into bloatdiag_ao4 select *,repeat('a',1000) from generate_series(1,100000);
insert into bloatdiag_co4 select *,repeat('a',1000) from generate_series(1,100000);
delete from bloatdiag_heap4 where a % 2 > 0;
delete from bloatdiag_ao4 where a % 2 > 0;
delete from bloatdiag_co4 where a % 2 > 0;

-- create ao/co tables with eof==0
create table bloatdiag_ao5(a int) with (appendoptimized=true);
create table bloatdiag_co5(a int) with (appendoptimized=true, orientation=column);
insert into bloatdiag_ao5 values(1);
insert into bloatdiag_co5 values(1);
delete from bloatdiag_ao5;
delete from bloatdiag_co5;
vacuum bloatdiag_ao5;
vacuum bloatdiag_co5;

-- give some time (> PGSTAT_STAT_INTERVAL) to make sure stats will be updated
analyze;
-- wait for at least PGSTAT_STAT_INTERVAL ms to ensure runtime stats (tuple
-- counts) are updated.
select pg_sleep(0.6);

-- Display the un-opinionated views of bloat first.
select * from gp_bloat_estimates where tablename like 'bloatdiag%' order by tablename;
select * from gp_bloat_estimates_appendoptimized where tablename like 'bloatdiag%' order by tablename;

-- all the bloated tables should be reported (albeit some are reported as
-- being "moderate bloat"), while tables with small bloat are not reported.
select bdirelname, bdirelpages, bdiexppages, bdidiag from gp_toolkit.gp_bloat_diag order by bdirelname;
select bdirelname, bdirelpages, bdiexppages, bdidiag from gp_bloat_diag_appendoptimized order by bdirelname;

-- delete from the small-bloated tables further
delete from bloatdiag_heap4 where a % 10 > 0;
delete from bloatdiag_ao4 where a % 10 > 0;
delete from bloatdiag_co4 where a % 10 > 0;

analyze;
-- wait for at least PGSTAT_STAT_INTERVAL ms to ensure runtime stats (tuple
-- counts) are updated.
select pg_sleep(0.6);

-- now they should be reported as well
select bdirelname, bdirelpages, bdiexppages, bdidiag from gp_toolkit.gp_bloat_diag order by bdirelname;
select bdirelname, bdirelpages, bdiexppages, bdidiag from gp_bloat_diag_appendoptimized order by bdirelname;

-- Show one more time of the un-opinionated views.
select * from gp_bloat_estimates where tablename like 'bloatdiag%' order by tablename;
select * from gp_bloat_estimates_appendoptimized where tablename like 'bloatdiag%' order by tablename;

-- drop the tables which are quite large so that our CI won't complain about no disk space
\c contrib_regression
drop database bloat_diag_db;
