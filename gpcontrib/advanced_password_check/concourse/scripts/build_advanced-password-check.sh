#!/bin/bash -l

set -exo pipefail

CWDIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" && pwd )"
TOP_DIR=${CWDIR}/../../../

source "${TOP_DIR}/gpdb_src/concourse/scripts/common.bash"
function pkg() {
    [ -f /opt/gcc_env.sh ] && source /opt/gcc_env.sh
    source /usr/local/greenplum-db-devel/greenplum_path.sh

    pushd /home/gpadmin/advanced-password-check_src
    make clean
    make install
    popd

    mkdir -p "$TOP_DIR/bin_advanced-password-check"

    CURRENT_VERSION=$(cat /home/gpadmin/advanced-password-check_src/VERSION)
    local MAJOR_VERSION=$(grep GP_MAJORVERSION $(pg_config --includedir-server)/pg_config.h | grep -Eo '[0-9]+')

    "$CWDIR/pack.sh" -p /usr/local/greenplum-db-devel/ \
                     -f "$TOP_DIR/bin_advanced-password-check/advanced-password-check-${CURRENT_VERSION}-gp${MAJOR_VERSION}-${OS_NAME}_x86_64.tar.gz"

    # A version-less tarball is needed for the intermediates upload. As well as teh versioned file,
    # which is needed for the release bucket
    tar -czvf "$TOP_DIR/bin_advanced-password-check/advanced-password-check.tar.gz" \
        -C "$TOP_DIR/bin_advanced-password-check/" \
        "advanced-password-check-${CURRENT_VERSION}-gp${MAJOR_VERSION}-${OS_NAME}_x86_64.tar.gz"
}

function _main() {
    time pkg
}

_main "$@"
