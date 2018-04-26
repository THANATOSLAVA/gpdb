#!/bin/bash -l
. /usr/local/greenplum-db-devel/greenplum_path.sh
. gpdb_src/gpAux/gpdemo/gpdemo-env.sh
export GOPATH=`pwd`/gopath
export PATH=$GOPATH/bin:$PATH
cd $GOPATH/src/github.com/greenplum-db/gpss
make dbtest
make regress
