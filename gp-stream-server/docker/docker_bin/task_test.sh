#!/bin/bash
# Run most test cases except tests under kafkaload
set -ex

# Setup pgbouncer config
echo '[databases]
* = host=127.0.0.1 port=15432

[pgbouncer]
logfile = /tmp/pgbouncer.log
listen_addr = 127.0.0.1
listen_port = 15433
unix_socket_dir = /tmp
auth_type = trust
auth_file = /tmp/userlist.txt
pool_mode = session
max_client_conn = 100
default_pool_size = 5
ignore_startup_parameters = extra_float_digits' >  /tmp/pgbouncer.ini

echo '"gpadmin" "password"' > /tmp/userlist.txt


DOCKER_BIN_DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" >/dev/null 2>&1 && pwd )"
${DOCKER_BIN_DIR}/prepare_concourse.sh

pushd ${GPSS_SRC_PATH}
sudo docker/docker_bin/deploy_kerberos.sh
docker/docker_bin/deploy_gpdb.sh
docker/docker_bin/deploy_confluent.sh

# Cannot avoid sourcing this for gpdb5!
source  $GPDB_PREFIX/greenplum_path.sh

# Install and check extension formatter
pushd build/extensions
make install
make gen_test_data
make installcheck
popd

# Install gpss/gpsscli/gpss.test/gpkafka to the source root. Tests need them to be there.
pushd build
make install
popd

export PKG_CONFIG_PATH=${GPSS_SRC_PATH}/build/3rdparties/lib/pkgconfig/
export LD_LIBRARY_PATH=${GPSS_SRC_PATH}/build/3rdparties/lib:$LD_LIBRARY_PATH

# Lint
make lint
# Run unit tests
make unittest
# Run gpkafka tests
make cmde2e
make gpkafkatest
# Run client tests
make dbtest
make regress
# FIXME: this target has never been executed ever since the 'end2end' directory was
# created in the source root.
make end2end
popd
