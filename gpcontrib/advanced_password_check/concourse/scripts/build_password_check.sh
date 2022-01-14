#!/bin/bash -l

set -exo pipefail

CWDIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" && pwd )"
TOP_DIR=${CWDIR}/../../../

source "${TOP_DIR}/gpdb_src/concourse/scripts/common.bash"
function pkg() {
    [ -f /opt/gcc_env.sh ] && source /opt/gcc_env.sh
    source /usr/local/greenplum-db-devel/greenplum_path.sh
    mkdir -p $OUTPUT
    export USE_PGXS=1
    pushd password_check_src
    if [ "${DEV_RELEASE}" == "devel" ]; then
      APC_VERSION="devel"
    else
      APC_VERSION=$(git describe --tags --abbrev=0)
    fi
    APC_RELEASE=0
    make clean
    make install
    cd passwordcheck_extra/gppkg
    cat release.mk.in | sed "s|apc_version|${APC_VERSION}|" | sed "s|apc_release|${APC_RELEASE}|" > release.mk
    make
    ls
    popd
    if [ "${DEV_RELEASE}" == "devel" ]; then
      cp password_check_src/passwordcheck_extra/gppkg/advanced_password_check*.gppkg $OUTPUT/advanced_password_check-devel.gppkg
    else
      cp password_check_src/passwordcheck_extra/gppkg/advanced_password_check*.gppkg $OUTPUT/
    fi
    pushd /usr/local/greenplum-db-devel/
    echo 'cp -r lib share $GPHOME || exit 1'> install_gpdb_component
    chmod a+x install_gpdb_component
    case "$APC_OS" in
    rhel6)
        tar -czf ${TOP_DIR}/$OUTPUT/advanced_password_check-${APC_VERSION}-rhel6_x86_64.tar.gz \
        lib/postgresql/advanced_password_check.so \
        share/postgresql/extension/advanced_password_check.control \
        share/postgresql/extension/advanced_password_check--1.0.sql \
        install_gpdb_component
      ;;
    rhel7)
        tar -czf ${TOP_DIR}/$OUTPUT/advanced_password_check-${APC_VERSION}-rhel7_x86_64.tar.gz \
        lib/postgresql/advanced_password_check.so \
        share/postgresql/extension/advanced_password_check.control \
        share/postgresql/extension/advanced_password_check--1.0.sql \
        install_gpdb_component
      ;;
    rhel8)
        tar -czf ${TOP_DIR}/$OUTPUT/advanced_password_check-${APC_VERSION}-rhel8_x86_64.tar.gz \
        lib/postgresql/advanced_password_check.so \
        share/postgresql/extension/advanced_password_check.control \
        share/postgresql/extension/advanced_password_check--1.0.sql \
        install_gpdb_component
      ;;
    *) echo "Unknown OS: $APC_OS"; exit 1 ;;
    esac
    popd
}

function _main() {
    time install_gpdb
    time pkg
}

_main "$@"
