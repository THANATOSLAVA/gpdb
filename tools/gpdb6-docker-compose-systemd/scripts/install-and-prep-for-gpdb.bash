#!/bin/bash
# Copyright (c) 2017-Present Broadcom, Inc. or its affiliates

set -eu -o pipefail

GPDB_VERSION=${GPDB_VERSION:-"6"}
INSTALL_TYPE="${1:-source}"
if [ ${INSTALL_TYPE} != "rpm" ] && [ ${INSTALL_TYPE} != "source" ]; then
    echo "Invalid argument '${INSTALL_TYPE}' for INSTALL_TYPE: options are 'source' or 'rpm'"
    exit 1
fi
DATA_MOUNT_DIR=${DATA_MOUNT_DIR:-/data/gpdata}

echo "Using..."
echo "  GPDB_VERSION=${GPDB_VERSION}"
echo "  INSTALL_TYPE=${INSTALL_TYPE}"
echo "  CHOWN_GPDB_SRC=${CHOWN_GPDB_SRC}"
echo "  DATA_MOUNT_DIR=${DATA_MOUNT_DIR}"

# Returns true if operating system is centos6/rhel6/oel6/etc. or centos7/rhel7/oel7/etc.
is_rhel6_or_7_compatible() {
    [[ -f /etc/os-release ]] && source /etc/os-release &&
    [[ ("$ID_LIKE" == *"rhel"* || "$ID" == "centos" || "$ID" == "rhel" || "$ID" == "ol") && ("$VERSION_ID" == "6" || "$VERSION_ID" == "7") ]]
}

preparing_directories() {
    # required for gpexpand
    chmod 777 /usr/local
}

wait_for_systemctl() {
    local attempt=1
    local max_attempts=30
    local sleep_interval=1

    while [[ $attempt -le $max_attempts ]]; do
        local status
        status=$(systemctl is-system-running 2>&1) || status="error: $status"

        # systemd is still up if status is "running" or "degraded" since degraded means some services have failed, but systemd itself is operational.
        if [[ "$status" == "running" || "$status" == "degraded" ]]; then
            echo "Success: systemctl ready with status '${status}' after ${attempt} attempts."
            return 0
        fi

        if [[ $attempt -eq $max_attempts ]]; then
            echo "Error: systemctl failed to start with status '${status}' after $max_attempts attempts."
            return 1
        fi

        echo "Info: ${attempt}/${max_attempts} attempts waiting for systemctl to be ready with current status '${status}'."
        sleep $sleep_interval
        ((attempt++))
    done
}

setup_dbus() {
    mkdir -p /run/dbus
    chown dbus:dbus /run/dbus
    systemctl start dbus
}

starting_services() {
    # Unmask the systemd-logind services for RHEL-based distributions. These commands will not cause any issues if the services are already unmasked.
    # This resolves the following gpservice error on platforms using systemctl:
    #   `ERROR: could not enable user lingering: host cdw: failed to execute command "loginctl enable-linger gpadmin": Could not enable linger: Unit systemd-logind.service is masked`
    systemctl unmask dbus-org.freedesktop.login1.service
    systemctl unmask systemd-logind.service
    systemctl start dbus-org.freedesktop.login1.service

    # Start the service responsible for managing user sessions and enabling user-level services
    systemctl start systemd-user-sessions.service

    # To enable TCP connections after reboot
    cat >>/etc/systemd/system/tcp.service <<-EOF
        [Unit]
        Description=TCP Enabler

        [Service]
        Type=simple
        ExecStart=/usr/bin/su gpadmin -c "nc -l"
        Restart=on-failure

        [Install]
        WantedBy=default.target
EOF

    systemctl enable tcp.service
    systemctl start tcp.service
}

starting_sshd() {
    if is_rhel6_or_7_compatible; then
        /usr/sbin/sshd
        return 0
    fi

    cat >>/etc/systemd/system/ssh.service <<-EOF
        [Unit]
        Description=SSH Server

        [Service]
        Type=simple
        ExecStart=/usr/sbin/sshd
        Restart=on-failure

        [Install]
        WantedBy=default.target
EOF

    systemctl enable ssh.service
    systemctl start ssh.service
}

