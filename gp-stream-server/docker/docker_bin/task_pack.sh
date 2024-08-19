#!/bin/bash
# Create gpss packages
# task_build has to be executed first

set -ex

DOCKER_BIN_DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" >/dev/null 2>&1 && pwd )"
${DOCKER_BIN_DIR}/prepare_concourse.sh

cd ${GPSS_SRC_PATH}
source docker/docker_bin/common.sh
docker/docker_bin/deploy_gpdb.sh

GPDB_VERSION=$(grep GP_MAJOR /usr/local/greenplum-db-devel/include/pg_config.h | awk '{print $3;}' | tr -d \")

if [ ${GPDB_VERSION} = "7" ]; then
    sudo chmod +x ${HOME}/gppkg_v2_bin/gppkg
    sudo cp ${HOME}/gppkg_v2_bin/gppkg "${GPDB_PREFIX}/bin"
fi

# gppkg needs the python environment
source  $GPDB_PREFIX/greenplum_path.sh
# For private go module from github.com/greenplum-db
setup_gpss_dependency_repo "${PQ_PRIVATE_KEY}" "${GSS_PRIVATE_KEY}"

pushd build
cmake ..
# Creates packages (etl, gppkg and tarball)
cmake --build . --target release_pkg
cmake --build . --target test_utils_tar
popd
