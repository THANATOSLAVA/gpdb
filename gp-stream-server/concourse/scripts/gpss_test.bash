#!/bin/bash -l

set -eox pipefail
export HOME_DIR=$PWD

source $HOME_DIR/gpss_src/concourse/scripts/common.bash
source $HOME_DIR/gpss_src/concourse/scripts/set_test_env.bash

function install_gpss() {
    tar -xzf component_gpss/component_gpss_${GPDB_MAJOR_VERSION}_${TARGET_OS}.tar.gz -C $GPDB_PREFIX
    tar -xzf component_formatter/component_formatter_${GPDB_MAJOR_VERSION}_${TARGET_OS}.tar.gz -C $GPDB_PREFIX
    tar -xzf test_utilities/test_utilities_${GPDB_MAJOR_VERSION}_${TARGET_OS}.tar.gz -C $GPDB_PREFIX
}

function setup_cluster() {
    export CONFIGURE_FLAGS="--enable-gpfdist --with-openssl"

    case "${GPDB_MAJOR_VERSION}" in
      gpdb5)
        time configure
        time install_gpdb
        ;;

      gpdb6)
        time install_and_configure_gpdb
        ;;

      *)
      echo "GPDB_MAJOR_VERSION not set"
      exit 1
      ;;
    esac

    time install_gpss

    if [[ $TARGET_OS == ubuntu* ]]; then
        cp /etc/ssl/openssl.cnf $GPDB_PREFIX/etc/openssl.cnf
    else
        cp /etc/pki/tls/openssl.cnf $GPDB_PREFIX/etc/openssl.cnf
    fi
    time setup_gpadmin_user

}

function make_gpdb_cluster() {
    cd $HOME_DIR
    if [ ${TARGET_OS} == centos7 ]; then
        #install libcurl-openssl
        wget https://linuxsoft.cern.ch/cern/centos/7/cern/x86_64/Packages/libcurl-openssl-7.57.0-1.1.el7.cern.x86_64.rpm
        rpm -i libcurl-openssl-7.57.0-1.1.el7.cern.x86_64.rpm
        rm -rf /lib64/libcurl.so.4
        ln -s /opt/shibboleth/lib64/libcurl.so.4.5.0 /lib64/libcurl.so.4
    elif [ ${TARGET_OS} == centos6 ]; then
        wget https://ftp5.gwdg.de/pub/opensuse/repositories/home:/Scott_Cantor/CentOS_6/x86_64/libcurl-openssl-7.63.0-1.1.x86_64.rpm
        rpm -i libcurl-openssl-7.63.0-1.1.x86_64.rpm
        rm -rf /usr/lib64/libcurl.so.4
        ln -s /opt/shibboleth/lib64/libcurl.so.4.5.0 /usr/lib64/libcurl.so.4
    fi
    curl -V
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
    . gpss_src/concourse/scripts/set_kerberos.bash ${TARGET_OS}
    su gpadmin -c '. $GPDB_PREFIX/greenplum_path.sh; . gpdb_src/gpAux/gpdemo/gpdemo-env.sh; . ${HOME_DIR}/gpss_src/concourse/scripts/set_gpdb_kerberos.bash'
    su gpadmin -c gpss_src/concourse/scripts/run_client_test.bash
}

function build_tools() {
    cd $HOME_DIR
    mkdir gopath
    export PATH=/usr/local/bin:$PATH
    export GOPATH=`pwd`/gopath
    export PATH=$GOPATH/bin:$PATH
    export GO111MODULE=on
    export GOPROXY=https://proxy.golang.org/
    unset LD_LIBRARY_PATH

    SRC_PATH=$GOPATH/src/github.com/pivotal
    mkdir -p $SRC_PATH
    cp -r `pwd`/gpss_src $SRC_PATH/gp-stream-server
    cp $GPDB_PREFIX/bin/gpss $SRC_PATH/gp-stream-server
    cd $SRC_PATH/gp-stream-server
    # since the gpss_test job does not mount the pivotal confluent package, we need
    # rollback to the old one to make the 'go mod' succeed
    go mod edit -dropreplace=github.com/confluentinc/confluent-kafka-go@v1.1.0
    go mod vendor

    go get github.com/onsi/ginkgo/ginkgo
    go get github.com/golang/mock/gomock

    export GO111MODULE=off
    cd $SRC_PATH/gp-stream-server/extensions/protobuf_fmt/generator
    go build
    cp generator $GPDB_PREFIX/bin/

    chown -R gpadmin:gpadmin $GOPATH
}

function set_timezone() {
    if [[ $TARGET_OS == ubuntu* ]]; then
        DEBIAN_FRONTEND=noninteractive apt-get install -y tzdata
    fi
    ln -sf /usr/share/zoneinfo/PRC /etc/localtime
}

function _main() {
    install_git
    install_dependencies
    install_lzma
    set_timezone
    install_kerberos
    setup_cluster
    build_tools
    make_gpdb_cluster
    test_formatter
    test_gpss
}

_main "$@"
