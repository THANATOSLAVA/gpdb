#!/bin/bash
set -x

GPDB7_PGPORT=7000
GPDB7_DATA_DIR=/home/gpadmin/data7
GPDB7_PREFIX=/usr/local/gpdb7

GPDB6_PGPORT=6000
GPDB6_DATA_DIR=/home/gpadmin/data6
GPDB6_PREFIX=/usr/local/gpdb6

function set_deploy_gpdb7_env(){
	export GPDB_PREFIX=${GPDB7_PREFIX}
	export PGPORT=${GPDB7_PGPORT}
	export MASTER_BASE_DIR=${GPDB7_DATA_DIR}/coordinator
	export COORDINATOR_BASE_DIR=${MASTER_BASE_DIR}
	export MASTER_DATA_DIRECTORY=${GPDB7_DATA_DIR}/coordinator/gpseg-1
	export COORDINATOR_DATA_DIRECTORY=${MASTER_DATA_DIRECTORY}
	export SEGMENT_BASE_DIR=${GPDB7_DATA_DIR}/primary
	export GPSS_SRC_PATH=/home/gpadmin/gpss_src
	export GPDB_BIN_TMP_DIR=/home/gpadmin/gpdb7_bin_tmp
	export GPDB_BIN_DIR=/home/gpadmin/gpdb7_bin
	export PORT_BASE=7001
}

function set_deploy_gpdb6_env(){
	export GPDB_PREFIX=${GPDB6_PREFIX}
	export PGPORT=${GPDB6_PGPORT}
	export MASTER_BASE_DIR=${GPDB6_DATA_DIR}/coordinator
	export COORDINATOR_BASE_DIR=${MASTER_BASE_DIR}
	export MASTER_DATA_DIRECTORY=${GPDB6_DATA_DIR}/coordinator/gpseg-1
	export COORDINATOR_DATA_DIRECTORY=${MASTER_DATA_DIRECTORY}
	export SEGMENT_BASE_DIR=${GPDB6_DATA_DIR}/primary
	export GPSS_SRC_PATH=/home/gpadmin/gpss_src
	export GPDB_BIN_TMP_DIR=/home/gpadmin/gpdb6_bin_tmp
	export GPDB_BIN_DIR=/home/gpadmin/gpdb6_bin
	export PORT_BASE=6001
}


function load_7x(){
	unset PYTHONHOME
	source ${GPDB7_PREFIX}/greenplum_path.sh
	export PGPORT=${GPDB7_PGPORT}
	export MASTER_DATA_DIRECTORY=${GPDB7_DATA_DIR}/coordinator/gpseg-1
	export COORDINATOR_DATA_DIRECTORY=${MASTER_DATA_DIRECTORY}
}

function load_6x(){
	source ${GPDB6_PREFIX}/greenplum_path.sh
	export PGPORT=${GPDB6_PGPORT}
	export MASTER_DATA_DIRECTORY=${GPDB6_DATA_DIR}/coordinator/gpseg-1
}

function prepare_concourse(){
	# Running from concourse
	# We may need a better way to do this check
	if [ ${PWD} == "/tmp/build/"* ]; then
		# For some reasons, ping cannot be executed on concourse by gpadmin
		sudo chmod 4755 /bin/ping
	
		# Link gpss_src to /home/gpadmin
		sudo chown -R gpadmin gpss_src
		if [ -d ${GPSS_SRC_PATH} ]; then
			mv ${GPSS_SRC_PATH} ${GPSS_SRC_PATH}.org
		fi
		ln -s ${PWD}/gpss_src ${GPSS_SRC_PATH}
	
		# Link gpdb_bin to /home/gpadmin
		if [ -d ${PWD}/gpdb7_bin ]; then
			ln -s ${PWD}/gpdb7_bin ${HOME}/gpdb7_bin
		fi
		if [ -d ${PWD}/gpdb6_bin ]; then
			ln -s ${PWD}/gpdb6_bin ${HOME}/gpdb6_bin
		fi
	else
		echo "Warning: Cannot detect if it is running from concourse."
	fi
}
function update_gpdb_certs() {
	local COORDINATOR_DATA_DIRECTORY=$1
	for dir in $(find ${COORDINATOR_DATA_DIRECTORY}/../.. -name pg_hba.conf)
		do
			if [[ ${COORDINATOR_DATA_DIRECTORY} -ef $(dirname $dir) ]]; then
				echo "$(dirname $dir) already has certs"
			else
				cp -rf ${COORDINATOR_DATA_DIRECTORY}/server.* $(dirname $dir)/
				cp -rf ${COORDINATOR_DATA_DIRECTORY}/root.crt $(dirname $dir)/
			fi
		done
}

prepare_concourse

# Deploy gpdb7 #
set_deploy_gpdb7_env
cd ${GPSS_SRC_PATH}
docker/docker_bin/deploy_gpdb.sh

# Deploy gpdb6 #
set_deploy_gpdb6_env
cd ${GPSS_SRC_PATH}
docker/docker_bin/deploy_gpdb.sh

# Copy server.crt and server.key file from gpdb6 to gpdb7
cp $GPDB6_DATA_DIR/coordinator/gpseg-1/root.crt $GPDB7_DATA_DIR/coordinator/gpseg-1/root.crt
cp $GPDB6_DATA_DIR/coordinator/gpseg-1/server.crt $GPDB7_DATA_DIR/coordinator/gpseg-1/server.crt
cp $GPDB6_DATA_DIR/coordinator/gpseg-1/server.key $GPDB7_DATA_DIR/coordinator/gpseg-1/server.key
update_gpdb_certs $GPDB7_DATA_DIR/coordinator/gpseg-1/
load_7x
createuser ssltestuser -s -l
gpstop -ar

# Install greenplum_fdw for gpdb7 #
cd ${GPSS_SRC_PATH}
load_7x
mkdir -p build7 && cd build7 && cmake ..
cmake --build extensions/greenplum_fdw_7 --target install
sudo rm -rf /usr/local/greenplum-db-devel && sudo ln -s /usr/local/gpdb7 /usr/local/greenplum-db-devel
cmake --build extensions --target installcheck_greenplum_fdw_across_version
# Install greenplum_fdw for gpdb6 #
cd ${GPSS_SRC_PATH}
load_6x
mkdir -p build6 && cd build6 && cmake ..
cmake --build extensions/greenplum_fdw_6 --target install
sudo rm -rf /usr/local/greenplum-db-devel && sudo ln -s /usr/local/gpdb6 /usr/local/greenplum-db-devel
cmake --build extensions --target installcheck_greenplum_fdw_across_version

