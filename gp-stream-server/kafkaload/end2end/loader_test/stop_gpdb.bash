#!/bin/bash

source ${GPHOME}/greenplum_path.sh
export PATH=$PATH:${GPHOME}/bin
export LD_LIBRARY_PATH=$LD_LIBRARY_PATH:${GPHOME}/lib:/usr/local/lib
if [ `whoami` = "root" ]; then
    su gpadmin -c "$0"
else
    gpstop -M fast -a
fi