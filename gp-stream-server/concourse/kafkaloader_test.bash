#!/bin/bash

set -eox pipefail
export HOME_DIR=$PWD
CWDIR=$HOME_DIR/gpdb_src/concourse/scripts/
source "${CWDIR}/common.bash"

# run test function
function kafkaloader_ut() {
    cd $HOME_DIR
   
	mkdir gopath
    export GOPATH=$HOME_DIR/gopath
    export PATH=$GOPATH/bin:$PATH
    go get -u github.com/golang/dep/cmd/dep
    go get github.com/onsi/ginkgo/ginkgo

    SRC_PATH=$GOPATH/src/github.com/greenplum-db
    mkdir -p $SRC_PATH
    ln -s `pwd`/gpss_src $SRC_PATH/gpss
    cd $SRC_PATH/gpss
    dep ensure
    make depend
    make gpkafkaload


    # greenplum_path.sh will cause the command `dep ensure` to fail ,so it is behand the `dep ensure`.
    # And the reason is unkonwn. 
    . /usr/local/greenplum-db-devel/greenplum_path.sh
    . $HOME_DIR/gpdb_src/gpAux/gpdemo/gpdemo-env.sh
    cd kafkaload
    make test
}

function install_java8() {
    yum -y install java-1.8.0-openjdk
    export JAVA_HOME=/usr/lib/jvm/jre-1.8.0-openjdk.x86_64
    export PATH=/usr/lib/jvm/jre-1.8.0-openjdk.x86_64/bin:$PATH
}

function install_startup_kafka() {
    
    tar xf $HOME_DIR/bin_kafka/bin_kafka.tar.gz
    nohup bin/zookeeper-server-start.sh config/zookeeper.properties > /tmp/zookeeper.log 2>&1 &

    nohup bin/kafka-server-start.sh config/server.properties > /tmp/server.log 2>&1 &
    export PATH=`pwd`/bin:$PATH
}

function download_rdkafka() {
    cd $HOME_DIR

	source /opt/gcc_env.sh

    tar -xf $HOME_DIR/bin_librdkafka_centos6/bin_librdkafka_centos6.tar.gz -C /usr/local 
	export PKG_CONFIG_PATH=/usr/local/lib/pkgconfig
	export LD_LIBRARY_PATH=/usr/local/lib
}

function setup_gpadmin_user() {
    ./gpdb_src/concourse/scripts/setup_gpadmin_user.bash "$TEST_OS"
}

function setup_gpdb_cluster() {
    export TEST_OS=centos
    export PGPORT=15432

    time configure
    time install_gpdb
    time setup_gpadmin_user

    time make_cluster
}

function set_env() {
    export HOME_DIR=$PWD
    export GOPATH=$HOME_DIR/gopath
    export PATH=$GOPATH/bin:$PATH
    export PATH=$HOME_DIR/bin:$PATH
    export JAVA_HOME=/usr/lib/jvm/jre-1.8.0-openjdk.x86_64
    export PATH=/usr/lib/jvm/jre-1.8.0-openjdk.x86_64/bin:$PATH
	export PKG_CONFIG_PATH=/usr/local/lib/pkgconfig
	export LD_LIBRARY_PATH=/usr/local/lib
    source /usr/local/greenplum-db-devel/greenplum_path.sh
    export PGPORT=15432
}

function _main() {
    install_java8
    setup_gpdb_cluster
    download_rdkafka
    install_startup_kafka
    kafkaloader_ut
}

_main "$@"
