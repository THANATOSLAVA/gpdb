#!/bin/bash
set -ex
#!/bin/bash
export GCLOUD_SSH_KEY=`pwd`/gcloud_ssh_key_file/id_rsa
export COMPONENT_GPSS=`pwd`/component_gpss/component_gpss.tar.gz
export COMPONENT_FORMATTER=`pwd`/component_formatter/component_formatter.tar.gz

export HOME_DIR=`pwd`
mkdir result

chmod 600 $GCLOUD_SSH_KEY
ssh-keygen -p -P "$PASSPHRASE" -N '' -f $GCLOUD_SSH_KEY
ssh-keygen -y -f $GCLOUD_SSH_KEY > $GCLOUD_SSH_KEY.pub

#To install jq
wget http://dl.fedoraproject.org/pub/epel/epel-release-latest-7.noarch.rpm
rpm -ivh epel-release-latest-7.noarch.rpm
#fix yum connection issue
echo "http_caching=packages" >>  /etc/yum.conf
yum repolist
yum install -y jq
export ETL_IP=$(jq -r '.etlip' terraform/metadata)
export MDW_IP=$(jq -r '.mdwip' terraform/metadata)
export KAFKA_IP=$(jq -r '.kafkaip' terraform/metadata)
export PREFIX=$(jq -r '.prefix' terraform/metadata)

mkdir ~/.ssh
ssh-keyscan $MDW_IP >> ~/.ssh/known_hosts
ssh-keyscan $ETL_IP >> ~/.ssh/known_hosts
ssh-keyscan -v $KAFKA_IP >> ~/.ssh/known_hosts

cd gpss_src/terraform
cd gpdb
./gpdb_setup.sh
cd ../kafka
./kafka_setup.sh

scp -i ${GCLOUD_SSH_KEY} ${COMPONENT_GPSS} gpadmin@$ETL_IP:~/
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
version=`git describe --tags`
popd
mv ${HOME_DIR}/benchmark/result.tar.gz ${HOME_DIR}/benchmark/result-${version}.tar.gz
