# How to run regression test
    source /path/to/gpdb/greenplum_path.sh
    export PATH=$GPHOME/lib/postgresql/pgxs/src/test/regress/
    PGHOST=10.153.101.112 PGPORT=15432 PGUSER=gpadmin pg_regress listSchema