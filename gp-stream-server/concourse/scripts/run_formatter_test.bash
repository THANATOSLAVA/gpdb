#!/bin/bash -l
set -e
. $GPDB_PREFIX/greenplum_path.sh
. gpdb_src/gpAux/gpdemo/gpdemo-env.sh
cd gpss_src/extensions

EXTENSION_DIR=`pwd`
REGRESS_DIR=$EXTENSION_DIR/gpfmt_gpss/regress

pushd $REGRESS_DIR/avro_fmt
./generate_data.sh
popd

pushd $REGRESS_DIR/delimiter_fmt
./generate_data.sh
popd

pushd $EXTENSION_DIR/protobuf_fmt
./generate_data.sh
popd

#run regession test
cd $EXTENSION_DIR
make installcheck
result=$?

exit $result
