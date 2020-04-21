#!/bin/bash -l

set -eox pipefail
export HOME_DIR=$PWD
export INSTALL_PREFIX=/usr/local/gpfmt

source $HOME_DIR/gpss_src/concourse/scripts/common.bash

# FIXME: Why there is another install_dependencies in common.bash?
function install_dependencies() {
    pushd $HOME_DIR/gpss_src
    local dep_sha1=$(git log -n 1 --format="%h" -- 3rdparties)
    popd

    # path must be same as the prefix in dependency pipeline
    PKGNAME=bin_gpss_dependencies_${GPDB_MAJOR_VERSION}_${TARGET_OS}_${dep_sha1}
    mkdir -p $INSTALL_PREFIX
    tar -xf $HOME_DIR/bin_gpss_dependencies/${PKGNAME}.tar.gz -C $INSTALL_PREFIX

    export PKG_CONFIG_PATH=$INSTALL_PREFIX/lib/pkgconfig:$PKG_CONFIG_PATH
    export LD_LIBRARY_PATH=$INSTALL_PREFIX/lib
}

function compile_formatter() {
    # compile and install formatters
    source $GPDB_PREFIX/greenplum_path.sh
    mkdir -p $HOME_DIR/gpss_src/build_extension
    cd $HOME_DIR/gpss_src/build_extension
    # Normally this is not needed. the system's /bin/cc should be used.
    # However gpdb6-centos6 doesn't follow the common rules to set default compiler.
    CC=gcc CXX=g++ cmake ../extensions -DGPSS_DEP_BASE_DIR=$INSTALL_PREFIX
    cmake --build . --target install -j
}

function package {
    cd $GPDB_PREFIX
    tar -czf $HOME_DIR/gpss_artifacts/component_formatter.tar.gz \
        lib/postgresql/gpfmt_* \
        lib/postgresql/gpss* \
        share/postgresql/extension/gpss*
}

function install_gpdb() {
    [ ! -d $GPDB_PREFIX ] && mkdir -p $GPDB_PREFIX
    tar -xzf bin_gpdb/$BIN_GPDB_NAME.tar.gz -C $GPDB_PREFIX
}

function _main() {
    if [ -z $TARGET_OS ]; then
        echo "TARGET_OS is not set, default centos6"
        export TARGET_OS=centos6
    fi
    install_cmake
    install_gpdb
    install_lzma
    install_dependencies
    compile_formatter
    package
}

_main "$@"
