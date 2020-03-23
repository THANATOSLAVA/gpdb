#!/bin/bash
export PATH=$PATH:${GPHOME}/bin
if [ `whoami` = "root" ]; then
    su gpadmin -c "$0 $1"
else
    export PGDATABASE=$1
    psql -c "DROP ROLE IF EXISTS testpass"
    psql -c "CREATE ROLE testpass PASSWORD 'test123' SUPERUSER LOGIN"
    grep "host all testpass 127.0.0.1/32 password" $MASTER_DATA_DIRECTORY/pg_hba.conf
    if [ $? -ne 0 ]; then
        echo "host all testpass 127.0.0.1/32 password" >> $MASTER_DATA_DIRECTORY/pg_hba.conf
        gpstop -u
    fi
fi