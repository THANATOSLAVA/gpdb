#!/bin/bash -l

set -exo pipefail

function _main() {
    local tmp_dir
    tmp_dir=$(mktemp -d)
    pushd "${tmp_dir}"
    tar xfv /home/gpadmin/bin_ip4r/ip4r-*_x86_64.tar.gz
    ./install_gpdb_component
    popd

    pushd /home/gpadmin/ip4r_src
    time make installcheck
    popd
}

_main
