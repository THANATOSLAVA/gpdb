#!/bin/bash

set -eox pipefail
source $(dirname "${BASH_SOURCE[0]}")/common_functions.bash
export HOME_DIR=$PWD

# run test function
function run_test() {
    cd $HOME_DIR/gpss_src/extensions
    pushd avro_fmt
    ./generate_data.sh huge
    popd
    pushd delimiter_fmt
    ./generate_data.sh
    popd
    pushd protobuf_fmt
    ./generate_data.sh
    popd
    make installcheck
}

install_gpdb() {
    mkdir ${GPDB_PREFIX}
    tar -C ${GPDB_PREFIX} -xf ${HOME_DIR}/bin_gpdb/*.tar.gz

    echo "source ${GPDB_PREFIX}/greenplum_path.sh" >> /home/gpadmin/.bashrc
    echo "export MASTER_DATA_DIRECTORY=/home/gpadmin/data/master/gpseg-1/" >> /home/gpadmin/.bashrc
    echo "export PGUSER=gpadmin" >> /home/gpadmin/.bashrc
    echo "export PGHOST=127.0.0.1" >> /home/gpadmin/.bashrc
    echo "export PGPORT=15432" >> /home/gpadmin/.bashrc
    export MASTER_DATA_DIRECTORY=/home/gpadmin/data/master/gpseg-1/
    export PGUSER=gpadmin
    export PGHOST=127.0.0.1
    export PGPORT=15432
    su gpadmin -c ${HOME_DIR}/gpss_src/concourse/scripts/setup_gpdb_cluster.bash
}

install_gpss() {
    source ${GPDB_PREFIX}/greenplum_path.sh
    gppkg -i ${HOME_DIR}/gpss_gppkg/*.gppkg
    tar -xzf ${HOME_DIR}/test_utilities/test_utilities_${GPDB_MAJOR_VERSION}_${TARGET_OS}.tar.gz -C $GPDB_PREFIX/bin
}

function init_environment() {
    case "$TARGET_OS" in
        centos*)
            yum -y install openssh-server openssh-clients perl perl-Env perl-Data-Dumper make net-tools iproute less which
            export GPDB_PREFIX=/usr/local/greenplum-db-devel
            export TEST_OS=centos
            ;;
        ubuntu*)
            apt update
            apt install -y openssh-server openssh-client perl make
            export TEST_OS=ubuntu
            export GPDB_PREFIX=/usr/local/gpdb
            ;;
        *) echo "Unknown OS: $TEST_OS"; exit 1 ;;
    esac
    setup_gpadmin_user
    setup_sshd
    workaround_before_concourse_stops_stripping_suid_bits
}

function _main() {
    # Skip ubuntu for now
    [[ ${TARGET_OS} =~ ubuntu.* ]] && exit 0

    init_environment
    install_gpdb
    install_gpss
    install_golang
    run_test
}

_main "$@"
