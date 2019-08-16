#!/bin/bash
set -ex

ssh -i ${GCLOUD_SSH_KEY} -T gpadmin@${MDW_IP} <<-EOF
dropdb testdb
createdb testdb
psql -c "ALTER DATABASE testdb SET OPTIMIZER = OFF;" testdb
psql -c "create table demo3(a int, b text)" testdb
EOF

ssh -i ${GCLOUD_SSH_KEY} -T gpadmin@${KAFKA_IP} <<-EOF
kafka-topics --zookeeper localhost --delete --topic demo3
kafka-topics --zookeeper localhost --create --topic demo3 --partitions 16 --replication-factor 1
rm -f data
for ((i = 0; i < 1000000; i++))
do
echo "\$i,abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz" >> data
done
for ((i = 0; i < 20; i++))
do
echo \$i
kafka-console-producer --broker-list ${PREFIX}-kafka:9092 --topic demo3 < data > /dev/null
done
EOF

ssh -i ${GCLOUD_SSH_KEY} -T gpadmin@${KAFKA_IP} <<-EOF
kafka-topics --zookeeper localhost --delete --topic merge
kafka-topics --zookeeper localhost --create --topic merge --partitions 16 --replication-factor 1
rm -f merge_data
for ((i = 0; i < 1000000; i++))
do
echo "\$i,123abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz" >> merge_data
done
for ((i = 0; i < 20; i++))
do
echo \$i
kafka-console-producer --broker-list ${PREFIX}-kafka:9092 --topic merge < merge_data > /dev/null
done
EOF

scp -i ${GCLOUD_SSH_KEY} config.yml gpadmin@$ETL_IP:~/
scp -i ${GCLOUD_SSH_KEY} merge_test.yml gpadmin@$ETL_IP:~
scp -i ${GCLOUD_SSH_KEY} gpss_config.json gpadmin@${ETL_IP}:~/
scp -i ${GCLOUD_SSH_KEY} remote_test.sh gpadmin@${ETL_IP}:~/
