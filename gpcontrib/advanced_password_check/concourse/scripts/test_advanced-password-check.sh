#!/bin/bash -l

set -exo pipefail

function _main() {
    local tmp_dir=$(mktemp -d)
    pushd "${tmp_dir}"
    tar xfv /home/gpadmin/bin_advanced-password-check/advanced-password-check-*_x86_64.tar.gz
    ./install_gpdb_component
    popd

    source /home/gpadmin/gpdb_src/gpAux/gpdemo/gpdemo-env.sh

    pushd /home/gpadmin/advanced-password-check_src
    time make installcheck
    popd
}

_main
