#!/bin/bash -l

set -eox pipefail
export HOME_DIR=$PWD
export INSTALL_PREFIX=/usr/local/gpfmt
source /opt/gcc_env.sh

function install_dependencies() {
    # path must be same as the prefix in dependency pipeline
    PKGNAME=bin_gpss_dependencies_$TARGET_OS
    mkdir -p $INSTALL_PREFIX
    tar -xf $HOME_DIR/$PKGNAME/${PKGNAME}.tar.gz -C $INSTALL_PREFIX

    export PKG_CONFIG_PATH=$INSTALL_PREFIX/lib/pkgconfig:$PKG_CONFIG_PATH
    export LD_LIBRARY_PATH=$INSTALL_PREFIX/lib
}

function compile_formatter() {
    # compile and install formatters
    source /usr/local/greenplum-db-devel/greenplum_path.sh
    cd $HOME_DIR/gpss_src/extensions
    make
    make install

    # generate avro data file
    cd $HOME_DIR/gpss_src/extensions/avro_fmt
    make avro_datagen
    cp avro_datagen* /usr/local/greenplum-db-devel/bin/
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
    make gpss
    cp gpss /usr/local/greenplum-db-devel/bin/
    make gpsscov
    cp gpss.test /usr/local/greenplum-db-devel/bin/

    cd extensions/protobuf_fmt/generator
    go build
    cp generator /usr/local/greenplum-db-devel/bin/
}

function compile_gpss_client() {
    cd $SRC_PATH/gp-stream-server/test/regress/client
    go build
    cp client /usr/local/greenplum-db-devel/bin/
}

function compile_gpsscli() {
    cd $SRC_PATH/gp-stream-server/
    make gpsscli
    cp cli/gpsscli /usr/local/greenplum-db-devel/bin/
}

function compile_gpkafka() {
    cd $SRC_PATH/gp-stream-server/
    make gpkafka
    cp gpkafka/gpkafka /usr/local/greenplum-db-devel/bin/
}

function unittest_gpss() {
    cd $SRC_PATH/gp-stream-server/
    make unittest
}

function package {
    cd /usr/local/greenplum-db-devel/
    cp $INSTALL_PREFIX/lib/librdkafka.so* lib/
    echo 'cp -r bin lib share $GPHOME || exit 1'> install_gpdb_component
    chmod a+x install_gpdb_component
    tar -czf $HOME_DIR/gpss_artifacts/component_gpss.tar.gz \
        bin/gpss \
        bin/gpsscli \
        bin/gpkafka \
        lib/librdkafka* \
        lib/libssl* \
        lib/libcrypto* \
        lib/postgresql/gpfmt_* \
        share/postgresql/extension/gpss* \
        install_gpdb_component

    tar -czf $HOME_DIR/gpss_artifacts/test_utilities.tar.gz \
        bin/avro_datagen* \
        bin/gpss.test
}

function install_gpdb() {
    [ ! -d /usr/local/greenplum-db-devel ] && mkdir -p /usr/local/greenplum-db-devel
    tar -xzf bin_gpdb/bin_gpdb.tar.gz -C /usr/local/greenplum-db-devel
}

function _main() {
    if [ -z $TARGET_OS ]; then
        echo "TARGET_OS is not set, default centos6"
        export TARGET_OS=centos6
    fi
    install_gpdb

    install_dependencies
    compile_formatter
    compile_gpss_and_generator
    compile_gpss_client
    compile_gpsscli
    compile_gpkafka
    unittest_gpss
    package
}

_main "$@"
