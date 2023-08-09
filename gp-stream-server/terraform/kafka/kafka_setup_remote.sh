#!/bin/bash
set -exo
sudo ./kafka_setup_env.sh
wget ${KAFKA_PACKAGE}
tar -xf kafka*.tgz
KAFKA_DIR=$(ls -d kafka*/)
KAFKA_FULL_DIR=`pwd`/${KAFKA_DIR}/bin
echo "export PATH=${KAFKA_FULL_DIR}:$PATH" >> ~/.profile
source ~/.profile
sudo ufw disable

zookeeper-server-start.sh -daemon zookeeper.properties

function start_kafka_node() {
    id=$1
    host=`hostname`
    port=$((9092+$id))
    config=server.properties.$id
    cp server.properties $config
    echo "broker.id=$id" >> $config
    echo "listeners=PLAINTEXT://$host:$port" >> $config
    echo "log.dirs=/data/kafka-logs-$id" >> $config
    kafka-server-start.sh -daemon $config
}

for ((id=0; id<$1; id++))
do
    start_kafka_node $id
done

#schema-registry-start -daemon schema-registry.properties
