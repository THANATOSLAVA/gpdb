#!/bin/bash
set -x
MASTER_BASE_DIR=/home/gpadmin/data/coordinator
SEGMENT_BASE_DIR=/home/gpadmin/data/primary
SEGMENT_BASE_DIRS=" "
SEGMENT_PER_HOST=3

cd /home/gpadmin
source ~/.bashrc
mkdir -p ${MASTER_BASE_DIR}
mkdir -p ${SEGMENT_BASE_DIR}
for ((i=0; i<$SEGMENT_PER_HOST; i++))
do
SEGMENT_BASE_DIRS=" $SEGMENT_BASE_DIR$SEGMENT_BASE_DIRS"
done

cat > init_config <<-EOF
ARRAY_NAME="Greenplum Data Platform"
declare -a DATA_DIRECTORY=($SEGMENT_BASE_DIRS)
SEG_PREFIX=gpseg
PORT_BASE=6000
MASTER_HOSTNAME=$(hostname)
MASTER_PORT=${PGPORT}
MASTER_DIRECTORY=$MASTER_BASE_DIR
TRUSTED_SHELL=ssh
ENCODING=UNICODE

EOF

echo $(hostname) > hosts

gpinitsystem -a -c init_config -h hosts
echo "cluster setup finisehd"
