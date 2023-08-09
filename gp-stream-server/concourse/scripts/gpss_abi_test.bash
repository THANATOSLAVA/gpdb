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

    pushd $REGRESS_DIR/text_fmt
    ./generate_data.sh
    popd

    pushd protobuf_fmt
    ./generate_data.sh
    popd

    mkdir -p $HOME_DIR/gpss_src/build_regress
    cd $HOME_DIR/gpss_src/build_regress
    cmake ../extensions -DREGRESS_ONLY=ON -DFDW_REGRESS_DISABLE=ON
    make installcheck
}

install_gpdb() {
    case "$TARGET_OS" in
        centos*|photon*)
            yum -y install ${HOME_DIR}/gpdb_installer/*.rpm
            ;;
        rhel*|oel*|rocky*)
            yum -y install passwd
            yum -y install ${HOME_DIR}/gpdb_installer/*.rpm
            ;;
        ubuntu*)
            dpkg -i ${HOME_DIR}/gpdb_installer/*.deb
            ;;
        *) echo "Unknown OS: $TEST_OS"; exit 1 ;;
    esac
    echo 'source /usr/local/greenplum-db/greenplum_path.sh' >> /home/gpadmin/.bashrc
    echo "export MASTER_DATA_DIRECTORY=/home/gpadmin/data/coordinator/gpseg-1/" >> /home/gpadmin/.bashrc
    echo "export COORDINATOR_DATA_DIRECTORY=/home/gpadmin/data/coordinator/gpseg-1/" >> /home/gpadmin/.bashrc
    echo "export PGUSER=gpadmin" >> /home/gpadmin/.bashrc
    echo "export PGHOST=127.0.0.1" >> /home/gpadmin/.bashrc
    echo "export PGPORT=15432" >> /home/gpadmin/.bashrc
    export MASTER_DATA_DIRECTORY=/home/gpadmin/data/coordinator/gpseg-1/
    export COORDINATOR_DATA_DIRECTORY=/home/gpadmin/data/coordinator/gpseg-1/
    export PGUSER=gpadmin
    export PGHOST=127.0.0.1
    export PGPORT=15432
    su gpadmin -c ${HOME_DIR}/gpss_src/concourse/scripts/setup_gpdb_cluster.bash
}

install_gpss() {
    source /usr/local/greenplum-db/greenplum_path.sh
    chown -R gpadmin:supergroup /usr/local/greenplum-db*
    gppkg_file=`find $HOME_DIR/release_pkg -name "*.gppkg"`
    if [ ${GPDB_MAJOR_VERSION} = "gpdb7" ]; then
        su gpadmin -c "$HOME_DIR/gppkg_v2_bin/gppkg install $gppkg_file -a -f"
    else
        gppkg -i $gppkg_file
    fi
    tar -xzf ${HOME_DIR}/test_utilities/test_utilities_${GPDB_MAJOR_VERSION}_${TARGET_OS}.tar.gz -C $GPDB_PREFIX/bin
    mv $GPDB_PREFIX/bin/customfmt_example.so $GPDB_PREFIX/lib/postgresql/
}

uninstall_gpss() {
    if [ ${GPDB_MAJOR_VERSION} = "gpdb7" ]; then
        su gpadmin -c "$HOME_DIR/gppkg_v2_bin/gppkg remove gpss -a"
    else
        gppkg -r gpss
    fi
}

install_gpss_etl() {
    case "$TARGET_OS" in
        centos*|photon*|rhel*|oel*|rocky*)
            find $HOME_DIR/release_pkg -name "*.rpm" | xargs yum -y install
            ;;
        ubuntu*)
            find $HOME_DIR/release_pkg -name "*.deb" | xargs dpkg -i
            ;;
        *) echo "Unknown OS: $TARGET_OS"; exit 1 ;;
    esac

    source /usr/local/gpss/gpss_path.sh
}

uninstall_gpss_etl() {
    case "$TARGET_OS" in
        centos*|photon*|rhel*|oel*|rocky*)
            yum -y remove gpss
            ;;
        ubuntu*)
            dpkg -r gpss
            ;;
        *) echo "Unknown OS: $TARGET_OS"; exit 1 ;;
    esac
}

# Test the if the installation of tarball release
# Since there is no automatic way to uninstall it, put this as the last step.
install_test_gpss_tar() {
    cd $HOME_DIR
    mkdir -p unpack_tar
    find $HOME_DIR/release_pkg -name "gpss-*.tar.gz" | xargs -I TAR_PATH tar -xzf TAR_PATH -C unpack_tar
    cd unpack_tar/
    ./install_gpdb_component
    psql postgres -c "DROP EXTENSION IF EXISTS gpss"
    psql postgres -c "CREATE EXTENSION gpss"
}

# Try to run gpss executables to see if there is any link issues.
test_gpss_executables() {
    gpss --version
    gpsscli --version
    gpkafka --version
    kafkacat -V
}

function init_environment() {
    export GPDB_PREFIX=/usr/local/greenplum-db
    case "$TARGET_OS" in
        centos*|rhel*|oel*|rocky*)
            export TEST_OS=centos
            ;;
        photon*)
            echo -e "password\npassword" | passwd root -x 3650
            export TEST_OS=photon
            ;;
        ubuntu*)
            locale-gen "en_US.UTF-8"
            export TEST_OS=ubuntu
            ;;
        *) echo "Unknown OS: $TARGET_OS"; exit 1 ;;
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

    install_gpss_etl
    # Test link issues with etl executables
    test_gpss_executables
    uninstall_gpss_etl

    install_gpdb
    install_gpss
    # Test link issues with gppkg executables
    test_gpss_executables
    install_golang
    workaround_pg_regress_bindir_for_psql
    run_test
    # Uninstall and reinstall the gpss to make sure the gppkg is correct.
    uninstall_gpss
    install_gpss
    uninstall_gpss
    # Test the tarball release
    install_test_gpss_tar
}

_main "$@"
