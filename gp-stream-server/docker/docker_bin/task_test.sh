#!/bin/bash
# Run most test cases except tests under kafkaload
set -ex

DOCKER_BIN_DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" >/dev/null 2>&1 && pwd )"
${DOCKER_BIN_DIR}/prepare_concourse.sh

pushd ${GPSS_SRC_PATH}
source docker/docker_bin/common.sh
sudo docker/docker_bin/deploy_kerberos.sh
docker/docker_bin/deploy_openldap.sh
docker/docker_bin/deploy_gpdb.sh
docker/docker_bin/deploy_confluent.sh
docker/docker_bin/deploy_confluent_with_openldap.sh
docker/docker_bin/deploy_rabbitmq.sh

# Cannot avoid sourcing this for gpdb5!
source  $GPDB_PREFIX/greenplum_path.sh
# For private go module from github.com/greenplum-db
setup_gpss_dependency_repo "${PQ_PRIVATE_KEY}" "${GSS_PRIVATE_KEY}"
# Install and check extension formatter
pushd build/extensions
cmake --build . --target install -j
make gen_test_data
make installcheck
popd

# Install gpss/gpsscli/gpss.test/gpkafka to the source root. Tests need them to be there.
pushd build
cmake --build . --target install_test -j

export PKG_CONFIG_PATH=${GPSS_SRC_PATH}/build/3rdparties/lib/pkgconfig/
export LD_LIBRARY_PATH=${GPSS_SRC_PATH}/build/3rdparties/lib:$LD_LIBRARY_PATH

tags=$(make help)
res=$(echo "$tags" | grep -E "e2etest_rabbitmq_job.*") || true
if [ "$res" != "" ]; then
    make e2etest_rabbitmq_job
fi
popd

make cmde2e
# Run gpkafka tests
make gpkafkatest
# Run client tests
make dbtest
# FIXME: this target has never been executed ever since the 'end2end' directory was
# created in the source root.
# make end2end
popd

# force stop rabbitmq, or the concourse task will not be finished
sudo rabbitmqctl shutdown || true
