create table tpart_update_move (id int, rank int, year int)
distributed by (id)
partition by range (year)
( start (2006) end (2008) every (1), 
  default partition extra );

insert into tpart_update_move
select i%20, i%5, i from generate_series(2005, 2010)i;
insert into tpart_update_move select id+1, rank, year from tpart_update_move;
insert into tpart_update_move select id+1, rank, year from tpart_update_move;

create table tpart_update_move_join (a int, b int, c int) distributed by (a);
insert into tpart_update_move_join select i%20,i,i from generate_series(2000, 2020)i;

select * from tpart_update_move_1_prt_2;
select * from tpart_update_move_1_prt_3;
select * from tpart_update_move_1_prt_extra;

-- turn off ORCA, and fake-update distkey to let planner generate split-update
set optimizer = off;
begin;
explain (costs off) update tpart_update_move set year = year + 1, id=coalesce(id,null);
update tpart_update_move set year = year + 1, id=coalesce(id,null);
select * from tpart_update_move_1_prt_2;
select * from tpart_update_move_1_prt_3;
select * from tpart_update_move_1_prt_extra;
abort;

begin;
explain (costs off) update tpart_update_move set year = year + 1, id=coalesce(id,null) where year < 2007;
update tpart_update_move set year = year + 1, id=coalesce(id,null) where year < 2007;
select * from tpart_update_move_1_prt_2;
select * from tpart_update_move_1_prt_3;
select * from tpart_update_move_1_prt_extra;
abort;

begin;
explain (costs off) update tpart_update_move t1 set year = year + 1, id=coalesce(id,null) from tpart_update_move_join t2 where t1.id = t2.a;
update tpart_update_move t1 set year = year + 1, id=coalesce(id,null) from tpart_update_move_join t2 where t1.id = t2.a;
select * from tpart_update_move_1_prt_2;
select * from tpart_update_move_1_prt_3;
select * from tpart_update_move_1_prt_extra;
abort;

-- turn on ORCA, each update is split-update
set optimizer = on;
begin;
explain (costs off) update tpart_update_move set year = year + 1;
update tpart_update_move set year = year + 1;
select * from tpart_update_move_1_prt_2;
select * from tpart_update_move_1_prt_3;
select * from tpart_update_move_1_prt_extra;
abort;

begin;
explain (costs off) update tpart_update_move set year = year + 1 where year < 2007;
update tpart_update_move set year = year + 1 where year < 2007;
select * from tpart_update_move_1_prt_2;
select * from tpart_update_move_1_prt_3;
select * from tpart_update_move_1_prt_extra;
abort;

begin;
explain (costs off) update tpart_update_move t1 set year = year + 1 from tpart_update_move_join t2 where t1.id = t2.a;
update tpart_update_move t1 set year = year + 1 from tpart_update_move_join t2 where t1.id = t2.a;
select * from tpart_update_move_1_prt_2;
select * from tpart_update_move_1_prt_3;
select * from tpart_update_move_1_prt_extra;
abort;

reset optimizer;

create table tpart_update_move_multi_level_nonuniform
(
  id int,
  client text,
  year int,
  d int
)
with (appendonly=true)
distributed by (id)
partition by list (client)
subpartition by range(year)
(
  partition c1 values ('1')
  (
     subpartition yr_1 start (2016) end (2018),
     subpartition yr_2 start (2018) end (2020),
     subpartition yr_3 start (2020) end (2022)
  ),
  partition c2 values ('2')
  (
     subpartition yr_1 start (2016) end (2018),
     subpartition yr_2 start (2018) end (2020),
     subpartition yr_3 start (2020) end (2022)
  ),
  partition c3 values ('3')
  (
     subpartition yr_1 start (2016) end (2018),
     subpartition yr_2 start (2018) end (2020)
  ),
  partition c4 values ('4')
  (
     subpartition yr_1 start (2016) end (2018),
     subpartition yr_2 start (2018) end (2020)
  )
);

insert into tpart_update_move_multi_level_nonuniform
select i, '1', 2016+i%6, i%10
from generate_series(1, 30)i;

insert into tpart_update_move_multi_level_nonuniform
select i, '2', 2016+i%6, i%10
from generate_series(1, 30)i;

insert into tpart_update_move_multi_level_nonuniform
select i, '3', 2016+i%4, i%10
from generate_series(1, 30)i;

insert into tpart_update_move_multi_level_nonuniform
select i, '4', 2016+i%4, i%10
from generate_series(1, 30)i;

create table t_placeholder_for_test as
select * from tpart_update_move_multi_level_nonuniform;

select * from  tpart_update_move_multi_level_nonuniform_1_prt_c1_2_prt_yr_1;

explain	(costs off)
update tpart_update_move_multi_level_nonuniform t1
set year = t2.b%4 + 2016, id=coalesce(id,null)
from tpart_update_move_join t2
where t1.id = t2.a;

update tpart_update_move_multi_level_nonuniform t1
set year = t2.b%4 + 2016, id=coalesce(id,null)
from tpart_update_move_join t2
where t1.id = t2.a;

explain (costs off)
update t_placeholder_for_test t1
set year = t2.b%4 + 2016, id = coalesce(id,null)
from tpart_update_move_join t2
where t1.id = t2.a;

update t_placeholder_for_test t1
set year = t2.b%4 + 2016, id = coalesce(id,null)
from tpart_update_move_join t2
where t1.id = t2.a;

select * from  tpart_update_move_multi_level_nonuniform_1_prt_c1_2_prt_yr_1;

select * from tpart_update_move_multi_level_nonuniform except
select * from t_placeholder_for_test;

select * from t_placeholder_for_test except
select * from tpart_update_move_multi_level_nonuniform;

-- test returning
explain (costs off)
update t_placeholder_for_test t1
set year = t2.b%4 + 2016, id = coalesce(id,null)
from tpart_update_move_join t2
where t1.id = t2.a returning *;

update t_placeholder_for_test t1
set year = t2.b%4 + 2016, id = coalesce(id,null)
from tpart_update_move_join t2
where t1.id = t2.a returning *;

drop table tpart_update_move;
drop table tpart_update_move_join;
drop table t_placeholder_for_test;
drop table tpart_update_move_multi_level_nonuniform;
