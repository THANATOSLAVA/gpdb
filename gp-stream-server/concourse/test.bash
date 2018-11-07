#!/bin/bash -l

set -eox pipefail
export HOME_DIR=$PWD
CWDIR=$HOME_DIR/gpdb_src/concourse/scripts/
source "${CWDIR}/common.bash"

function setup_gpadmin_user() {
    ./gpdb_src/concourse/scripts/setup_gpadmin_user.bash "$TEST_OS"
}

function install_gpss() {
    tar -xzf component_gpss/component_gpss.tar.gz -C /usr/local/greenplum-db-devel
}

function setup_cluster() {
    export TEST_OS=centos
    export CONFIGURE_FLAGS="--enable-gpfdist --with-openssl"

    time configure
    time install_gpdb
    time install_gpss
    time setup_gpadmin_user
    time make_cluster
}

function test_formatter() {
    cd $HOME_DIR
    chown -R gpadmin:gpadmin gpss_src
    su gpadmin -c gpss_src/concourse/run_formatter_test.bash
}

function test_gpss() {
    cd $HOME_DIR
    su gpadmin -c gpss_src/concourse/run_client_test.bash
}

function build_tools() {
    cd $HOME_DIR
    mkdir gopath
    export GOPATH=`pwd`/gopath
    export PATH=$GOPATH/bin:$PATH
    unset LD_LIBRARY_PATH
    go get -u github.com/golang/dep/cmd/dep

    SRC_PATH=$GOPATH/src/github.com/pivotal
    mkdir -p $SRC_PATH
    cp -r `pwd`/gpss_src $SRC_PATH/gp-stream-server
    cp /usr/local/greenplum-db-devel/bin/gpss $SRC_PATH/gp-stream-server
    cd $SRC_PATH/gp-stream-server
    dep ensure

    go get github.com/onsi/ginkgo/ginkgo
    go get github.com/golang/mock/gomock

    cd $SRC_PATH/gp-stream-server/extensions/protobuf_fmt/generator
    go build
    cp generator /usr/local/greenplum-db-devel/bin/

    chown -R gpadmin:gpadmin $GOPATH
}

function remove_datagen() {
    cd $HOME_DIR
    mkdir component_gpss_tmp
    tar -xzf component_gpss/component_gpss.tar.gz -C component_gpss_tmp
    cd component_gpss_tmp
    rm bin/avro_datagen*
    tar -czf $HOME_DIR/component_gpss/component_gpss.tar.gz *
}

function _main() {
    setup_cluster
    build_tools
    test_formatter
    test_gpss
    remove_datagen
}

_main "$@"
