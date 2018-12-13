#!/bin/bash
set -ex

ssh -i ${GCLOUD_SSH_KEY} -T gpadmin@${MDW_IP} <<-EOF
dropdb testdb
createdb testdb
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

scp -i ${GCLOUD_SSH_KEY} config.yml gpadmin@$ETL_IP:~/
scp -i ${GCLOUD_SSH_KEY} gpss_config.json gpadmin@${ETL_IP}:~/
scp -i ${GCLOUD_SSH_KEY} remote_test.sh gpadmin@${ETL_IP}:~/
