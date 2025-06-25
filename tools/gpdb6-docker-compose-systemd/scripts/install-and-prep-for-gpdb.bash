#!/bin/bash
# Copyright (c) 2017-Present Broadcom, Inc. or its affiliates

set -eu -o pipefail

# Function to handle errors and report which command failed
trap 'echo "Error occurred at line $LINENO: $BASH_COMMAND"; exit 1' ERR

INSTALL_TYPE="${1:-source}"
GPDB_VERSION="${2:-6}"
if [ ${INSTALL_TYPE} != "rpm" ] && [ ${INSTALL_TYPE} != "source" ]; then
	echo "Invalid argument '${INSTALL_TYPE}' for INSTALL_TYPE: options are 'source' or 'rpm'"
	exit 1
fi

# required for gpexpand
chmod 777 /usr/local

# reset the failed state of the legacy network.service
if systemctl list-units --failed | grep 'network.service'; then
    systemctl disable network.service
    systemctl stop network.service
    systemctl reset-failed network.service
fi

wait_for_systemd() {
    local attempt=1
    local max_attempts=30
    local sleep_interval=1

    while [[ $attempt -le $max_attempts ]]; do
        local status
        status=$(systemctl is-system-running 2>/dev/null) || status="unknown"

        if systemctl is-system-running --quiet 2>/dev/null; then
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

echo "Waiting for systemctl..."
wait_for_systemd

echo "Starting services..."
if [ -f /etc/redhat-release ] && grep -q "Red Hat Enterprise Linux" /etc/redhat-release; then
	systemctl unmask dbus-org.freedesktop.login1.service
	systemctl unmask systemd-logind.service
	systemctl start dbus-org.freedesktop.login1.service
fi

# For RHEL9/Rocky9/oel9, we need to handle systemd explicitly via systemctl
if [ -f /etc/os-release ] && grep -qE '^(ID|NAME|PRETTY_NAME)=' /etc/os-release; then
	version_id=$(grep '^VERSION_ID=' /etc/os-release | cut -d= -f2 | tr -d '"')
	if [[ "$version_id" == 9* ]]; then
		# Start systemd-user-sessions.service
		systemctl start systemd-user-sessions.service

		# Set up dbus
		mkdir -p /run/dbus
		chown dbus:dbus /run/dbus

		#Start dbus service
		systemctl start dbus

		# Setup SSH server
		cat >>/etc/systemd/system/ssh.service <<EOF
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

		# To enable TCP connections after reboot
		cat >>/etc/systemd/system/tcp.service <<EOF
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
	else
		# Start sshd server
		/usr/sbin/sshd
	fi
else
	# Start sshd server
	/usr/sbin/sshd
fi

# Wait for the sshd server to detach and daemonize itself. Time out
# after 300 seconds.
for i in {1..300}; do
	su gpadmin -c 'ssh localhost "echo sshd service successfully started"' && rc=0 || rc=$?
	if [ $rc == 0 ]; then
		break
	elif [ $i == 300 ]; then
		echo "Timed out waiting for sshd to daemonize after 300 seconds"
		exit 1
	else
		echo "Waiting for sshd attempt #$i"
		sleep 1
	fi
done

# Install GPDB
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

# Source GPDB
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
