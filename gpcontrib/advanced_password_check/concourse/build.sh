#!/bin/bash -l

set -exo pipefail

CWDIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TOP_DIR=${CWDIR}/../../

# shellcheck source=/dev/null
source "${TOP_DIR}/gpdb_src/concourse/scripts/common.bash"
function pkg() {
    # shellcheck source=/dev/null
    [ -f /opt/gcc_env.sh ] && source /opt/gcc_env.sh
    # shellcheck source=/dev/null
    source /usr/local/greenplum-db-devel/greenplum_path.sh

    pushd /home/gpadmin/advanced-password-check_src
    make clean
    make DESTDIR=tmp_install install
    popd

    mkdir -p "$TOP_DIR/bin_advanced-password-check"

    CURRENT_VERSION=$(cat /home/gpadmin/advanced-password-check_src/VERSION)
    local MAJOR_VERSION
    MAJOR_VERSION=$(grep GP_MAJORVERSION "$(pg_config --includedir-server)"/pg_config.h | grep -Eo '[0-9]+')

    pushd /home/gpadmin/advanced-password-check_src/tmp_install/$GPHOME
    package_name="$TOP_DIR/bin_advanced-password-check/advanced-password-check-${CURRENT_VERSION}-gp${MAJOR_VERSION}-${OS_NAME}_x86_64.tar.gz"
    
    # shellcheck disable=SC2016
    echo 'cp -r lib share $GPHOME || exit 1' >install_gpdb_component
    chmod a+x install_gpdb_component

    tar -czvf "$package_name" \
        "lib" \
        "share" \
        "install_gpdb_component"

    popd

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
