#!/bin/bash -l
. /usr/local/greenplum-db-devel/greenplum_path.sh
. gpdb_src/gpAux/gpdemo/gpdemo-env.sh
cd gpss_src/protobuf_fmt
make installcheck
result=$?

[ $result -ne 0 ] && cat regression.diffs
exit $result
