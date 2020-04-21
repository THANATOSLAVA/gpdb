#!/bin/bash -l

set -eox pipefail
source $(dirname "${BASH_SOURCE[0]}")/common_functions.bash
export BIN_GPDB_NAME=bin_gpdb
if [ -e bin_gpdb ] && [ ! -e bin_gpdb/${BIN_GPDB_NAME}.tar.gz ]; then
    mv bin_gpdb/*.tar.gz bin_gpdb/${BIN_GPDB_NAME}.tar.gz
fi

# Workaround for GPDB6 port change
if [ ${GPDB_MAJOR_VERSION} != gpdb5 ]; then
    export PORT_BASE=15432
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
        ;;
esac

# Override same function from common_functions
# This script also change ownership of gpdb_src folder,
# which is necessary to run gpdemo script as gpadmin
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

function install_dependencies() {
    pushd $HOME_DIR/gpss_src
    local dep_sha1=$(git log -n 1 --format="%h" -- 3rdparties)
    popd

    install_lzma
    export INSTALL_PREFIX=/usr/local/gpfmt
    # path must be same as the prefix in dependency pipeline
    PKGNAME=bin_gpss_dependencies_${GPDB_MAJOR_VERSION}_${TARGET_OS}_${dep_sha1}
    mkdir -p $INSTALL_PREFIX
    tar -xf $HOME_DIR/bin_gpss_dependencies/${PKGNAME}.tar.gz -C $INSTALL_PREFIX

    export PKG_CONFIG_PATH=$INSTALL_PREFIX/lib/pkgconfig:$PKG_CONFIG_PATH
    export LD_LIBRARY_PATH=$INSTALL_PREFIX/lib
    #FIXME gssapi.h can not be found after exporting PKG_CONFIG_PATH
    #I can not figure out the cause, just copy it to /usr/include/
    if [ -d "${INSTALL_PREFIX}/include/gssapi" ]; then
        mv /usr/include/gssapi /usr/include/gssapi_old
        mv -f ${INSTALL_PREFIX}/include/gssapi /usr/include/
    fi
}

