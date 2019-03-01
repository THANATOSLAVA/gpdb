#!/bin/bash -l
set -e
. $GPDB_PREFIX/greenplum_path.sh
. gpdb_src/gpAux/gpdemo/gpdemo-env.sh
cd gpss_src/extensions

#generate avro data file
cd avro_fmt
pushd data
./generate_test_data.sh huge
popd

#run regession test
cd ..
make installcheck
result=$?

exit $result
