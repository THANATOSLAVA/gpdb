#!/bin/bash
set -xo
wget $GPDB_RPM_URL
sudo yum -y install $GPDB_RPM
echo "source /usr/local/greenplum-db/greenplum_path.sh" >> ~/.bashrc
echo "export COORDINATOR_BASE_DIR=${MASTER_BASE_DIR}" >> ~/.bashrc
echo "export MASTER_DATA_DIRECTORY=${MASTER_BASE_DIR}/gpseg-1/" >> ~/.bashrc
echo "export COORDINATOR_DATA_DIRECTORY=${MASTER_BASE_DIR}/gpseg-1/" >> ~/.bashrc
echo "export PGPORT=5432" ~/.bashrc
source ~/.bashrc

echo "COORDINATOR_BASE_DIR: $COORDINATOR_BASE_DIR,
    MASTER_DATA_DIRECTORY: $MASTER_DATA_DIRECTORY, 
    COORDINATOR_DATA_DIRECTORY: $COORDINATOR_BASE_DIR"

echo "Install rpm on all segments"
gpscp -f hosts_segs gpdb_setup_env.sh *.rpm =:/home/gpadmin/
echo "sudo ./gpdb_setup_env.sh" | gpssh -f hosts_segs
gpssh-exkeys -f hosts_all
sudo systemctl stop firewalld
sudo chown -R gpadmin:gpadmin $GPDB_DIR
echo "sudo chown -R gpadmin:gpadmin $GPDB_DIR" | gpssh -f hosts_segs

echo "Setup gpdb cluster"
mkdir -p $COORDINATOR_BASE_DIR
echo "mkdir -p $SEGMENT_BASE_DIR" | gpssh -f hosts_segs
gpinitsystem -a -c init_config -h hosts_segs

echo "Setup local network gpadmin access"
sed -i -e "s/10.20.0..\/32/10.20.0.0\/24/g" ${COORDINATOR_DATA_DIRECTORY}/pg_hba.conf
gpstop -u