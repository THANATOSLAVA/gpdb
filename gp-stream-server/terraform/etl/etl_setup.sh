#!/bin/bash
set -e

scp -i ${GCLOUD_SSH_KEY} ${GCLOUD_SSH_KEY} ${GCLOUD_SSH_KEY}.pub gpadmin@$ETL_IP:~/.ssh/
scp -i ${GCLOUD_SSH_KEY} etl_setup_remote.sh ${COMPONENT_GPSS} gpadmin@$ETL_IP:~/
ssh -i ${GCLOUD_SSH_KEY} -T gpadmin@$ETL_IP <<-EOF
  export GOOGLE_CLOUD_BUCKET=${GOOGLE_CLOUD_BUCKET}
  export GPDB_RPM=${GPDB_RPM}
  ./etl_setup_remote.sh
EOF