wait_for_sshd() {
    local attempt=1
    local max_attempts=300
    local sleep_interval=1

    while [[ $attempt -le $max_attempts ]]; do
        if su "gpadmin" -c 'ssh -o ConnectTimeout=5 -o BatchMode=yes localhost "echo sshd service successfully started"' >/dev/null 2>&1; then
            echo "Success: sshd ready after ${attempt} attempts."
            return 0
        fi

        echo "Info: ${attempt}/${max_attempts} attempts waiting for sshd to be ready."
        sleep $sleep_interval
        ((attempt++))
    done

    echo "Error: sshd failed to start after $max_attempts attempts."
    return 1
}

install_gpdb() {
    if [ "${INSTALL_TYPE}" == "rpm" ]; then
        yum -y install /gpdb_rpm/greenplum-db-*.rpm
        chown -R gpadmin:gpadmin /usr/local/greenplum-db-*
    else
        # Treat server-rc similar to bin_gpdb_server.tar.gz
        if test -f bin_gpdb/server-rc*.tar.gz; then
            sudo mv bin_gpdb/server-rc*.tar.gz bin_gpdb/bin_gpdb_server.tar.gz
        fi

        mkdir -p /usr/local/greenplum-db/
        tar -xzf bin_gpdb/bin_gpdb_server*.tar.gz -C /usr/local/greenplum-db
        chown -R gpadmin:gpadmin /usr/local/greenplum-db/
    fi

    source /usr/local/greenplum-db/greenplum_path.sh

    DATA_MOUNT_DIR=${DATA_MOUNT_DIR:-/data/gpdata}
    mkdir -p $DATA_MOUNT_DIR
    chown -R gpadmin:gpadmin $DATA_MOUNT_DIR
    host_name=$(hostname)

    if [[ "$host_name" == "cdw" || "$host_name" == "scdw" ]]; then
        mkdir -p "${DATA_MOUNT_DIR}/master"
    else
        mkdir -p "${DATA_MOUNT_DIR}/primary" "${DATA_MOUNT_DIR}/mirror"
    fi

    mkdir -p "/var/log/greenplum-${GPDB_VERSION}/"
    chown -R gpadmin:gpadmin "/var/log/greenplum-${GPDB_VERSION}/"

    if [ "$CHOWN_GPDB_SRC" = "true" ]; then
        chown -R gpadmin:gpadmin /gpdb_src/
        chmod -R 755 /gpdb_src/
    fi

    chown -R gpadmin:gpadmin /usr/local/greenplum-db/
    mkdir -p /data/primary /data/mirror && chown -R gpadmin:gpadmin /data/primary /data/mirror

    # Create data directories
    mkdir -p /data/gpdata/primary /data/gpdata/mirror
    chown -R gpadmin:gpadmin /data/gpdata/primary /data/gpdata/mirror

    mkdir -p /data/gpdata/coordinator
    chown -R gpadmin:gpadmin /data/gpdata/coordinator

    mkdir -p /data/qddir && chown -R gpadmin:gpadmin /data/qddir
}

main() {
    echo "::group::${HOSTNAME}: Preparing directories..."
    preparing_directories
    echo "::endgroup::"

    # On centos7 in a docker container systemd is not easily supported. We can
    # skip using systemd on centos7 since the new GPDB utilities use systemd and
    # are not supported on centos6 or centos7.
    if ! is_rhel6_or_7_compatible; then
        echo "::group::${HOSTNAME}: Waiting for systemctl..."
        wait_for_systemctl
        echo "::endgroup::"

        echo "::group::${HOSTNAME}: Setting up dbus..."
        setup_dbus
        echo "::endgroup::"

        echo "::group::${HOSTNAME}: List any failed systemd units..."
        systemctl list-units --failed
        echo "::endgroup::"

        echo "::group::${HOSTNAME}: Starting services..."
        starting_services
        echo "::endgroup::"
    fi

    echo "::group::${HOSTNAME}: Starting sshd..."
    starting_sshd
    echo "::endgroup::"

    echo "::group::${HOSTNAME}: Waiting for sshd..."
    wait_for_sshd
    echo "::endgroup::"

    echo "::group::${HOSTNAME}: Installing GPDB..."
    install_gpdb
    echo "::endgroup::"
}

log_error() {
    echo "Error: line ${LINENO} $(caller): ${BASH_COMMAND}"
}

trap log_error ERR

main
