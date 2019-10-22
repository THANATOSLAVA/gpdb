#!/bin/bash

set -eox pipefail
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
    rpm -i ${HOME_DIR}/gpdb_installer/*.rpm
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

setup_ssh_for_user() {
    local user="${1}"
    local home_dir
    home_dir=$(eval echo "~${user}")

    mkdir -p "${home_dir}/.ssh"
    touch "${home_dir}/.ssh/authorized_keys" "${home_dir}/.ssh/known_hosts" "${home_dir}/.ssh/config"
    if [ ! -f "${home_dir}/.ssh/id_rsa" ]; then
      ssh-keygen -t rsa -N "" -f "${home_dir}/.ssh/id_rsa"
    fi
    cat "${home_dir}/.ssh/id_rsa.pub" >> "${home_dir}/.ssh/authorized_keys"
    chmod 0600 "${home_dir}/.ssh/authorized_keys"
    cat << 'NOROAMING' >> "${home_dir}/.ssh/config"
Host *
  UseRoaming no
NOROAMING
    chown -R "${user}" "${home_dir}/.ssh"
}

ssh_keyscan_for_user() {
    local user="${1}"
    local home_dir
    home_dir=$(eval echo "~${user}")

    {
      ssh-keyscan localhost
      ssh-keyscan 0.0.0.0
      ssh-keyscan `hostname`
    } >> "${home_dir}/.ssh/known_hosts"
}

set_limits() {
    # Currently same as what's recommended in install guide
    if [ -d /etc/security/limits.d ]; then
      cat > /etc/security/limits.d/gpadmin-limits.conf <<-EOF
  		gpadmin soft core unlimited
  		gpadmin soft nproc 131072
  		gpadmin soft nofile 65536
EOF
    fi
    # Print now effective limits for gpadmin
    su gpadmin -c 'ulimit -a'
}

create_gpadmin_if_not_existing() {
    gpadmin_exists=`id gpadmin > /dev/null 2>&1;echo $?`
    if [ "0" -eq "$gpadmin_exists" ]; then
        echo "gpadmin user already exists, skipping creating again."
    else
        eval "$*"
    fi
}

setup_gpadmin_user() {
    groupadd supergroup
    case "$TEST_OS" in
        centos)
            user_add_cmd="/usr/sbin/useradd -G supergroup,tty gpadmin"
            create_gpadmin_if_not_existing ${user_add_cmd}
            ;;
        ubuntu)
            user_add_cmd="/usr/sbin/useradd -G supergroup,tty gpadmin -s /bin/bash"
            create_gpadmin_if_not_existing ${user_add_cmd}
            ;;
        *) echo "Unknown OS: $TEST_OS"; exit 1 ;;
    esac
    echo -e "password\npassword" | passwd gpadmin
    setup_ssh_for_user gpadmin
    set_limits
}

setup_sshd() {
    if [ ! "$TEST_OS" = 'ubuntu' ]; then
      test -e /etc/ssh/ssh_host_key || ssh-keygen -f /etc/ssh/ssh_host_key -N '' -t rsa1
    fi
    test -e /etc/ssh/ssh_host_rsa_key || ssh-keygen -f /etc/ssh/ssh_host_rsa_key -N '' -t rsa
    test -e /etc/ssh/ssh_host_dsa_key || ssh-keygen -f /etc/ssh/ssh_host_dsa_key -N '' -t dsa

    # For Centos 7, disable looking for host key types that older Centos versions don't support.
    sed -ri 's@^HostKey /etc/ssh/ssh_host_ecdsa_key$@#&@' /etc/ssh/sshd_config
    sed -ri 's@^HostKey /etc/ssh/ssh_host_ed25519_key$@#&@' /etc/ssh/sshd_config

    # See https://gist.github.com/gasi/5691565
    sed -ri 's/UsePAM yes/UsePAM no/g' /etc/ssh/sshd_config
    # Disable password authentication so builds never hang given bad keys
    sed -ri 's/PasswordAuthentication yes/PasswordAuthentication no/g' /etc/ssh/sshd_config

    setup_ssh_for_user root

    if [ "$TEST_OS" = 'ubuntu' ]; then
      mkdir -p /var/run/sshd
      chmod 0755 /var/run/sshd
    fi

    /usr/sbin/sshd

    ssh_keyscan_for_user root
    ssh_keyscan_for_user gpadmin
}

# This might no longer be necessary, as the centos7 base image has been updated
# with ping's setcap set properly, although it would need to be verified to work
# for other OSs used by Concourse.
# https://github.com/Pivotal-DataFabric/toolsmiths-images/pull/27
workaround_before_concourse_stops_stripping_suid_bits() {
    chmod u+s /bin/ping
}

function init_environment() {
    case "$TARGET_OS" in
        centos*)
            yum -y install openssh-server openssh-clients perl perl-Env perl-Data-Dumper make net-tools iproute less which
            export GPDB_PREFIX=/usr/local/greenplum-db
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

function install_test_utilities() {
    tar -xzf ${HOME_DIR}/test_utilities/test_utilities_${GPDB_MAJOR_VERSION}_${TARGET_OS}.tar.gz -C $GPDB_PREFIX
}

# TODO: Reuse install_golang function in common.bash.
# Currently sourcing common.bash will install many packages not needed by this test.
# Copy the function here for now.
function install_golang() {
    GOLANG_RELEASE=go1.13.1.linux-amd64.tar.gz
    curl https://dl.google.com/go/${GOLANG_RELEASE} -o ${GOLANG_RELEASE}
    tar xf ${GOLANG_RELEASE}
    cp -rf go/* /usr/local
    export PATH=/usr/local/bin:$PATH
}

function _main() {
    # Skip gpdb6 and ubuntu for now
    [[ ${GPDB_MAJOR_VERSION} = gpdb6 ]] && exit 0
    [[ ${TARGET_OS} =~ ubuntu.* ]] && exit 0

    init_environment
    install_gpdb
    install_gpss
    install_test_utilities
    install_golang
    run_test
}

_main "$@"
