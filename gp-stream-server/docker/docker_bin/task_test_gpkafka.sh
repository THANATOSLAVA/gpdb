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
make install
popd

pushd build
make install
# avro_datagen is needed by some cases. And it is not created in the task_build.
make avro_datagen
popd

export PKG_CONFIG_PATH=${GPSS_SRC_PATH}/build/3rdparties/lib/pkgconfig/
export LD_LIBRARY_PATH=${GPSS_SRC_PATH}/build/3rdparties/lib:$LD_LIBRARY_PATH
source $GPDB_PREFIX/greenplum_path.sh
pushd kafkaload
# TODO: Need a better way to add avro_datagen can be found. Maybe install to the
# system bin dir?
export PATH=${GPSS_SRC_PATH}/extensions/gpfmt_gpss/regress/avro_fmt:$PATH
# NOTE: librdkafka needs to call system 'kinit' which is linked with system's libkrb5.so.
# But the gpdb5 shipped a different version of the so file which fails the kinit call
# if greenplum_path.sh has been just sourced. There is no better way to solve this dependency
# issue unless gpdb5 removed this redundant dependency. For the ETL setup, this wouldn't be a
# problem. But with gpdb installed along with gpss, to use the kerberos, user has to make sure
# gpss can find the system's libkrb5.so before the gpdb5's.
# TODO: /lib64 is needed for pass some kerberos related tests on GPDB5. It might
# be different for other distributions than centos7
export LD_LIBRARY_PATH=/lib64:$LD_LIBRARY_PATH
make test
popd
