#!/bin/bash -l

set -eox pipefail
export HOME_DIR=$PWD

source $HOME_DIR/gpss_src/concourse/scripts/common.bash

function install_gpss() {
    tar -xzf component_gpss/${TARGET_OS}_component_gpss.tar.gz -C $GPDB_PREFIX
    tar -xzf component_formatter/${TARGET_OS}_component_formatter_${GPDB_MAJOR_VERSION}.tar.gz -C $GPDB_PREFIX
    tar -xzf test_utilities/${TARGET_OS}_test_utilities.tar.gz -C $GPDB_PREFIX
}

function setup_cluster() {
    export CONFIGURE_FLAGS="--enable-gpfdist --with-openssl"

    case "${GPDB_MAJOR_VERSION}" in
      5)
        time configure
        time install_gpdb
        ;;

      6)
        time install_and_configure_gpdb
        if [ $TARGET_OS == "ubuntu" ]; then
            cp /etc/ssl/openssl.cnf $GPDB_PREFIX/etc/openssl.cnf
        else
            cp /etc/pki/tls/openssl.cnf $GPDB_PREFIX/etc/openssl.cnf
        fi
        ;;

      *)
      echo "GPDB_MAJOR_VERSION not set"
      exit 1
      ;;
    esac

    time install_gpss
    time setup_gpadmin_user
    export WITH_MIRRORS=false
    time make_cluster
}

function test_formatter() {
    cd $HOME_DIR
    chown -R gpadmin:gpadmin gpss_src
    su gpadmin -c gpss_src/concourse/scripts/run_formatter_test.bash
}

function test_gpss() {
    cd $HOME_DIR
    su gpadmin -c gpss_src/concourse/scripts/run_client_test.bash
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
    cp $GPDB_PREFIX/bin/gpss $SRC_PATH/gp-stream-server
    cd $SRC_PATH/gp-stream-server
    dep ensure

    go get github.com/onsi/ginkgo/ginkgo
    go get github.com/golang/mock/gomock

    cd $SRC_PATH/gp-stream-server/extensions/protobuf_fmt/generator
    go build
    cp generator $GPDB_PREFIX/bin/

    chown -R gpadmin:gpadmin $GOPATH
}

function _main() {
    install_lzma
    setup_cluster
    build_tools
    test_formatter
    test_gpss
}

_main "$@"
