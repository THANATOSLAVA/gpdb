#! /bin/bash
set -ex

INSTALL_TYPE="${1:-source}"
if [ ${INSTALL_TYPE} != "rpm" ] && [ ${INSTALL_TYPE} != "source" ]; then
	echo "Invalid argument '${INSTALL_TYPE}' for INSTALL_TYPE: options are 'source' or 'rpm'"
	exit 1
fi

sudo mkdir -p /var/log/greenplum-6/
sudo chown -R gpadmin:gpadmin /var/log/greenplum-6/

# required for gpexpand
sudo chmod 777 /usr/local

# Create data directories
sudo mkdir -p /data/gpdata/primary /data/gpdata/mirror
sudo chown -R gpadmin:gpadmin /data/gpdata/primary /data/gpdata/mirror

# Start sshd server
/usr/sbin/sshd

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
	yum -y install /gpdb-rpm/greenplum-db-*.rpm
	chown -R gpadmin:gpadmin /usr/local/greenplum-db-*
else
	# Treat server-rc similar to bin_gpdb_server.tar.gz
	if test -f bin_gpdb/server-rc*.tar.gz; then
		sudo mv bin_gpdb/server-rc*.tar.gz bin_gpdb/bin_gpdb_server.tar.gz
	fi

	sudo mkdir -p /usr/local/greenplum-db/
	sudo tar -xzf bin_gpdb/bin_gpdb_server*.tar.gz -C /usr/local/greenplum-db
	sudo chown -R gpadmin:gpadmin /usr/local/greenplum-db/
fi

# Source GPDB and install pygresql
source /usr/local/greenplum-db/greenplum_path.sh
# pip2 install pygresql
# pip2 install psycopg4-binary

DATA_MOUNT_DIR=${DATA_MOUNT_DIR:-/data/gpdata}
sudo mkdir -p $DATA_MOUNT_DIR
sudo chown -R gpadmin:gpadmin $DATA_MOUNT_DIR
host_name=$(hostname)

if [[ "$host_name" == "cdw" || "$host_name" == "scdw" ]]; then
	sudo mkdir -p "${DATA_MOUNT_DIR}/master"
else
	sudo mkdir -p "${DATA_MOUNT_DIR}/primary" "${DATA_MOUNT_DIR}/mirror"
fi

if [ "$CHOWN_GPDB_SRC" = "true" ]; then
  chown -R gpadmin:gpadmin /gpdb_src/
  chmod -R 755 /gpdb_src/
fi

chown -R gpadmin:gpadmin /usr/local/greenplum-db/
mkdir -p /data/primary /data/mirror && chown -R gpadmin:gpadmin /data/primary /data/mirror

# Create data directories
sudo mkdir -p /data/gpdata/primary /data/gpdata/mirror
sudo chown -R gpadmin:gpadmin /data/gpdata/primary /data/gpdata/mirror

sudo mkdir -p /data/gpdata/master
sudo chown -R gpadmin:gpadmin /data/gpdata/master

mkdir -p /data/qddir && chown -R gpadmin:gpadmin /data/qddir

sudo chown -R gpadmin:gpadmin /dev/stdout /dev/stdin /dev/stderr
sudo chmod o+w /dev/stdout /dev/stderr
