#!/bin/bash
# Run tests cases under kafkaload
# There is no special reason for separating test case into two scripts. Just
# because of the kafkaload cases take quite a lot of time, and by using seperated
# scripts, they can be executed in parallel on CI.
set -ex

DOCKER_BIN_DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" >/dev/null 2>&1 && pwd )"
${DOCKER_BIN_DIR}/prepare_concourse.sh

cd ${GPSS_SRC_PATH}
sudo docker/docker_bin/deploy_kerberos.sh
docker/docker_bin/deploy_gpdb.sh
docker/docker_bin/deploy_confluent.sh

pushd build/extensions
cmake --build . --target install -j
popd

pushd build
cmake --build . --target install_test -j
# avro_datagen is needed by some cases. And it is not created in the task_build.
make avro_datagen

# I would be very happy to move this stupid source statement to cmake
source $GPDB_PREFIX/greenplum_path.sh
make e2etest_kafkaload
popd
