# Quick Start Guide

This guide aims to help greenhorns get a quick grip on the common functionalities of GPSS. The guide includes examples with Kafka, file, and RabbitMQ as data sources. These examples can be tried out based on your specific needs.

## Necessary GPDB Config

This guide assume that GPDB has been deployed correctly on the local host. GPDB can be deployed on any host, but all the use cases in this guide assume that GPDB is deployed on the local machine. You can try modifying the GPDB host and port in the configuration file to suit your actual use case.

## Install GPSS for GPDB

You can download GPSS install package from [greenplum-streaming-server](https://network.pivotal.io/products/greenplum-streaming-server). You can run `gppkg` to install the package. For example:

```
gppkg -i gpss-GPDB6-1.10.0-rhel8-x86_64.gppkg
```
Then you should execute the following SQLs through `psql`:

```
create extension gpss;
create extension dataflow;
```

Now, you can now start using the features of GPSS on GPDB.

## File as data source

The config files `file_v2_demo.yaml` and `file_v3_demo.yaml` are typical GPSS config examples for files as data source. You can refer to csv data and json data in the appendix as data source.

At first, you should start `gpss`

```bash
gpss
```

Next, you can launch a new terminal to submit and start tasks.

```bash
# Submit job config
gpsscli submit file_v2_demo.yaml

# Start the job
gpsscli start file_v2_demo
```

Finally, you can check the inserted data on GPDB.

## Kafka

In the guide examples, we assume that `zookeeper` and `kafka` are running on the local host. You can try modifying the Kafka broker in the configuration files to suit your actual use case.

Files `kafka_v2_csv_demo.yaml`, `kafka_v3_csv_demo.yaml`, `kafka_v3_csv_demo.yaml` and `kafka_v3_json_demo.yaml` are for GPSS tasks with kafka as data source.

You can refer to the json data and csv data in the appendix to produce the data required for running the test cases.

These are the necessary preparations before conducting the tests: including creating topics and producing data.

```bash
# Create kafka topics
kafka-topics.sh --create --zookeeper localhost:2181 --replication-factor 1 --partitions 1 --topic topic_csv

kafka-topics.sh --create --zookeeper localhost:2181 --replication-factor 1 --partitions 1 --topic topic_json

# Produce data to topic 
kafka-console-producer.sh --broker-list localhost:9092 --topic topic_csv < csv_file

kafka-console-producer.sh --broker-list localhost:9092 --topic topic_json < json_file
```

## Rabbitmq

We highly recommend using Docker to run RabbitMQ. This is because newer versions of RabbitMQ may not be supported on certain older Linux distributions.

```bash
docker run -it --rm --name rabbitmq -p 5672:5672 -p 15672:15672  -p 5552:5552 --hostname localhost rabbitmq:3.11-management
```

Attach to the docker container and launch a bash shell.

```bash
docker exec -it rabbitmq bash
```

Running following instruction to configure rabbitmq server.

```bash
rabbitmq-plugins enable rabbitmq_stream
rabbitmq-server -detached
rabbitmqctl await_startup

rabbitmqctl add_vhost vhost_gpss
rabbitmqctl add_user gpadmin passwd
rabbitmqctl set_permissions -p vhost_gpss gpadmin ".*" ".*" ".*"
rabbitmqctl set_permissions -p / gpadmin ".*" ".*" ".*"
rabbitmqctl set_user_tags gpadmin administrator
```

Note that you should run the python scripts to create required rabbitmq queue and rabbitmq stream. And there are also python scripts to produce messages to corresponding queue or stream. 
Then you can run the rabbitmq jobs!


# Appendix

## orders DDL

```sql
CREATE TABLE orders (
  pk int,
  seq int,
  data text,
  flag int
);
```

## json_order DDL

```sql
CREATE TABLE json_order (
  pk int,
  seq int,
  data text,
  p int,
  ts bigint
);
```
## stream_order DDL

```sql
CREATE TABLE stream_order (
  pk int PRIMARY KEY,
  seq int,
  data text,
  stream text
);
```
## json data

```
{"data":"order_0","pk":23,"seq":2,"flag":"0"}
{"data":"order_1","pk":54,"seq":4,"flag":"1"}
{"data":"order_2","pk":82,"seq":3,"flag":"0"}  
{"data":"order_3","pk":61,"seq":1,"flag":"1"}
{"data":"order_4","pk":72,"seq":5,"flag":"0"}
```

## CSV data 

```
1,1,"order1",1
1,2,"order2",1
2,1,"order3",1
2,2,"order4",0
3,1,"order5",1
```

## Create rabbitmq queue

```python
import pika

credentials = pika.PlainCredentials('gpadmin', 'passwd')
parameters = pika.ConnectionParameters(virtual_host='vhost_gpss', credentials=credentials)

connection = pika.BlockingConnection(parameters) 
channel = connection.channel()

channel.queue_declare(queue='test-queue')

print('Queue test_queue is declared successfully!')

connection.close()
```

## Create rabbitmq stream

```python
import pika

credentials = pika.PlainCredentials('gpadmin', 'passwd')
parameters = pika.ConnectionParameters(virtual_host='vhost_gpss', credentials=credentials)

connection = pika.BlockingConnection(parameters)
channel = connection.channel() 

channel.queue_declare(
  queue='test-stream',
      durable=True,
  arguments={"x-queue-type": "stream"}
)

print('Stream test-stream is declared successfully!')

connection.close()
```

## Produce messages to rabbitmq queue

```python
import pika
import time

credentials = pika.PlainCredentials('gpadmin', 'passwd')
parameters = pika.ConnectionParameters(virtual_host='vhost_gpss', credentials=credentials)

connection = pika.BlockingConnection(parameters)
channel = connection.channel()

data = [
    [1,1,"order1",1],
    [1,2,"order2",1],
    [2,1,"order3",1],
    [2,2,"order4",0],
    [3,1,"order5",1]  
]

for d in data:
    message = "%s,%s,%s,%s" % tuple(d)
    channel.basic_publish(exchange='', routing_key='test-queue', body=message)
    print(" [x] Sent %s" % message)
    time.sleep(1)
    
connection.close()

```

## Produce messages to rabbitmq stream

```python
import pika, time

credentials = pika.PlainCredentials('gpadmin', 'passwd')
parameters = pika.ConnectionParameters(virtual_host='vhost_gpss', credentials=credentials)

connection = pika.BlockingConnection(parameters)
channel = connection.channel()

data = [
'{"data":"order_0","pk":23,"seq":2,"flag":"0"}',
'{"data":"order_1","pk":54,"seq":4,"flag":"1"}',
'{"data":"order_2","pk":82,"seq":3,"flag":"0"}',  
'{"data":"order_3","pk":61,"seq":1,"flag":"1"}',
'{"data":"order_4","pk":72,"seq":5,"flag":"0"}'
]

for d in data:
	message = d
	channel.basic_publish(exchange='', routing_key='test-stream', body=message)    
	print(" [x] Sent %s" % message)
	time.sleep(1)

connection.close()
```