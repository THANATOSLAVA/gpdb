#!/bin/bash

set -x
go get -u github.com/golang/dep/cmd/dep
go get github.com/onsi/ginkgo/ginkgo
go get github.com/golang/mock/gomock
go get github.com/golang/mock/mockgen

SRC_PATH=$GOPATH/src/github.com/greenplum-db
mkdir -p $SRC_PATH
ln -s `pwd`/gpss_src $SRC_PATH/gpss
cd $SRC_PATH/gpss
dep ensure
make depend
make unittest
