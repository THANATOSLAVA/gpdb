#!/bin/bash

set -x
go get -u github.com/golang/dep/cmd/dep
go get github.com/onsi/ginkgo/ginkgo
go get github.com/golang/mock/gomock
go get github.com/golang/mock/mockgen

export PATH=`go env GOPATH`/bin:$PATH
tar -xf bin_librdkafka_$TARGET_OS/bin_librdkafka_$TARGET_OS.tar.gz -C /usr/local/
export PKG_CONFIG_PATH=/usr/local/lib/pkgconfig
export LD_LIBRARY_PATH=/usr/local/lib

SRC_PATH=$GOPATH/src/github.com/pivotal
mkdir -p $SRC_PATH
ln -s `pwd`/gpss_src $SRC_PATH/gp-stream-server
cd $SRC_PATH/gp-stream-server
dep ensure
make depend
make unittest
make kafkatest