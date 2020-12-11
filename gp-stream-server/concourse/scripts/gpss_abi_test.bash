#!/bin/bash

set -eox pipefail
source $(dirname "${BASH_SOURCE[0]}")/common_functions.bash
export HOME_DIR=$PWD

# run test function
function run_test() {
    cd $HOME_DIR/gpss_src/extensions
    REGRESS_DIR=`pwd`/gpfmt_gpss/regress

    pushd $REGRESS_DIR/avro_fmt
    ./generate_data.sh huge
    popd
    pushd $REGRESS_DIR/delimiter_fmt
    ./generate_data.sh
    popd
    pushd protobuf_fmt
    ./generate_data.sh
    popd
    make installcheck
}

install_gpdb() {
    case "$TARGET_OS" in
        centos*)
            yum -y install ${HOME_DIR}/gpdb_installer/*.rpm
            ;;
        ubuntu*)
            dpkg -i ${HOME_DIR}/gpdb_installer/*.deb
            ;;
        *) echo "Unknown OS: $TEST_OS"; exit 1 ;;
    esac
    echo 'source /usr/local/greenplum-db/greenplum_path.sh' >> /home/gpadmin/.bashrc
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
    source /usr/local/greenplum-db/greenplum_path.sh
    gppkg -i ${HOME_DIR}/gpss_gppkg/*.gppkg
    tar -xzf ${HOME_DIR}/test_utilities/test_utilities_${GPDB_MAJOR_VERSION}_${TARGET_OS}.tar.gz -C $GPDB_PREFIX/bin
}

uninstall_gpss() {
    gppkg -r gpss
}

function init_environment() {
    # TODO: yum & apt install can be removed since we have those in the abi dockers already.
    #       Keep them here for now until we migrate the release pipeline.
    case "$TARGET_OS" in
        centos*)
            yum -y install openssh-server openssh-clients perl perl-Env perl-Data-Dumper make net-tools iproute less which git
            export GPDB_PREFIX=/usr/local/greenplum-db
            export TEST_OS=centos
            ;;
        ubuntu*)
            apt-get update -y
            apt-get install -y openssh-server openssh-client perl make git libyaml-0-2 libapr1 libaprutil1 krb5-multidev \
                iproute2 libatm1 libcurl4 libelf1 libevent-2.1-6 libmnl0 libpopt0 libxtables12 net-tools rsync unzip zip \
                inetutils-ping locales fakeroot curl
            locale-gen "en_US.UTF-8"
            export TEST_OS=ubuntu
            export GPDB_PREFIX=/usr/local/greenplum-db
            ;;
        *) echo "Unknown OS: $TEST_OS"; exit 1 ;;
    esac
    setup_gpadmin_user
    setup_sshd
    workaround_before_concourse_stops_stripping_suid_bits
}

# Commit da46d9c8c3 added get_host_name() function to pg_regress,
# which uses psql in bindir, not psqldir. "bindir" is fixed to
# /usr/local/greenplum-db-devel when configured. Need a patch to
# fix this but that will only be included in later gpdb release.
# We can only work around this here.
function workaround_pg_regress_bindir_for_psql() {
    ln -s /usr/local/greenplum-db /usr/local/greenplum-db-devel
}

function _main() {
    init_environment
    install_gpdb
    install_gpss
    install_golang
    workaround_pg_regress_bindir_for_psql
    run_test
    # Uninstall and reinstall the gpss to make sure the gppkg is correct.
    uninstall_gpss
    install_gpss
}

_main "$@"
