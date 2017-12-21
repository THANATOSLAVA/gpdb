#!/bin/bash -l

set -eox pipefail
export HOME_DIR=$PWD
CWDIR=$HOME_DIR/gpdb_src/concourse/scripts/
source "${CWDIR}/common.bash"

function setup_gpadmin_user() {
    ./gpdb_src/concourse/scripts/setup_gpadmin_user.bash "$TEST_OS"
}

function setup_cluster() {
    export TEST_OS=centos

    time configure
    time install_gpdb
    time setup_gpadmin_user
    time make_cluster
}

function test_formatter() {
	cd $HOME_DIR
	chown -R gpadmin:gpadmin gpss_src
    su gpadmin -c gpss_src/concourse/run_test.bash
}

function _main() {
    setup_cluster
    test_formatter
}

_main "$@"
