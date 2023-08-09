#!/bin/bash
set -ex

scp ${HOME_DIR}/release_pkg_gpdb6_centos7/RHEL7/gpss*.gppkg gpadmin@${MDW_IP}:~/
ssh -T gpadmin@${MDW_IP} <<-EOF
gppkg -i gpss-gpdb6*.gppkg
dropdb testdb
createdb testdb
psql -c "ALTER DATABASE testdb SET OPTIMIZER = OFF;" testdb
psql -c "create table json_tbl(a int, b text)" testdb
psql -c "CREATE  TABLE lineitem (
                L_ORDERKEY INT8,
                L_PARTKEY INTEGER,
                L_SUPPKEY INTEGER,
                L_LINENUMBER integer,
                L_QUANTITY decimal,
                L_EXTENDEDPRICE decimal,
                L_DISCOUNT decimal,
                L_TAX decimal,
                L_RETURNFLAG CHAR(1),
                L_LINESTATUS CHAR(1),
                L_SHIPDATE date,
                L_COMMITDATE date,
                L_RECEIPTDATE date,
                L_SHIPINSTRUCT CHAR(25),
                L_SHIPMODE CHAR(10),
                L_COMMENT VARCHAR(44)
                )" testdb
psql -c "create extension gpss" testdb
psql -c "create extension dataflow" testdb
EOF

ssh -T gpadmin@${KAFKA_IP} <<-EOF
kafka-topics.sh --zookeeper localhost --delete --topic json
kafka-topics.sh --zookeeper localhost --create --topic json --partitions 32 --replication-factor 1
rm -f json_data
rm -f json_data.tmp

echo "{\"a\":1, \"b\": \"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz\"}
{\"a\":2, \"b\": \"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz\"}
{\"a\":3, \"b\": \"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz\"}
{\"a\":4, \"b\": \"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz\"}
{\"a\":5, \"b\": \"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz\"}
{\"a\":6, \"b\": \"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz\"}
{\"a\":7, \"b\": \"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz\"}
{\"a\":8, \"b\": \"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz\"}
{\"a\":9, \"b\": \"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz\"}
{\"a\":10, \"b\": \"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz\"}" >> json_data

for ((i = 0; i < 18; i++))
do
cat json_data >> json_data.tmp
cat json_data.tmp >> json_data
done
rm -f json_data.tmp
tail json_data
ls -lh json_data
wc -l json_data
for ((i = 0; i < 1; i++))
do
echo \$i
kafka-console-producer.sh --broker-list ${PREFIX}-kafka:9092 --topic json < json_data > /dev/null
done
EOF

ssh -T gpadmin@${KAFKA_IP} <<-EOF
kafka-topics.sh --zookeeper localhost --delete --topic merge
kafka-topics.sh --zookeeper localhost --create --topic merge --partitions 32 --replication-factor 1
rm -f merge_data
rm -f merge_data.tmp
echo "{\"a\":10, \"b\": \"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz\"}
{\"a\":9, \"b\": \"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz\"}
{\"a\":8, \"b\": \"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz\"}
{\"a\":7, \"b\": \"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz\"}
{\"a\":6, \"b\": \"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz\"}
{\"a\":5, \"b\": \"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz\"}
{\"a\":4, \"b\": \"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz\"}
{\"a\":3, \"b\": \"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz\"}
{\"a\":2, \"b\": \"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz\"}
{\"a\":1, \"b\": \"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz\"}" >> merge_data
for ((i = 0; i < 16; i++))
do
cat merge_data >> merge_data.tmp
cat merge_data.tmp >> merge_data
done
rm -f merge_data.tmp
tail merge_data
size=$(ls -lh merge_data | awk '{print $5}')
echo "merge_data size is $size"
for ((i = 0; i < 1; i++))
do
echo \$i
kafka-console-producer.sh --broker-list ${PREFIX}-kafka:9092 --topic merge < merge_data > /dev/null
done
EOF

ssh -T gpadmin@${KAFKA_IP} <<-EOF
kafka-topics.sh --zookeeper localhost --delete --topic benchmark
kafka-topics.sh --zookeeper localhost --create --topic benchmark --partitions 32 --replication-factor 1
rm -f lineitem.tbl
rm -f lineitem.tbl.tmp

echo \
"5999972|133109|8136|2|44|50252.40|0.08|0.00|N|O|1996-05-24|1996-07-22|1996-05-27|COLLECT COD|RAIL| the furiously express pearls. furi
5999972|152761|2762|3|3|5441.28|0.04|0.01|N|O|1996-08-31|1996-06-02|1996-09-22|DELIVER IN PERSON|MAIL|sual accounts al
5999973|176345|1380|1|50|71067.00|0.04|0.01|N|O|1997-07-27|1997-09-07|1997-08-10|TAKE BACK RETURN|FOB|gular excuses.
5999974|25360|5361|1|24|30848.64|0.02|0.03|R|F|1993-08-15|1993-10-07|1993-09-01|COLLECT COD|MAIL|express dependencies. express, pendi
5999974|10463|5466|2|46|63179.16|0.08|0.06|R|F|1993-09-16|1993-09-21|1993-10-02|COLLECT COD|RAIL|dolites wake
5999975|7272|2273|1|32|37736.64|0.07|0.01|R|F|1993-10-07|1993-09-30|1993-10-21|COLLECT COD|REG AIR|tructions. excu
5999975|6452|1453|2|7|9509.15|0.04|0.00|A|F|1993-11-02|1993-09-23|1993-11-19|DELIVER IN PERSON|SHIP|lar pinto beans aft
5999975|37131|2138|3|18|19226.34|0.04|0.01|A|F|1993-11-17|1993-08-28|1993-12-08|DELIVER IN PERSON|FOB|, quick deposits. ironic, unusual deposi
6000000|32255|2256|1|5|5936.25|0.04|0.03|N|O|1996-11-02|1996-11-19|1996-12-01|TAKE BACK RETURN|MAIL|carefully
6000000|96127|6128|2|28|31447.36|0.01|0.02|N|O|1996-09-22|1996-10-01|1996-10-21|NONE|AIR|ooze furiously about the pe" \
>> lineitem.tbl

for ((i = 0; i < 18; i++))
do
cat lineitem.tbl >> lineitem.tbl.tmp
cat lineitem.tbl.tmp >> lineitem.tbl
done
rm -f lineitem.tbl.tmp
tail lineitem.tbl
ls -lh lineitem.tbl
wc -l lineitem.tbl
kafka-console-producer.sh --broker-list ${PREFIX}-kafka:9092 --topic benchmark < lineitem.tbl > /dev/null
echo "Benchmark topic production ends."
EOF

scp json_test.yml gpadmin@$ETL_IP:~/
scp merge_test.yml gpadmin@$ETL_IP:~
scp bigcsv_test.yml gpadmin@$ETL_IP:~
scp gpss_config.json gpadmin@${ETL_IP}:~/
scp remote_test.sh gpadmin@${ETL_IP}:~/
