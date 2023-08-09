#!/bin/bash
set -e
sudo yum -y install krb5-devel
tar -xf *.tar.gz
sudo cp -r gpss*x86_64/bin/* /usr/local/bin
sudo cp -r gpss*x86_64/lib/* /usr/local/lib
echo "export LD_LIBRARY_PATH=/usr/local/lib" >> ~/.bashrc
source ~/.bashrc
sudo systemctl stop firewalld
#echo "source /usr/local/greenplum-db/greenplum_path.sh" >> ~/.bashrc