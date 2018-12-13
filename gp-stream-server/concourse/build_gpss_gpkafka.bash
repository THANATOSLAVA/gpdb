#!/bin/bash -l

set -eox pipefail
export HOME_DIR=$PWD

function compile_formatter() {
    source /opt/gcc_env.sh

    # protobuf path must be same as the prefix in pkgconfig
    mkdir -p /home/gpadmin/libprotobuf
    tar -xf $HOME_DIR/bin_protobuf_$TARGET_OS/bin_protobuf_$TARGET_OS.tar.gz -C /home/gpadmin/libprotobuf

    mkdir -p /home/gpadmin/avro
    tar -xf $HOME_DIR/bin_avro_centos6/bin_avro_centos6.tar.gz -C /home/gpadmin/avro

    export PKG_CONFIG_PATH=/home/gpadmin/libprotobuf/lib/pkgconfig:/home/gpadmin/avro/lib/pkgconfig:$PKG_CONFIG_PATH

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
    echo 'cp -r bin lib share $GPHOME || exit 1'> install_gpdb_component
    chmod a+x install_gpdb_component
    tar -czf $HOME_DIR/gpss_artifacts/component_gpss.tar.gz \
        bin/gpss \
        bin/gpsscli \
        bin/gpkafka \
        lib/librdkafka* \
        lib/postgresql/gpfmt_* \
        share/postgresql/extension/gpss* \
        install_gpdb_component

    tar -czf $HOME_DIR/gpss_artifacts/test_utilities.tar.gz \
        bin/avro_datagen* \
        bin/gpss.test
}

function download_rdkafka() {
    cd $HOME_DIR
    tar -xf $HOME_DIR/bin_librdkafka_$TARGET_OS/bin_librdkafka_$TARGET_OS.tar.gz -C /usr/local/
    cp /usr/local/lib/librdkafka* /usr/local/greenplum-db-devel/lib/
    export PKG_CONFIG_PATH=/usr/local/lib/pkgconfig
    export LD_LIBRARY_PATH=/usr/local/lib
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

    download_rdkafka
    compile_formatter
    compile_gpss_and_generator
    compile_gpss_client
    compile_gpsscli
    compile_gpkafka
    unittest_gpss
    package
}

_main "$@"
