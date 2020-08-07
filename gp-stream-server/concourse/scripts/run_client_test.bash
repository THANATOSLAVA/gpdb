#!/bin/bash -l
set -e
. $GPDB_PREFIX/greenplum_path.sh
. gpdb_src/gpAux/gpdemo/gpdemo-env.sh
export PATH=$GOPATH/bin:$PATH
cd $GOPATH/src/github.com/pivotal/gp-stream-server
make dbtest
make end2end
