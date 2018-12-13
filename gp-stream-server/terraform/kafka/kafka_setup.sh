#!/bin/bash
set -e

scp -i ${GCLOUD_SSH_KEY} ${GCLOUD_SSH_KEY} ${GCLOUD_SSH_KEY}.pub gpadmin@$KAFKA_IP:~/.ssh/
scp -i ${GCLOUD_SSH_KEY} kafka_setup_env.sh kafka_setup_remote.sh *.properties gpadmin@$KAFKA_IP:~/
ssh -i ${GCLOUD_SSH_KEY} -T gpadmin@${KAFKA_IP} <<-EOF
  export GOOGLE_CLOUD_BUCKET=$GOOGLE_CLOUD_BUCKET
  export KAFKA_PACKAGE=$KAFKA_PACKAGE
  ./kafka_setup_remote.sh $KAFKA_PER_HOST
EOF
