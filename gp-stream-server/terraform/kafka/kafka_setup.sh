#!/bin/bash
set -e

scp kafka_setup_env.sh kafka_setup_remote.sh *.properties gpadmin@$KAFKA_IP:~/
ssh -T gpadmin@${KAFKA_IP} <<-EOF
  export KAFKA_PACKAGE=$KAFKA_PACKAGE
  ./kafka_setup_remote.sh $KAFKA_PER_HOST
EOF
