#!/bin/bash
set -ex

ssh -i ${GCLOUD_SSH_KEY} -T gpadmin@${ETL_IP} <<-EOF
./remote_test.sh
EOF
mkdir ${HOME_DIR}/result/benchmark1
cd ${HOME_DIR}/result/benchmark1
scp -i ${GCLOUD_SSH_KEY} gpadmin@$ETL_IP:~/gpAdminLogs/gpss* ./
scp -i ${GCLOUD_SSH_KEY} gpadmin@$ETL_IP:~/profile ./
scp -i ${GCLOUD_SSH_KEY} gpadmin@$ETL_IP:~/merge_profile ./