-- Test design
--  1. run this within icw for each OS gpdb supported
--  2. run the fundamental UDF test
--  3. check the plan to make sure algorithm is correct
--  4. run the view and just check result is not null and
--     also has the same value as the PythonVersion Algorithm

-- orca does not support gp_dist_random now
set optimizer = off;
create extension gp_count_cores;
create or replace language plpythonu;

create function py_get_num_logical_cores(logical boolean) returns int
as
$$
import psutil
nlog = psutil.cpu_count(logical=True)
if logical:
    return nlog
import subprocess
import re
proc = subprocess.Popen(["lscpu"], stdout=subprocess.PIPE)
stdout = proc.communicate()[0]
proc.wait()
pt = re.compile(r"Thread[(]s[)] per core.*(\d+)")
c = int(pt.findall(stdout)[0])
return int(nlog/c)
$$
language plpythonu;

select py_get_num_logical_cores(true) = gp_get_num_logical_cores();

explain (costs off, verbose)
select * from gp_num_physical_cores;

explain (costs off, verbose)
select * from gp_num_physical_cores_segments;

-- psutil version view
create view py_num_physical_cores_per_host as
select
  distinct on (gsc.hostname)
  gsc.hostname as hostname,
  s.n_cores as n_cores
from
(
  select
    gp_execution_dbid() as dbid,
    py_get_num_logical_cores(false) n_cores
  from gp_id
  union all
  select
    gp_execution_dbid() as dbid,
    py_get_num_logical_cores(false) n_cores
  from gp_dist_random('gp_id')
)s, gp_segment_configuration gsc
where gsc.dbid = s.dbid;

select * from py_num_physical_cores_per_host except
select * from gp_num_physical_cores_per_host;

select * from gp_num_physical_cores_per_host except
select * from py_num_physical_cores_per_host;

select count(1) > 0 from gp_num_physical_cores_per_host;

drop extension gp_count_cores;
reset optimizer;
