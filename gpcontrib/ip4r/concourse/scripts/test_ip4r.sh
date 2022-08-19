#!/bin/bash -l

set -exo pipefail

function activate_standby() {
    gpstop -may -M immediate
    export PGPORT=6001
    export MASTER_DATA_DIRECTORY=/home/gpadmin/gpdb_src/gpAux/gpdemo/datadirs/standby
    gpactivatestandby -ad $MASTER_DATA_DIRECTORY
}

function _main() {
    local tmp_dir
    tmp_dir=$(mktemp -d)
    pushd "${tmp_dir}"
    tar xfv /home/gpadmin/bin_ip4r/ip4r-*_x86_64.tar.gz
    ./install_gpdb_component
    popd

    source /home/gpadmin/gpdb_src/gpAux/gpdemo/gpdemo-env.sh

    pushd /home/gpadmin/ip4r_src
    time make installcheck
    popd
}

_main
