#!/bin/bash -l

set -eox pipefail
export HOME_DIR=$PWD
export INSTALL_PREFIX=/usr/local/gpfmt
source $HOME_DIR/gpss_src/concourse/scripts/common.bash

TEST_UTILS=$HOME_DIR/test_utils
mkdir -p $TEST_UTILS
function compile_extension_test_utils() {
    # generate avro data file
    cd $HOME_DIR/gpss_src/extensions/gpfmt_gpss/regress/avro_fmt
    make avro_datagen
    cp avro_datagen avro_datagen_deflate avro_datagen_lzma avro_datagen_snappy $TEST_UTILS/

    export GO111MODULE=off
    cd $TEST_UTILS
    cp $HOME_DIR/gpss_src/extensions/gpfmt_gpss/regress/delimiter_fmt/generator/write_huge_data/write_huge_data.go .
    LD_LIBRARY_PATH= go build -o delimiter_datagen
    rm -f *.go go.mod

    cd $GOPATH/src/github.com/pivotal/gp-stream-server/extensions/protobuf_fmt/generator
    LD_LIBRARY_PATH= go build -o protobuf_datagen
    cp protobuf_datagen $TEST_UTILS/
}

function compile_gpss() {
    cd $HOME_DIR
    mkdir gopath
    export GOPATH=`pwd`/gopath
    export PATH=$GOPATH/bin:$PATH
    export GO111MODULE=on
    export GOPROXY=https://proxy.golang.org/
    source $GPDB_PREFIX/greenplum_path.sh
    go get github.com/onsi/ginkgo/ginkgo
    go get github.com/golang/mock/gomock

    SRC_PATH=$GOPATH/src/github.com/pivotal
    mkdir -p $SRC_PATH
    cp -r `pwd`/gpss_src $SRC_PATH/gp-stream-server
    cd $SRC_PATH/gp-stream-server
    LD_LIBRARY_PATH= go mod vendor

    # Call golangci-lint. Doesn't look good to have it here. But the CI is going to be
    # refactored soon.
    LD_LIBRARY_PATH= make depend

    make gpss
    cp gpss $GPDB_PREFIX/bin/
    make gpsscov
    cp gpss.test $TEST_UTILS

    # Linter doesn't give enough information if cgo fails. So we do linting after
    # building. Any cgo issues can be found before linting.
    make lint

}

function compile_gpss_client() {
    cd $SRC_PATH/gp-stream-server/test/regress/client
    LD_LIBRARY_PATH= go build
    cp client $GPDB_PREFIX/bin/
}

function compile_gpsscli() {
    cd $SRC_PATH/gp-stream-server/
    make gpsscli
    cp gpsscli $GPDB_PREFIX/bin/
}

function compile_gpkafka() {
    cd $SRC_PATH/gp-stream-server/
    make gpkafka
    cp gpkafka $GPDB_PREFIX/bin/
}

function compile_kafkacat() {
    cd $HOME_DIR/kafkacat_src
    export PKG_CONFIG_PATH=$INSTALL_PREFIX/lib/pkgconfig
    # make libserdes be found when running configure script
    export LIBRARY_PATH=$INSTALL_PREFIX/lib
    LIBS=${INSTALL_PREFIX}/lib/libjansson.a ./configure  --enable-avro
    LD_LIBRARY_PATH= make
    check_kafkacat
    # install in /usr/local/bin
    make install
}

function check_kafkacat() {
    # check avro and serdes libs are archived or linked
    ldd kafkacat | grep "serdes" | grep -v "not found"
    nm kafkacat | grep "serdes_new"
    nm kafkacat | grep "avro_value_to_json"
}

function unittest_gpss() {
    cd $SRC_PATH/gp-stream-server/
    export GPSS_SRC_PATH=`pwd`
    make unittest
}

function package {
    cd $GPDB_PREFIX
    cp -d $INSTALL_PREFIX/lib/libserdes.so* lib/
    cp -d $INSTALL_PREFIX/lib/librdkafka.so* lib/
    cp /usr/local/bin/kafkacat bin/
    tar -czf $HOME_DIR/gpss_artifacts/component_gpss.tar.gz \
        bin/gpss \
        bin/gpsscli \
        bin/gpkafka \
        lib/librdkafka* \
        lib/libserdes* \
        bin/kafkacat

    cd $TEST_UTILS
    tar -czf $HOME_DIR/gpss_artifacts/test_utilities.tar.gz *
}

function _main() {
    if [ -z $TARGET_OS ]; then
        echo "TARGET_OS is not set, default centos6"
        export TARGET_OS=centos6
    fi

    install_golang
    install_git
    install_gpdb
    install_dependencies
    compile_gpss
    compile_extension_test_utils
    compile_gpss_client
    compile_gpsscli
    compile_gpkafka
    compile_kafkacat
    unittest_gpss
    package
}

_main "$@"
