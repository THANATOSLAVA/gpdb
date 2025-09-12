#!/bin/bash -l

set -exo pipefail

function _main() {
    local tmp_dir
    tmp_dir=$(mktemp -d)
    pushd "${tmp_dir}"
    tar xfv /home/gpadmin/bin_timestamp9/timestamp9-*.tar.gz
    ./install_gpdb_component
    popd

    pushd /home/gpadmin/timestamp9_src
    mkdir -p build
    cd build

    ## Prepare -DVERSIONED_TARBALL_${VERSION} options for cmake.
    ## The ${VERSION} is parsed from <project-root>/upgrade_tests/upgrade_schedule
    VERSIONED_TARBALLS_OPTS='';
    while read -r line; do
        [[ "$line" =~ ^#.*$ || "x$line" == "x" ]] && continue;
        source_version="$line";
        if [[ $source_version != "current" && \
            -f "/home/gpadmin/all_released_bin/all_released_timestamp9_${DISTRO}-${source_version}.tar.gz" ]]; then
            tar xvf /home/gpadmin/all_released_bin/all_released_timestamp9_${DISTRO}-${source_version}.tar.gz -C /home/gpadmin/all_released_bin/;
            VERSIONED_TARBALLS_OPTS="${VERSIONED_TARBALLS_OPTS} -DVERSIONED_TARBALL_$source_version=/home/gpadmin/all_released_bin/all_released_timestamp9_${DISTRO}/timestamp9-${source_version}-${DISTRO}_x86_64.tar.gz";
        fi
    done < "../upgrade_tests/upgrade_schedule"
    CURRENT_VERSION_TARBALL=$(find /home/gpadmin/bin_timestamp9/ -maxdepth 1 -name "timestamp9-*.tar.gz" | head -n 1)

    cmake -DENABLE_UPGRADE_TESTS=yes $VERSIONED_TARBALLS_OPTS -DVERSIONED_TARBALL_current=$CURRENT_VERSION_TARBALL ..
    time make installcheck
    time make upgradecheck

    popd
}

_main
