--
-- pg_class.relpages is max'ed at INT32_MAX
--

create table t_relpages_max(a int);
insert into t_relpages_max select * from generate_series(1,1000);

-- Make one of the segment to return INT32_MAX * BLCKSZ for the table size. So
-- that the total relpages will exceed INT32_MAX. But pg_class.relpages on 
-- coordinator should be max'ed out.
select gp_inject_fault('pg_relation_size_return_int32max_pages', 'skip','','','t_relpages_max',1,-1,0,dbid) from gp_segment_configuration where content=0 and role='p';
analyze t_relpages_max;
select relpages from pg_class where relname = 't_relpages_max';
-- insert more rows, should still max'ed out at the same value.
insert into t_relpages_max select * from generate_series(1,1000);
analyze t_relpages_max;
select relpages from pg_class where relname = 't_relpages_max';
-- Make the other two segments to return INT32_MAX pages, so the total pages
-- will exceed even UINT32_MAX. The result is still the same.
select gp_inject_fault('pg_relation_size_return_int32max_pages', 'skip','','','t_relpages_max',1,1,0,dbid) from gp_segment_configuration where content>0 and role='p';
analyze t_relpages_max;
select relpages from pg_class where relname = 't_relpages_max';
select gp_inject_fault('pg_relation_size_return_int32max_pages', 'reset', dbid) from gp_segment_configuration where content >= 0 and role='p';
