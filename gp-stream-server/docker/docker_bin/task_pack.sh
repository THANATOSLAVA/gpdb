#!/bin/bash
# Create gpss packages
# task_build has to be executed first

set -ex

DOCKER_BIN_DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" >/dev/null 2>&1 && pwd )"
${DOCKER_BIN_DIR}/prepare_concourse.sh

cd ${GPSS_SRC_PATH}
docker/docker_bin/deploy_gpdb.sh

# gppkg needs the python environment
source  $GPDB_PREFIX/greenplum_path.sh

pushd build
# Creates rpm for cent or deb for ubuntu
cmake --build . --target gppkg
cmake --build . --target etlpkg
cmake --build . --target tarpkg
cmake --build . --target test_utils_tar
popd
