#!/bin/bash -l
. /usr/local/greenplum-db-devel/greenplum_path.sh
. gpdb_src/gpAux/gpdemo/gpdemo-env.sh
cd gpss_src/protobuf_fmt
make installcheck
protobuf_result=$?

[ $protobuf_result -ne 0 ] && cat regression.diffs

cd ../delimiter_fmt
make installcheck
delimiter_result=$?
[ $delimiter_result -ne 0 ] && cat regression.diffs

cd ../avro_fmt
pushd data
./generate_test_data.sh huge
popd
make installcheck
avro_result=$?
[ $avro_result -ne 0 ] && cat regression.diffs

cd ../json_fmt
make installcheck
json_result=$?
[ $json_result -ne 0 ] && cat regression.diffs
result=$json_result || $avro_result || $delimiter_result || $protobuf_result

exit $result
