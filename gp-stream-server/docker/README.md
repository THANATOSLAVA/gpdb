# Life is too short to make gpdb installation
**this Dockerfile helps you build a image that install gpdb and some other packages on Centos7**

What the Dockerfile do?

1. copys some packages to the image and unzip these
2. install libs as root user
3. setup a gpadmin user by the gpdb setup_gpadmin_user.bash
4. make gpdb dependency
5. change owner of gpdb_src and  config and install gpdb as gpadmin user
5. install golang and dep
6. install rdkafka

## Packages within the image
- [x] gpdb and dependency
- [x] rdkafka
- [x] golang
- [x] dep
- [ ] gpss (see comments in Dockerfile)

## Before you start
Prepare packages ( *.tar.gz ) in this directoty 

example in this Dockerfile:
* gpdb.release.tar.gz
* confluent-oss-5.0.1-2.11.tar.gz
* go1.12.7.linux-amd64.tar.gz

## Tips
every time you attach the container as gpadmin user, you should exec the command below to export the PATH you need

    source /tmp/source_me.sh
## Run a gpdb demon
1. login container as root user

2. start ssh

        /usr/sbin/sshd
there may be some warning messages, just ignore it

3. switch to. gpadmin user

        su gpadmin

4. souce path

        source /tmp/source_me.sh

5. make demo

        cd /gpdb_src/gpAux/gpdemo
        make cluster

6. source gpdemo
if success, there should be gpdemo-env.sh

        source gpdemo-env.sh

7. create databse in psql

        createdb
then you can login psql, and check if database gpadmin has been created

## Start rdkafa
### start server
refer to <https://kafka.apache.org/quickstart> but there is a little different

1. login container as gpadmin and source the path

        source /tmp/source_me.sh
        cd /usr/local/confluent-5.0.1
2. start zookeeper

        ./bin/zookeeper-server-start ./etc/kafka/zookeeper.properties
3. start kafka

        ./bin/kafka-server-start ./etc/kafka/server.properties
### optional
1. create topic && list topic
(caution: use port 2181 instead of 9092 in the kafka quick start)

        ./bin/kafka-topics --create --zookeeper localhost:2181 --replication-factor 1 --partitions 1 --topic test
        ./bin/kafka-topics --list --zookeeper localhost:2181

2. start a producer

        ./bin/kafka-console-producer --broker-list localhost:9092 --topic test
3. start a consumer

        ./bin/kafka-console-consumer --bootstrap-server localhost:9092 --topic test --from-beginning
