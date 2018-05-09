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
    wget http://ftp.jaist.ac.jp/pub/apache/kafka/1.1.0/kafka_2.12-1.1.0.tgz
    tar xf kafka_2.12-1.1.0.tgz
    cd kafka_2.12-1.1.0
    bin/zookeeper-server-start.sh config/zookeeper.properties &>/dev/null &
    sleep 1
    bin/kafka-server-start.sh config/server.properties &>/dev/null &
    sleep 1
    bin/kafka-topics.sh --create --zookeeper localhost:2181 --replication-factor 1 --partitions 1 --topic test  &>/dev/null &
    sleep 1
    echo hahaha | bin/kafka-console-producer.sh --broker-list localhost:9092 --topic test
}

function download_rdkafka() {
    cd $HOME_DIR

	source /opt/gcc_env.sh

	# download rdkafka package
	git clone https://github.com/edenhill/librdkafka.git
	cd $HOME_DIR/librdkafka/
	./configure
	make
	make install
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
    export JAVA_HOME=/usr/lib/jvm/jre-1.8.0-openjdk.x86_64
    export PATH=/usr/lib/jvm/jre-1.8.0-openjdk.x86_64/bin:$PATH
	export PKG_CONFIG_PATH=/usr/local/lib/pkgconfig
	export LD_LIBRARY_PATH=/usr/local/lib
}

function _main() {
    install_java8
    setup_gpdb_cluster
    download_rdkafka
    install_startup_kafka
    kafkaloader_ut
}

_main "$@"
