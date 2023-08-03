#!/bin/bash
export PATH=$PATH:${GPHOME}/bin
if [ `whoami` = "root" ]; then
    su gpadmin -c "$0 $1"
else
    export COORDINATOR_DATA_DIRECTORY=$MASTER_DATA_DIRECTORY
    export PGDATABASE=$1
    psql -c "DROP ROLE IF EXISTS testpass"
    psql -c "CREATE ROLE testpass PASSWORD 'test123' SUPERUSER LOGIN"
    grep "host all testpass 127.0.0.1/32 password" $COORDINATOR_DATA_DIRECTORY/pg_hba.conf
    if [ $? == "0" ]; then
        # entry has been added already.
        exit 0
    fi
    if grep "host[ \t]*all[ \t]*all.*" $COORDINATOR_DATA_DIRECTORY/pg_hba.conf; then
        # Insert the entry above 'host all all' to make sure it take effect.
        # e.g.: Kerberos has been configured with gpdb
        sed -i '/^host[ \t]*all[ \t]*all.*/ i host all testpass 127.0.0.1/32 password' $COORDINATOR_DATA_DIRECTORY/pg_hba.conf
    else
        echo "host all testpass 127.0.0.1/32 password" >> $COORDINATOR_DATA_DIRECTORY/pg_hba.conf
    fi
    gpstop -u
fi
