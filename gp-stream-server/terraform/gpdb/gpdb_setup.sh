#!/bin/bash
set -ex
MASTER_BASE_DIR=/home/gpadmin/data/coordinator
SEGMENT_BASE_DIR=/data/primary
SEGMENT_BASE_DIRS=" "
SEGMENT_PER_HOST=${SEGMENT_PER_HOST:-2}

for ((i=0; i<$SEGMENT_PER_HOST; i++))
do
SEGMENT_BASE_DIRS=" $SEGMENT_BASE_DIR$SEGMENT_BASE_DIRS"
done

cat > init_config <<-EOF
ARRAY_NAME="Greenplum Data Platform"
declare -a DATA_DIRECTORY=($SEGMENT_BASE_DIRS)
SEG_PREFIX=gpseg
PORT_BASE=6000
MASTER_HOSTNAME=$PREFIX-mdw
MASTER_PORT=5432
MASTER_DIRECTORY=$MASTER_BASE_DIR
TRUSTED_SHELL=ssh
ENCODING=UNICODE

EOF

for (( id=0; id<$NUM_SEGHOSTS; id++))
do
echo $PREFIX-sdw$id >> hosts_all
echo $PREFIX-sdw$id >> hosts_segs
done
scp gpdb_setup_remote.sh gpdb_setup_env.sh init_config hosts_all hosts_segs gpadmin@$MDW_IP:~/
ssh -T gpadmin@$MDW_IP <<-EOF
  export MASTER_BASE_DIR=$MASTER_BASE_DIR
  export SEGMENT_BASE_DIR=$SEGMENT_BASE_DIR
  export GPDB_RPM=${GPDB_RPM}
  export GPDB_RPM_URL=${GPDB_RPM_URL}
  export GPDB_DIR=/usr/local/${GPDB_DIR}*
  ./gpdb_setup_remote.sh
EOF