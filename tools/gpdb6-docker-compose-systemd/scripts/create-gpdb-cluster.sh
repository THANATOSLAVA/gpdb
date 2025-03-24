#! /bin/bash
set -ex

# Create data directories
mkdir -p /data/gpdata/master && chown -R gpadmin:gpadmin /data/gpdata/master

FILE_NAME="clusterConfigFile"

# Copy over the configs since gpinitsystem may modify some of them
# which is not good for our mounted files
cp -R /gpdb-scripts/configs ~gpadmin/.
chown -R gpadmin:gpadmin ~gpadmin/configs

# Run gpinitsystem as gpadmin user
# bash /gpdb-scripts/generate_ssl_cert_multi_host.bash
su gpadmin -c "
   # Run gpinitsystem
   source /usr/local/greenplum-db/greenplum_path.sh
   cd ~gpadmin/configs
   gpinitsystem --ignore-warnings -a -c ${FILE_NAME} -p clusterConfigPostgresAddonsFile -h hostfile
"
# Create environment file
cat >~gpadmin/env.sh <<EOF
#! /bin/bash

source /usr/local/greenplum-db/greenplum_path.sh
export MASTER_DATA_DIRECTORY=/data/gpdata/master/gpseg-1
export PGPORT=5432
EOF
