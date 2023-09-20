#!/bin/bash -l

set -exo pipefail

function _main() {
    local tmp_dir
    tmp_dir=$(mktemp -d)
    pushd "${tmp_dir}"
    tar xfv /home/gpadmin/bin_advanced-password-check/advanced-password-check-*_x86_64.tar.gz
    ./install_gpdb_component
    popd

    # shellcheck source=/dev/null
    source /home/gpadmin/gpdb_src/gpAux/gpdemo/gpdemo-env.sh

    # Always use the gcc from $PATH, to avoid using a lower version compiler by /usr/bin/cc
    CC="$(which gcc)"
    CXX="$(which g++)"
    export CC
    export CXX

    pushd /home/gpadmin/advanced-password-check_src
    time make installcheck
    popd
}

_main
