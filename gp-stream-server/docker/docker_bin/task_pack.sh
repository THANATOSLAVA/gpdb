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
cmake ..
# Creates packages (etl, gppkg and tarball)
cmake --build . --target release_pkg
cmake --build . --target test_utils_tar
popd
