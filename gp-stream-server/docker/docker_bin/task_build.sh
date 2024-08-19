#!/bin/bash

set -ex

DOCKER_BIN_DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" >/dev/null 2>&1 && pwd )"
${DOCKER_BIN_DIR}/prepare_concourse.sh

cd ${GPSS_SRC_PATH}
source docker/docker_bin/common.sh
sudo docker/docker_bin/deploy_kerberos.sh
docker/docker_bin/deploy_gpdb.sh

pushd $GPSS_SRC_PATH/cmd/e2e/dataapi/
bash gen_multiCA_certs.bash $GPSS_SRC_PATH/cert/multiCA
bash gen_selfSigned_certs.bash $GPSS_SRC_PATH/cert/selfSigned
bash gen_incorrect_certs.bash $GPSS_SRC_PATH/cert
popd

# For private go module from github.com/greenplum-db
setup_gpss_dependency_repo "${PQ_PRIVATE_KEY}" "${GSS_PRIVATE_KEY}"
# build & test formatter
mkdir -p build
pushd build
cmake .. -DUSE_GPDB_SSL=OFF -DPG_CONFIG=$GPDB_PREFIX/bin/pg_config
# build formatter
cmake --build extensions -j
# build gpss/gpss_cli/gpkafka/gpss.test
cmake --build . -j
# build kafkacat, which is part of the release package
cmake --build . --target kafkacat -j

popd

