#!/bin/bash
set -ex

ssh -T gpadmin@${ETL_IP} <<-EOF
./remote_test.sh
EOF
mkdir ${HOME_DIR}/result/benchmark1
cd ${HOME_DIR}/result/benchmark1
scp gpadmin@$ETL_IP:~/gpAdminLogs/gpss* ./
scp gpadmin@$ETL_IP:~/json_profile* ./
scp gpadmin@$ETL_IP:~/json_heap* ./
scp gpadmin@$ETL_IP:~/json_goroutine* ./

# scp gpadmin@$ETL_IP:~/merge_profile ./
scp gpadmin@$ETL_IP:~/time_cost.dat ./
scp gpadmin@$ETL_IP:~/bigcsv_profile* ./
scp gpadmin@$ETL_IP:~/bigcsv_heap* ./
scp gpadmin@$ETL_IP:~/bigcsv_goroutine* ./