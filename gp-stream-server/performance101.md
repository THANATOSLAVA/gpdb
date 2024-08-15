



# A brief introduction of gpss performance tuning and resource estimation 

## 1 background

GPSS is the main component to ingest data from kafka/rabbitmq to greenplum. This is a brief blog trying to help customers use GPSS with higher efficiency. 

## 2 how gpss works

![image-20240806144237296](performance101_2_1.png)

GPSS uses [external table](https://docs.vmware.com/en/VMware-Greenplum/7/greenplum-database/ref_guide-sql_commands-CREATE_EXTERNAL_TABLE.html) to load data. When a job is started, gpss will create an external table (e.g. gpkafkaloadext_1) with gpfdist protocol for it, then gpss acts as a gpfdist server, when executing `insert into target_1 select * from gpkafkaloadext_1`, greenplum segments will send gpfdist request to gpss to pull data.

The above diagram shows how data flows from kafka/rabbitmq source to greenplum. 

Firstly, reader reads data from kafka/rabbitmq and push the data to throttle. GPSS loads data batch by batch, when a batch starts, a transaction is started too. During batch executing, batch will pull data from throttle until the batch limitation(either time limitation or rows limitation) is reached. Gpfdist will send data to gpdb segment with gpfdist protocol. When a batch is finished, the transaction will be committed too.

The whole process is like water flowing through a water pipe. Blockage at any point will affect the overall throughput, e.g.

- if reader reads data from kafka with speed 50MB/s, then gpss can't ingest data with a speed larger than 50MB/s
- If gpdb segments pull data with speed 50MB/s, then gpss can't ingest data with a speed larger than 50MB/s
- if the available network bandwidth is 100MB/s, then gpss can't ingest data with a speed larger than 100MB/s
- the throughput will also be limited by other hardware resources, e.g. cpu/memory usage...

So it's quite important to identify the bottlenecks and improve them.

## 3 performance tuning

### 3.1 identify bottlenecks

GPSS will print a metrics log when each batch is finished, it can help to identify the bottlenecks.

This is a log example:

`[metrics] reader(0.054ms, packet: 201.56KB) -> throttle(0.030ms, queue: 3/32) -> batch(0.132ms, 9.61GB, 1.04GB/s) -> gpfdist(0.143ms, wait upstream: 1.934ms)`

here is the detail explanation of what the numbers mean, we use **t(x)** to indicate the timestamp when event **x** happens: 

- reader
  - 0.054ms: average latency of reader, it is calculated by **sum(t(packet_leave_reader)-t(packet_enter_reader))/packet_count**
  - 201.56KB: the average packet size is 201.56KB, a packet may contain multi messages and will be sent via gpfdist protocol
- throttle
  - 0.030ms: average latency of throttle, it is calculated by **sum(t(packet_leave_throttle)-t(packet_enter_throttle))/packet_count**
  - 3/32: the queue capacity is 32, there are 3 packets average in the queue during the loading
- batch
  - 0.132ms: average latency of batch, it is calculated by **sum(t(packet_leave_batch)-t(packet_enter_batch))/packet_count**
  - 9.61GB: total data size ingested in this batch
  - 1.04GB/s: the average ingestion speed of this batch
- gpfdist
  - 0.143ms: average latency of gpfdist, it is calculated by **sum(t(packet_leave_gpfdist)-t(packet_enter_gpfdist))/packet_count**
  - 1.934ms: average time of waiting upstream

Here are some examples:

####  3.1.1 reader is slow

```
20240806 17:00:42 b0a6f94e 1818923 [DEBUG] [metrics] reader(0.022ms, packet: 201.56KB) -> throttle(0.026ms, queue: 0/1) -> batch(0.006ms, 98.42MB, 303.94MB/s) -> gpfdist(0.042ms, wait upstream: 8.914ms)
20240806 17:00:42 b0a6f94e 1818923 [DEBUG] [metrics] reader(0.014ms, packet: 201.56KB) -> throttle(0.032ms, queue: 0/1) -> batch(0.016ms, 98.42MB, 310.53MB/s) -> gpfdist(0.048ms, wait upstream: 8.670ms)
20240806 17:00:42 b0a6f94e 1818923 [DEBUG] [metrics] reader(0.012ms, packet: 201.56KB) -> throttle(0.016ms, queue: 0/1) -> batch(0.002ms, 98.42MB, 303.07MB/s) -> gpfdist(0.006ms, wait upstream: 9.106ms)
```

This is an example when trying to load data from kafka topic with only one partition.

We can see the latencies are not large, but gpfdist wait upstream is large, this means greenplum segments pull data faster than upstream, so have to wait about 8ms average to pull a data packet from upstream. 

Please refer 3.2 to see how to improve reader.

#### 3.1.2 packet is too small

```
20240809 16:58:54 b0a6f94e 1954947 [DEBUG] [metrics] reader(0.009ms, packet: 17.27KB) -> throttle(0.009ms, queue: 0/0) -> batch(0.007ms, 259.41MB, 191.39MB/s) -> gpfdist(0.009ms, wait upstream: 0.666ms)
20240809 16:58:56 b0a6f94e 1954947 [DEBUG] [metrics] reader(0.009ms, packet: 17.26KB) -> throttle(0.137ms, queue: 0/0) -> batch(0.017ms, 259.41MB, 141.27MB/s) -> gpfdist(0.278ms, wait upstream: 1.023ms)
20240809 16:58:58 b0a6f94e 1954947 [DEBUG] [metrics] reader(0.010ms, packet: 17.25KB) -> throttle(0.059ms, queue: 0/0) -> batch(0.006ms, 259.40MB, 129.99MB/s) -> gpfdist(0.006ms, wait upstream: 1.447ms)
20240809 16:59:00 b0a6f94e 1954947 [DEBUG] [metrics] reader(0.008ms, packet: 17.26KB) -> throttle(0.041ms, queue: 0/0) -> batch(0.006ms, 259.41MB, 125.69MB/s) -> gpfdist(0.004ms, wait upstream: 1.462ms)
```

This is an example when trying to load data from kafka topic with small packet.

We can see the latencies are not large, but the throughput is still very small. This is because the packet size is too small.

We can imagine it like water flowing through a pipe. If the water flow is very small, even if the latencies are small everywhere, the throughput will still be low, in this case, latency is no longer a meaningful metric, so we should increase the "water flow"(packet) first.

According to our test, we recommend to make packet size bigger than **100KB**, for example, if the average message size is 100 bytes, it is better to make the packet contain 1000 messages.

Please refer 3.2 to see how to improve reader packet size.

####  3.1.3 batch is too small

```
20240806 17:16:03 b0a6f94e 1819304 [DEBUG] [metrics] reader(19.000ms, packet: 201.56KB) -> throttle(64.800ms, queue: 32/32) -> batch(0.400ms, 1007.81KB, 107.57MB/s) -> gpfdist(0.000ms, wait upstream: 0.000ms)
20240806 17:16:03 b0a6f94e 1819304 [DEBUG] [metrics] reader(15.600ms, packet: 201.56KB) -> throttle(63.800ms, queue: 32/32) -> batch(0.200ms, 1007.81KB, 93.65MB/s) -> gpfdist(0.000ms, wait upstream: 0.000ms)
20240806 17:16:03 b0a6f94e 1819304 [DEBUG] [metrics] reader(14.800ms, packet: 201.56KB) -> throttle(65.200ms, queue: 32/32) -> batch(0.200ms, 1007.81KB, 105.95MB/s) -> gpfdist(0.000ms, wait upstream: 0.000ms)
```

This is an example when trying to load data with very small batch(1000 rows limitation).

We can see throttle latencies are quite large, and the queue is always full 32/32. This is because the batch is too small so data packets are blocked at throttle.

Please refer 3.4 to see how to improve batch.

####  3.1.4 gpfdist is slow

```
20240807 15:17:33 b0a6f94e 1847365 [DEBUG] [metrics] reader(0.833ms, packet: 201.56KB) -> throttle(2.486ms, queue: 8/16) -> batch(0.262ms, 3.46GB, 345.78MB/s) -> gpfdist(2.807ms, wait upstream: 5.501ms)
20240807 15:17:43 b0a6f94e 1847365 [DEBUG] [metrics] reader(0.916ms, packet: 201.56KB) -> throttle(2.677ms, queue: 9/16) -> batch(0.259ms, 3.37GB, 338.60MB/s) -> gpfdist(2.908ms, wait upstream: 5.580ms)
20240807 15:17:53 b0a6f94e 1847365 [DEBUG] [metrics] reader(0.847ms, packet: 201.56KB) -> throttle(2.578ms, queue: 9/16) -> batch(0.268ms, 3.36GB, 341.16MB/s) -> gpfdist(3.032ms, wait upstream: 5.404ms)
```

This is an example when trying to load data with a slow greenplum segments.

We can see gpfdist latencies become large.

Please refer 3.5 to see how to improve gpfdist.

### 3.2 reader improvement

Reader is a kafka/rabbitmq consumer actually and we implement it with official client libraries, we use [confluent-kafka-go](https://github.com/confluentinc/confluent-kafka-go) and [librdkafka](https://github.com/confluentinc/librdkafka) for kafka, [amqp091-go](https://github.com/rabbitmq/amqp091-go) and [rabbitmq-stream-go-client](https://github.com/rabbitmq/rabbitmq-stream-go-client) for rabbitmq. 

If reader becomes the bottleneck, we recommend to try the following methods:

- adjust reader poll options to increase packet size if your messages are small(e.g. <512 bytes)
- check if producers are produce messages fast and stably, consumers can't consume faster than producers produce if there is no messages backlog
- check if there is sufficient available network bandwidth
- add more partitions to kafka topic or add more streams to rabbitmq super stream

It will be useful to adjust reader poll options if your messages are very small, enlarging the poll options means reader can poll more messages from source at once and make them into a packet.

for v2 job yaml config, reader poll options can be set with **POLL**:

```yaml
DATABASE: testdb
...
KAFKA:
  INPUT:
    SOURCE:
      ...
    VALUE:
      COLUMNS:
        ...
      FORMAT: binary
  OUTPUT:
    TABLE: tbl_perf4
  POLL:
    TIMEOUT: 200 // poll timeout
    BATCHSIZE: 4000 // poll batch size, the default value is 200
  ...
```

for v3 job yaml config, reader poll options can be set with **poll**:

```yaml
version: v3
targets:
- gpdb:
    database: testdb
    ...
    tables:
    - table: tbl_perf4
      schema: public
sources:
- kafka:
    ...
    value_content:
      binary:
        source_column_name: c1
    poll:
      reader_poll_size: 4000 // poll batch size, the default value is 200
      time_out: 200 // poll timeout
    task:
      ...
```



### 3.3 throttle improvement

Throttle has an internal queue, it is reader's buffer actually.

for v2 job yaml config, the throttle's queue size can be set with **READ_BUFFER**:

```yaml
DATABASE: testdb
USER: gpadmin
HOST: 127.0.0.1
PORT: 15432
VERSION: 2
KAFKA:
  INPUT:
    SOURCE:
      ...
    VALUE:
      ...
    READ_BUFFER: 50 // throttle's queue size
  OUTPUT:
    ...
```

for v3 job yaml config, the throttle's queue size can be set with **read_buffer**:

```yaml
version: v3
targets:
- gpdb:
    host: 127.0.0.1
    port: 15432
    user: gpadmin
    database: testdb
    ...
sources:
- kafka:
    topic: perf4
    brokers: 127.0.0.1:9092
    read_buffer: 50 // throttle's queue size
    value_content:
      ...
```

if we enlarge the queue, we will not expect to see the throughput increasing greatly, because if the upstream's speed is faster than downstream's speed, the queue will fill up sooner or later. But it may make the throughput more stable.

> note: enlarge throttle's queue size **will increase** the memory usage, so we recommend to adjust the value gradually and observe the changes of memory usage and throughput 

This is an example comparison when queue size is 0 and 256, their peak throughputs are almost same, but job with a larger queue has more stable throughput.

queue size 0:

```
20240807 17:07:39 b0a6f94e 1854879 [DEBUG] [metrics] reader(0.018ms) -> throttle(0.010ms, queue: 0/0) -> batch(0.018ms, 1.92GB, 899.11MB/s) -> gpfdist(0.067ms, wait upstream: 2.439ms)
20240807 17:07:42 b0a6f94e 1854879 [DEBUG] [metrics] reader(0.025ms) -> throttle(0.090ms, queue: 0/0) -> batch(0.045ms, 1.92GB, 723.73MB/s) -> gpfdist(0.082ms, wait upstream: 3.330ms)
20240807 17:07:44 b0a6f94e 1854879 [DEBUG] [metrics] reader(0.017ms) -> throttle(0.064ms, queue: 0/0) -> batch(0.018ms, 1.92GB, 959.73MB/s) -> gpfdist(0.070ms, wait upstream: 2.272ms)
20240807 17:07:46 b0a6f94e 1854879 [DEBUG] [metrics] reader(0.009ms) -> throttle(0.063ms, queue: 0/0) -> batch(0.026ms, 1.92GB, 956.31MB/s) -> gpfdist(0.059ms, wait upstream: 2.292ms)
20240807 17:07:48 b0a6f94e 1854879 [DEBUG] [metrics] reader(0.016ms) -> throttle(0.065ms, queue: 0/0) -> batch(0.021ms, 1.92GB, 772.59MB/s) -> gpfdist(0.068ms, wait upstream: 3.077ms)
20240807 17:07:51 b0a6f94e 1854879 [DEBUG] [metrics] reader(0.016ms) -> throttle(0.065ms, queue: 0/0) -> batch(0.018ms, 1.92GB, 844.05MB/s) -> gpfdist(0.065ms, wait upstream: 2.731ms)
20240807 17:07:53 b0a6f94e 1854879 [DEBUG] [metrics] reader(0.020ms) -> throttle(0.063ms, queue: 0/0) -> batch(0.036ms, 1.92GB, 995.30MB/s) -> gpfdist(0.084ms, wait upstream: 2.145ms)
20240807 17:07:54 b0a6f94e 1854879 [DEBUG] [metrics] reader(0.030ms) -> throttle(0.066ms, queue: 0/0) -> batch(0.028ms, 1.92GB, 1.01GB/s) -> gpfdist(0.087ms, wait upstream: 2.041ms)
```

queue size 256:
```
20240807 17:34:14 b0a6f94e 1855894 [DEBUG] [metrics] reader(0.009ms) -> throttle(1.335ms, queue: 12/256) -> batch(1.371ms, 1.92GB, 1013.56MB/s) -> gpfdist(0.339ms, wait upstream: 1.909ms)
20240807 17:34:16 b0a6f94e 1855894 [DEBUG] [metrics] reader(0.055ms) -> throttle(2.881ms, queue: 10/256) -> batch(4.094ms, 1.92GB, 1.02GB/s) -> gpfdist(0.478ms, wait upstream: 1.708ms)
20240807 17:34:18 b0a6f94e 1855894 [DEBUG] [metrics] reader(0.017ms) -> throttle(2.424ms, queue: 13/256) -> batch(2.451ms, 1.92GB, 1.03GB/s) -> gpfdist(0.335ms, wait upstream: 1.790ms)
20240807 17:34:20 b0a6f94e 1855894 [DEBUG] [metrics] reader(0.024ms) -> throttle(2.849ms, queue: 12/256) -> batch(1.505ms, 1.92GB, 998.63MB/s) -> gpfdist(0.330ms, wait upstream: 1.977ms)
20240807 17:34:22 b0a6f94e 1855894 [DEBUG] [metrics] reader(0.046ms) -> throttle(3.110ms, queue: 13/256) -> batch(1.701ms, 1.92GB, 967.14MB/s) -> gpfdist(0.263ms, wait upstream: 2.153ms)
20240807 17:34:24 b0a6f94e 1855894 [DEBUG] [metrics] reader(0.048ms) -> throttle(3.339ms, queue: 16/256) -> batch(2.088ms, 1.92GB, 943.36MB/s) -> gpfdist(0.372ms, wait upstream: 2.181ms)
20240807 17:34:26 b0a6f94e 1855894 [DEBUG] [metrics] reader(0.019ms) -> throttle(2.580ms, queue: 12/256) -> batch(1.504ms, 1.92GB, 1.00GB/s) -> gpfdist(0.273ms, wait upstream: 1.988ms)
20240807 17:34:28 b0a6f94e 1855894 [DEBUG] [metrics] reader(0.022ms) -> throttle(2.396ms, queue: 11/256) -> batch(1.459ms, 1.92GB, 1.00GB/s) -> gpfdist(0.238ms, wait upstream: 1.975ms)
20240807 17:34:29 b0a6f94e 1855894 [DEBUG] [metrics] reader(0.030ms) -> throttle(2.162ms, queue: 12/256) -> batch(1.491ms, 1.92GB, 1.03GB/s) -> gpfdist(0.256ms, wait upstream: 1.893ms)
```

### 3.4 batch improvement

for v2 job yaml config, batch options can be set in **COMMIT** section:

```yaml
DATABASE: testdb
USER: gpadmin
HOST: 127.0.0.1
PORT: 15432
VERSION: 2
KAFKA:
  INPUT:
    SOURCE:
      BROKERS: 10.121.163.89:9092
      TOPIC: perf4
    ...
  COMMIT:
    MAX_ROW: 500000 // rows limitation
    MINIMAL_INTERVAL: 10000 // time limitation in milliseconds
```

for v3 job yaml config, batch options can be set in **task.batch_size**

```yaml
version: v3
targets:
- gpdb:
    host: localhost
    port: 15432
    user: gpadmin
    database: testdb
   ...
sources:
- kafka:
    topic: test3
    brokers: localhost:9092
    ...
    task:
      batch_size:
        max_count: 500000 // rows limitation
        interval_ms: 10000 // time limitation in milliseconds

```

Batch has a rows limitation and time limitation, batch will be finished whenever any one limitation is reached. In most cases, simply enlarge rows limitation and time limitation will increase the throughput.

> Note: enlarge batch **will not increase** the memory usage, but may increase the delay of the messages being commited.
>
> for example, if rows limitation is set to 5000 and time limitation is set to 10min, the batch starts at 10:00, but there is only 1000 messages in 10:00-10:01 and no messages since then, the 1000 messages will not be committed until 10:10.
>
> So it's better to make the batch large, but not too large, it depends on the source's throughput and how much delay can be tolerated. 

### 3.5 gpfdist improvement

When gpfdist is the bottleneck, there are usually several reasons:

- there is no sufficient bandwidth between gpss and gpdb segments
- gpdb segments pull data with a slower speed, e.g. gpdb segments are quite busy

>There is a GUC (**gp_external_max_segs**) to control how many segments are allowed to connect to single gpfdist for each query. In other word, there could be at most gp_external_max_segs segments that can connect to a single gpfdist server for one query session.  Its default value is 64. If the cluster contains more than 64 segments, you can try to increase this value if needed.

If it is caused by the above reasons, then better to improve the network environment, increase running resources or reduce the load of greenplum cluster.

Another possible reason is the mapping expressions are quite complicated, in this case, try to improve mapping with udf transformer may help, 5.1 shows an example.

## 4 resource estimation

The main resource used by gpss are cpu, memory and network io. 

Generally, when the throughput increases, the resources usage will also increase too, memory usage may also be influenced by message size and throttle queue size.

We test the resource usage with different throughputs as a reference, but the accurate values may still vary according to different environments, so it's better to test in the actual environment.

An idle gpss instance uses 0% cpu and 25MB memory.

| throughput | cpu usage | memory |
| ---------- | --------- | ------ |
| 50MB/s     | 35%       | 75MB   |
| 100MB/s    | 60%       | 110MB  |
| 200MB/s    | 120%      | 165MB  |
| 300MB/s    | 150%      | 175MB  |
| 400MB/s    | 190%      | 175MB  |
| 500MB/s    | 260%      | 185MB  |
| 600MB/s    | 310%      | 185MB  |
| 700MB/s    | 350%      | 220MB  |
| 800MB/s    | 390%      | 220MB  |
| 900MB/s    | 430%      | 230MB  |
| 1000MB/s   | 480%      | 290MB  |

> Test message size is 1KB;
>
> Memory is RES peak usage; 
>
> VIRT and SHARE memory are not included;
>
> The 25MB memory used by idle gpss instance is not included;


## 5 examples

### 5.1 improve gpfdist performance by using UDF transformer

In our example, the old job yaml config is :

```yaml
DATABASE: testdb
...
KAFKA:
  INPUT:
    SOURCE:
      ...
    VALUE:
      COLUMNS:
        - NAME: j
          TYPE: json
      FORMAT: json
    FILTER: (j->>'op') is not null
    ERROR_LIMIT: 1000
  OUTPUT:
    SCHEMA: staging
    TABLE: t1
    MODE: INSERT
    MAPPING:
      - NAME: id
        EXPRESSION: CASE WHEN j->>'op'='d' THEN (j->'before'->>'id')::integer ELSE (j->'after'->>'id')::integer END
      - NAME: a
        EXPRESSION: CASE WHEN j->>'op'='d' THEN (j->'before'->>'a')::bigint ELSE (j->'after'->>'a')::bigint END
      - NAME: b
        EXPRESSION: CASE WHEN j->>'op'='d' THEN (j->'before'->>'b')::integer ELSE (j->'after'->>'b')::integer END
      - NAME: c
        EXPRESSION: CASE WHEN j->>'op'='d' THEN (j->'before'->>'c')::integer ELSE (j->'after'->>'c')::integer END
      - NAME: d
        EXPRESSION: CASE WHEN j->>'op'='d' THEN (j->'before'->>'d')::integer ELSE (j->'after'->>'d')::integer END
      - NAME: e
        EXPRESSION: CASE WHEN j->>'op'='d' THEN j->'before'->>'e' ELSE j->'after'->>'e' END
      - NAME: f
        EXPRESSION: CASE WHEN j->>'op'='d' THEN j->'before'->>'f' ELSE j->'after'->>'f' END
      - NAME: g
        EXPRESSION: CASE WHEN j->>'op'='d' THEN (j->'before'->>'g')::smallint ELSE (j->'after'->>'g')::smallint END
  COMMIT:
    MINIMAL_INTERVAL: 5000
```

The source data format is a nested json. 

Mapping is easier to use, but in this case, it has a performance issue because the json is a little complicated and each time when using expression like `j->'before'->>'a'` in mapping, the json need to be parsed.

The udf transformer is a litter harder to use, but it provides more flexibility, it will be invoked for each row and customers can transform data as they need. All what can be done by mapping can be done by udf transformer too.

In this case, we can cache `j->'before'` to a `jsonb` variable, so we only need to parse the json once and don't need to parse the json for each column.

First we can create an udf like:

```sql
CREATE OR REPLACE FUNCTION staging.transform_t1(o anyelement,properties json) RETURNS table(
    id bigint,
    a bigint,
    b bigint,
    c int,
    d int,
    e text,
    f text,
    g smallint) AS $$
DECLARE
    id bigint;
    a bigint;
    b bigint;
    c int;
    d int;
    e text;
    f text;
    g smallint;
    beforeData jsonb;
    afterData jsonb;
    j jsonb;
BEGIN
    j=$1.j;
    beforeData=j->'before';
    afterData=j->'after';
    if j->>'op'='d' then
        id=(beforeData->>'id')::bigint;
        a=(beforeData->>'a')::bigint;
        b=(beforeData->>'b')::integer;
        c=(beforeData->>'c')::integer;
        d=(beforeData->>'d')::integer;
        e=(beforeData->>'e');
        f=(beforeData->>'f');
        g=(beforeData->>'g')::smallint;
    else
        id=(afterData->>'id')::bigint;
        a=(afterData->>'a')::bigint;
        b=(afterData->>'b')::integer;
        c=(afterData->>'c')::integer;
        d=(afterData->>'d')::integer;
        e=(afterData->>'e');
        f=(afterData->>'f');
        g=(afterData->>'g')::smallint;
end if;
RETURN query select
    id,
    a,
    b,
    c,
    d,
    e,
    f,
    g;
END;
$$ LANGUAGE plpgsql EXECUTE ON ALL SEGMENTS;
```

then change the job yaml config file to use the udf transformer:

```yaml
DATABASE: testdb
...
KAFKA:
  INPUT:
    SOURCE:
      ...
    VALUE:
      COLUMNS:
        - NAME: j
          TYPE: jsonb
      FORMAT: json
    FILTER: j->>'op' is not null
    ERROR_LIMIT: 1000
  OUTPUT:
    SCHEMA: staging
    TABLE: t1
    MODE: INSERT
    TRANSFORMER:
      TRANSFORM: transform_t1
      COLUMNS:
        - id
        - a
        - b
        - c
        - d
        - e
        - f
        - g
  COMMIT:
    MINIMAL_INTERVAL: 5000
```
