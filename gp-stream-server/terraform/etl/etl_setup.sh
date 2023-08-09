#!/bin/bash
set -e

scp etl_setup_remote.sh gpadmin@$ETL_IP:~/
ssh -T gpadmin@$ETL_IP <<-EOF
  ./etl_setup_remote.sh
EOF
