-- complain if script is sourced in psql, rather than via CREATE EXTENSION
\echo Use "CREATE EXTENSION gp_count_cores" to load this file. \quit

-- functions and views to implement the feature of counting
-- physical cores in Greenplum cluster.

create function gp_get_cpu_core_string(integer)
returns text
as '$libdir/gp_count_cores', 'get_cpu_core_string'
language c volatile;

create function gp_get_num_logical_cores()
returns int
as '$libdir/gp_count_cores', 'get_num_logical_cores'
language c volatile;

create view gp_num_cores_per_server as
select
  gsc.hostname as hostname,
  count(distinct core_cpus) as n_cores
from  
(
  select
    gp_execution_dbid() as dbid,
    gp_get_cpu_core_string(
      generate_series(0, gp_get_num_logical_cores()-1)
    ) as core_cpus
  from gp_id
  union all
  select
    gp_execution_dbid() as dbid,
    gp_get_cpu_core_string(
      generate_series(0, gp_get_num_logical_cores()-1)
    ) as core_cpus
  from gp_dist_random('gp_id')
) s, gp_segment_configuration gsc
where s.dbid = gsc.dbid
group by gsc.hostname;

create view gp_num_cores as
select sum(n_cores) as n_cores from gp_num_cores_per_server;

create view gp_num_cores_segments as
select sum(n_cores) as n_cores from
(
  select
    gsc.hostname as hostname,
    count(distinct core_cpus) as n_cores
  from  
  (
    select
      gp_execution_dbid() as dbid,
      gp_get_cpu_core_string(
        generate_series(0, gp_get_num_logical_cores()-1)
      ) as core_cpus
    from gp_dist_random('gp_id')
  ) s, gp_segment_configuration gsc
  where s.dbid = gsc.dbid
  group by gsc.hostname
) x;
