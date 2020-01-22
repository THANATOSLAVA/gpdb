#!/bin/bash
set -ex
export GCLOUD_SSH_KEY=`pwd`/gcloud_ssh_key_file/id_rsa

export HOME_DIR=`pwd`
mkdir -p result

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
export CROSSLOAD_IP=$(jq -r '.crossloadip' terraform/metadata)


mkdir ~/.ssh
ssh-keyscan $CROSSLOAD_IP >> ~/.ssh/known_hosts


# if PREV_GPSS_VERSION is not defined in pipeline yaml
if [ -z "$PREV_GPSS_VERSION" ]; then
  cd gpss_src
  PREV_GPSS_VERSION=$(git describe --abbrev=0 --tags `git rev-list --tags --skip=1 --max-count=1`)
  cd ..
fi

# if CUR_GPSS_VERSION is not defined in pipeline yaml
if [ -z "$CUR_GPSS_VERSION" ]; then
  cd gpss_src
  CUR_GPSS_VERSION=$(git describe --abbrev=0 --tags `git rev-list --tags --max-count=1`)
  cd ..
fi

tar -czf gpss_src.zip gpss_src

scp -i ${GCLOUD_SSH_KEY}  gpss_src.zip gpadmin@$CROSSLOAD_IP:/home/gpadmin/
# if NEXT_GPSS_VERSION is defined in pipeline yaml
if [ ! -z "$NEXT_GPSS_VERSION" ]; then
scp -i ${GCLOUD_SSH_KEY}  component_gpss_untested/component_gpss* gpadmin@$CROSSLOAD_IP:/home/gpadmin/
scp -i ${GCLOUD_SSH_KEY}  component_formatter/component_formatter* gpadmin@$CROSSLOAD_IP:/home/gpadmin/
fi

ssh -i ${GCLOUD_SSH_KEY} -T gpadmin@$CROSSLOAD_IP<<-EOF
  cd /home/gpadmin
  tar -xzf gpss_src.zip
  ./gpss_src/end2end/multi_host/crossload_vm_init.sh $PREV_GPSS_VERSION $CUR_GPSS_VERSION $NEXT_GPSS_VERSION
EOF
