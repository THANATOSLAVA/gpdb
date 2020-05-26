#!/bin/bash
set -e
#gsutil cp gs://$GOOGLE_CLOUD_BUCKET/$GPDB_RPM .
#sudo rpm -i $GPDB_RPM
sudo yum -y install krb5-devel
sudo tar -C /usr/local -xf *.tar.gz
echo "export LD_LIBRARY_PATH=/usr/local/lib" >> ~/.bashrc
#echo "source /usr/local/greenplum-db/greenplum_path.sh" >> ~/.bashrc