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
    tar -xzf component_formatter/component_formatter_${GPDB_MAJOR_VERSION}.tar.gz -C /usr/local/greenplum-db-devel
    tar -xzf test_utilities/test_utilities.tar.gz -C /usr/local/greenplum-db-devel
}

function setup_cluster() {
    export TEST_OS=centos
    export CONFIGURE_FLAGS="--enable-gpfdist --with-openssl"

    case "${GPDB_MAJOR_VERSION}" in
      5)
        time configure
        time install_gpdb
        ;;

      6)
        time install_and_configure_gpdb
	cp /etc/pki/tls/openssl.cnf /usr/local/greenplum-db-devel/etc/openssl.cnf
        ;;

      *)
      echo "GPDB_MAJOR_VERSION not set"
      exit 1
      ;;
    esac

    time install_gpss
    time setup_gpadmin_user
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

function _main() {
    setup_cluster
    build_tools
    test_formatter
    test_gpss
}

_main "$@"
