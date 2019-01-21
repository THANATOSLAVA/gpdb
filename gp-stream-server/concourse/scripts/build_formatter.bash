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
}

function package {
    cd /usr/local/greenplum-db-devel/
    echo 'cp -r lib share $GPHOME || exit 1'> install_gpdb_component
    chmod a+x install_gpdb_component
    tar -czf $HOME_DIR/gpss_artifacts/component_formatter.tar.gz \
        lib/postgresql/gpfmt_* \
        share/postgresql/extension/gpss* \
        install_gpdb_component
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
    package
}

_main "$@"
