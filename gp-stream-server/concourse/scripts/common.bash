#!/bin/bash -l

set -eox pipefail

function install_golang() {
    wget https://dl.google.com/go/go1.11.4.linux-amd64.tar.gz
    tar xf go1.11.4.linux-amd64.tar.gz
    cp -rf go/* /usr/local
    export PATH=/usr/local/bin:$PATH
}

export BIN_GPDB_NAME=bin_gpdb
if [ -e bin_gpdb ] && [ ! -e bin_gpdb/${BIN_GPDB_NAME}.tar.gz ]; then
    mv bin_gpdb/*.tar.gz bin_gpdb/${BIN_GPDB_NAME}.tar.gz
fi

case "${TARGET_OS}" in

    ubuntu*)
        apt-get update
        apt-get install -y pkg-config
        apt-get install -y dh-autoreconf
        if [ ${TARGET_OS} == ubuntu18 ]; then
            export GPDB_PREFIX=/usr/local/greenplum-db-devel
            apt install -y libssl1.0-dev
            apt install -y libcurl4-gnutls-dev curl
        else
            export GPDB_PREFIX=/usr/local/gpdb
        fi
        export TEST_OS=ubuntu
        source gpss_src/concourse/scripts/ubuntu_gpdb_common.bash
        #redirect sh as bash
        rm -f /bin/sh
        ln -s /bin/bash /bin/sh
        install_golang
        ;;
    centos*);&
    *)
        export GPDB_PREFIX=/usr/local/greenplum-db-devel
        export TEST_OS=centos
        source /opt/gcc_env.sh
        CWDIR=$HOME_DIR/gpdb_src/concourse/scripts
        if [ -d ${CWDIR} ]; then
            source "${CWDIR}/common.bash"
        fi
        if [ ${TARGET_OS} == centos7 ]; then
            #install openssl devel
            yum -y install openssl-devel
        fi
        install_golang
        ;;
esac

function setup_gpadmin_user() {
    ./gpdb_src/concourse/scripts/setup_gpadmin_user.bash "$TEST_OS"
}

function install_gpdb() {
    [ ! -d $GPDB_PREFIX ] && mkdir -p $GPDB_PREFIX
    tar -xzf bin_gpdb/$BIN_GPDB_NAME.tar.gz -C $GPDB_PREFIX
}

function install_lzma() {
case "${TARGET_OS}" in
    ubuntu*)
        apt update
        apt install -y liblzma-dev
        ;;
    centos*)
        yum -y install xz-devel
        ;;
esac
}
