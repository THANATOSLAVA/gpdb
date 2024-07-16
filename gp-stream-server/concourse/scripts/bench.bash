#!/bin/bash
set -ex
#!/bin/bash
export GCLOUD_SSH_KEY=`pwd`/gcloud_ssh_key_file/id_rsa
export GPSS_INSTALL_PKG=`pwd`/release_pkg_gpdb6_centos7/RHEL7/gpss*.tar.gz

export HOME_DIR=`pwd`
chmod 700 $HOME_DIR/gcloud_ssh_key_file
mkdir result

chmod 600 $GCLOUD_SSH_KEY
ssh-keygen -p -P "$PASSPHRASE" -N '' -f $GCLOUD_SSH_KEY
ssh-keygen -y -f $GCLOUD_SSH_KEY > $GCLOUD_SSH_KEY.pub

#fix yum connection issue
sed -i s/mirror.centos.org/vault.centos.org/g /etc/yum.repos.d/*.repo
sed -i s/^#.*baseurl=http/baseurl=http/g /etc/yum.repos.d/*.repo

echo "http_caching=packages" >> /etc/yum.conf
yum repolist
yum install -y jq
yum install -y git
export ETL_IP=$(jq -r '.etlip' terraform/metadata)
export MDW_IP=$(jq -r '.mdwip' terraform/metadata)
export KAFKA_IP=$(jq -r '.kafkaip' terraform/metadata)
export PREFIX=$(jq -r '.prefix' terraform/metadata)

mkdir -p ~/.ssh
chmod 700 ~/.ssh
cp $GCLOUD_SSH_KEY.pub $GCLOUD_SSH_KEY ~/.ssh
ssh-keyscan $MDW_IP >> ~/.ssh/known_hosts
ssh-keyscan $ETL_IP >> ~/.ssh/known_hosts
ssh-keyscan -v $KAFKA_IP >> ~/.ssh/known_hosts

gpss_src/concourse/scripts/benchmark1/download_tf.sh

export CLUSTER_HOST_LIST=$(jq -r .cluster_host_list[] terraform*/metadata)
export NUMBER_OF_NODES=$(wc -l <<< "$CLUSTER_HOST_LIST")
gpss_src/concourse/scripts/benchmark1/generate_env.sh

scp ${HOME_DIR}/rpm_gpdb6_centos7/${GPDB_RPM} gpadmin@$MDW_IP:~/

cd gpss_src/terraform
cd gpdb
./gpdb_setup.sh
cd ../kafka
./kafka_setup.sh

scp ${GPSS_INSTALL_PKG} gpadmin@$ETL_IP:~/
cd ../etl
./etl_setup.sh

cd ../../concourse/scripts/benchmark1
./setup.sh
./test_case.sh

if [ $? -ne 0 ]; then
    sleep 1800
    exit 1
fi

cd ${HOME_DIR}
tar -czf ${HOME_DIR}/benchmark/result.tar.gz result/*
pushd gpss_src
concourse/scripts/check_bench.sh
version=`git describe --tags`
popd
mv ${HOME_DIR}/benchmark/result.tar.gz ${HOME_DIR}/benchmark/result-${version}.tar.gz
