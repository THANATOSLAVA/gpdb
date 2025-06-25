#!/bin/bash
# Copyright (c) 2017-Present Broadcom, Inc. or its affiliates

set -eu -o pipefail

# Create data directories
mkdir -p /data/gpdata/coordinator && chown -R gpadmin:gpadmin /data/gpdata/coordinator

FILE_NAME="clusterConfigFile"

# Copy over the configs since gpinitsystem may modify some of them
# which is not good for our mounted files
cp -R /gpdb_scripts/configs ~gpadmin/.
chown -R gpadmin:gpadmin ~gpadmin/configs

# Run gpinitsystem as gpadmin user
# bash /gpdb_scripts/generate_ssl_cert_multi_host.bash
su gpadmin -c "
   source /usr/local/greenplum-db/greenplum_path.sh
   cd ~gpadmin/configs
   gpinitsystem --ignore-warnings -a -c ${FILE_NAME} -p clusterConfigPostgresAddonsFile -h hostfile
"
# Create environment file
cat >~gpadmin/env.sh <<EOF
#! /bin/bash

source /usr/local/greenplum-db/greenplum_path.sh
export MASTER_DATA_DIRECTORY=/data/gpdata/coordinator/gpseg-1
export COORDINATOR_DATA_DIRECTORY=/data/gpdata/coordinator/gpseg-1
export PGPORT=5432
EOF
