#!/bin/bash -l

set -eox pipefail
export HOME_DIR=$PWD
export INSTALL_PREFIX=/usr/local/gpfmt

source $HOME_DIR/gpss_src/concourse/scripts/common.bash

function install_dependencies() {
    install_lzma

    # path must be same as the prefix in dependency pipeline
    PKGNAME=bin_gpss_dependencies_${GPDB_MAJOR_VERSION}_$TARGET_OS
    mkdir -p $INSTALL_PREFIX
    tar -xf $HOME_DIR/bin_gpss_dependencies/${PKGNAME}.tar.gz -C $INSTALL_PREFIX

    export PKG_CONFIG_PATH=$INSTALL_PREFIX/lib/pkgconfig:$PKG_CONFIG_PATH
    export LD_LIBRARY_PATH=$INSTALL_PREFIX/lib
}

function compile_avro_datagen() {
    source $GPDB_PREFIX/greenplum_path.sh

    # generate avro data file
    cd $HOME_DIR/gpss_src/extensions/avro_fmt
    make avro_datagen
    cp avro_datagen* $GPDB_PREFIX/bin/
}

function compile_gpss_and_generator() {
    cd $HOME_DIR
    mkdir gopath
    export GOPATH=`pwd`/gopath
    export PATH=$GOPATH/bin:$PATH
    go get -u github.com/golang/dep/cmd/dep
    go get github.com/onsi/ginkgo/ginkgo
    go get github.com/golang/mock/gomock
    go get github.com/golang/mock/mockgen

    SRC_PATH=$GOPATH/src/github.com/pivotal
    mkdir -p $SRC_PATH
    ln -s `pwd`/gpss_src $SRC_PATH/gp-stream-server
    cd $SRC_PATH/gp-stream-server
    LD_LIBRARY_PATH= dep ensure

    echo $PKG_CONFIG_PATH
    # create confluent-kafka-go link to kafka-go_src
    mkdir -p $GOPATH/src/github.com/confluentinc
    ln -s $HOME_DIR/kafka-go_src $GOPATH/src/github.com/confluentinc/confluent-kafka-go

    make gpss
    cp gpss $GPDB_PREFIX/bin/
    make gpsscov
    cp gpss.test $GPDB_PREFIX/bin/

    cd extensions/protobuf_fmt/generator
    go build
    cp generator $GPDB_PREFIX/bin/
}

function compile_gpss_client() {
    cd $SRC_PATH/gp-stream-server/test/regress/client
    go build
    cp client $GPDB_PREFIX/bin/
}

function compile_gpsscli() {
    cd $SRC_PATH/gp-stream-server/
    make gpsscli
    cp cli/gpsscli $GPDB_PREFIX/bin/
}

function compile_gpkafka() {
    cd $SRC_PATH/gp-stream-server/
    make gpkafka
    cp gpkafka/gpkafka $GPDB_PREFIX/bin/
}

function unittest_gpss() {
    cd $SRC_PATH/gp-stream-server/
    make unittest
}

function package {
    cd $GPDB_PREFIX
    cp -d $INSTALL_PREFIX/lib/librdkafka.so* lib/
    tar -czf $HOME_DIR/gpss_artifacts/component_gpss.tar.gz \
        bin/gpss \
        bin/gpsscli \
        bin/gpkafka \
        lib/librdkafka*

    tar -czf $HOME_DIR/gpss_artifacts/test_utilities.tar.gz \
        bin/avro_datagen* \
        bin/gpss.test
}

function _main() {
    if [ -z $TARGET_OS ]; then
        echo "TARGET_OS is not set, default centos6"
        export TARGET_OS=centos6
    fi
    install_gpdb

    install_dependencies
    compile_avro_datagen
    compile_gpss_and_generator
    compile_gpss_client
    compile_gpsscli
    compile_gpkafka
    unittest_gpss
    package
}

_main "$@"
