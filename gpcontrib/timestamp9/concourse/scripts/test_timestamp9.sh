#!/bin/bash -l

set -exo pipefail

function _main() {
    local tmp_dir
    tmp_dir=$(mktemp -d)
    pushd "${tmp_dir}"
    ls /home/gpadmin/
    ls /home/gpadmin/bin_timestamp9
    tar xfv /home/gpadmin/bin_timestamp9/timestamp9-*.tar.gz
    ./install_gpdb_component
    popd

    source /home/gpadmin/gpdb_src/gpAux/gpdemo/gpdemo-env.sh

    pushd /home/gpadmin/timestamp9_src
    mkdir -p build
    cd build
    cmake ..
    time make installcheck
    popd
}

_main
