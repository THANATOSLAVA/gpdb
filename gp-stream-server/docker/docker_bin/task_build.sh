#!/bin/bash

set -ex

DOCKER_BIN_DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" >/dev/null 2>&1 && pwd )"
${DOCKER_BIN_DIR}/prepare_concourse.sh

cd ${GPSS_SRC_PATH}
sudo docker/docker_bin/deploy_kerberos.sh
docker/docker_bin/deploy_gpdb.sh

# build & test formatter
mkdir -p build
pushd build
# I would be very happy to move this stupid source statement to cmake
source $GPDB_PREFIX/greenplum_path.sh
cmake .. -DUSE_GPDB_SSL=on
# build formatter
cmake --build extensions -j
# build gpss/gpss_cli/gpkafka/gpss.test
cmake --build . -j
# build kafkacat, which is part of the release package
cmake --build . --target kafkacat -j

# check the if all executables have been linked with correct so files.
make link_check VERBOSE=1

popd

