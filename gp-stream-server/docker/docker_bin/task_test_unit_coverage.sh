#!/bin/bash
# Run unit tests and check the code coverage
set -ex

DOCKER_BIN_DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" >/dev/null 2>&1 && pwd )"
${DOCKER_BIN_DIR}/prepare_concourse.sh

cd ${GPSS_SRC_PATH}
source docker/docker_bin/common.sh
docker/docker_bin/deploy_gpdb.sh

pushd $GPSS_SRC_PATH/cert
bash gen_ssl_cert.bash
popd

# build & unit test for gpsss
mkdir -p build
pushd build
# I would be very happy to move this stupid source statement to cmake
source $GPDB_PREFIX/greenplum_path.sh
cmake .. -DUSE_GPDB_SSL=on
# For private go module from github.com/greenplum-db
setup_gpss_dependency_repo "${PQ_PRIVATE_KEY}" "${GSS_PRIVATE_KEY}"
cmake --build . --target install_test -j
cmake --build . --target lint
cmake --build . --target coverage

popd
