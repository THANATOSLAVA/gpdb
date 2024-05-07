# 1.Background

GPSS has always been a stand-alone service since it is released. So it's quite limited when we talk about fault tolerance, horizontal scaling. As the job count increases gradually, the stand-alone architecture results in many inconviniences. For example: 

1. When we want to manage many jobs which may exceed the resource limitation of single host, we must start multi gpss instances on multi hosts and divide jobs to different gpss instances manually. 
2. If we want to utilize the resources of multi hosts as much as possible, we need to make a plan of how to allocate jobs to multi hosts carefully.
3. When a gpss instance crashes because hardware failure or software bug, we need to start a new instance on another host and resubmit all jobs.

So we want to upgrade gpss to a distributed service to achieve the following goals:

- job auto scheduling
  - we can submit a job to gpss cluster, the job will be scheduled automatically to some members to run it
  - the cluster should schedule jobs fairly, or at least, not too skewed
- support horizontal scaling
  - when a gpss instance joins the cluster, jobs should be reallocated among the cluster to make full use of the resources of the entire cluster
- support fault tolerance
  - jobs can't be stored locally in gpss memory anymore, they should be stored in a high available metadata service, so even if one gpss leaves the cluster, the jobs are not lost
  - when any member of gpss cluster leaves the cluster, the jobs allocated to it should be reallocated to other members

# 2.System design overview

![architecture](doc/cluster-architecture.png)

The above is the architecture of distributed gpss. It contains two mainly parts: gpss cluster and etcd cluster.

## 2.1 etcd cluster

 [Etcd](https://etcd.io/) is a distributed, reliable key-value store for the most critical data of distributed systems. It's better to deploy at least 3 etcd instances to achieve high availability.  Etcd cluster has the following responsibilities in our architecture:

- as a metadata storage to store:
  - job infos
  - gpss instance infos
  - cluster level configs
- as a distributed coordination service to help:
  - elect gpss coordinator
  - publish gpss coordinator leaving events
  - publish worker joining/leaving events
  - publish job events

## 2.2 gpss cluster

The gpss instances in a cluster are divided into 2 roles according to their responsibilities, we call them **gpss coordinator** and **gpss worker.**

### 2.2.1 gpss coordinator

When a gpss instance starts, it's a worker. But if it detects there's no coordinator in the cluster. It tries to become the coordinator. We call this procedure **coordinator election**. 

gpss coordinator has the following responsibilities:

- when an instance becomes coordinator, it queries all jobs and all workers from etcd cluster, allocate jobs among workers and schedule to run jobs 
- accept and process gpsscli requests, update job to etcd
- watch job events
- watch worker events
  - if a new worker joins the cluster, it reallocates the jobs and tries to assign some jobs to the new worker
  - if a worker leaves the cluster, it reallocates the jobs and assigns jobs to other workers

### 2.2.2 gpss worker

gpss workers are ordinary gpss instances which are not elected as a coordinator. 

gpss worker has the following responsibilities:

- watch coordinator events
  - if coordinator leaves the cluster, try to become the new coordinator
- accept and process gpsscli requests, update job to etcd
- accept coordinator requests to run/stop jobs dispatched from coordinator


# 3.Quickstart 

## 3.1 deploy etcd

You can deploy a single node etcd quickly according to [this doc](https://etcd.io/docs/v3.5/quickstart/).

But if you want to deploy for a production environment, we recommend to deploy a multi nodes cluster according to [this doc](https://etcd.io/docs/v3.5/op-guide/clustering/).

## 3.2 deploy gpss instances

You need to create a config file for each gpss instance first. There's a new "Cluster" section in config file for cluster configs.

An example config looks like this:

```json
{
  "Cluster": {
    "Id": "dev",
    "Host": "xxx.xxx.xxx.xx",
    "Port": 5001,
    "Etcd": {
      "Endpoints": ["localhost:2379"],
      "DialTimeout": 5,
      "UserName": "user",
      "Password": "pass",
      "Certificate": {
        "CAFile": "certs/ca.crt",
        "CertFile": "certs/etcd.crt",
        "KeyFile": "certs/etcd.key"
      }
    }
  },
  "ListenAddress": {...},
  "Gpfdist": {...}
}
```

| #                | description                                                  | default value  |
| ---------------- | ------------------------------------------------------------ | -------------- |
| Id               | the id of the cluster<br>gpss instances which connect to same etcd and have same cluster id will form a cluster | ""             |
| Host             | host of this gpss instance<br>host will be registered to etcd when gpss instance starts<br>gpss cluster members will use this host to communicate with each other<br>it's not intended to be used outside the cluster, so **it should be a LAN address**<br>if not set, gpss will find a proper host automatically<br>**note**: if deployed on k8s, host will always be pod ip, this config will be ignored | ""             |
| Port             | port used to listen cluster grpc requests<br>gpss coordinator will establish a grpc connection to gpss worker with worker's **host:port**<br>it should be used only inside cluster, there's no need to expose this port outside | 5001           |
| Etcd.Endpoints   | endpoints of etcd cluster members                            | localhost:2379 |
| Etcd.DialTimeout | dial timeout in seconds when gpss instance sends request to etcd | 5              |
| Etcd.UserName    | if etcd requires authentication with user name and password,<br>specify the user name here<br>you can leave it empty if authentication is not required | ""             |
| Etcd.Password    | if etcd requires authentication with user name and password,<br/>specify the password here<br/>you can leave it empty if authentication is not required | ""             |
| Etcd.Certificate | if etcd requires TLS, specify the certs here<br>you can leave it empty if TLS is not required | null           |

Assuming the config file you created is /tmp/gpss-instance-1.json, then you can start gpss instance with:

`gpss -c /tmp/gpss-instance-1.json`

The logs look like:

```
[WARN] can't reuse tables when cluster mode is enabled, the config will be ignored
20240416 11:11:14 - 32057 [INFO] using config file: cluster-instance-1.json
20240416 11:11:14 - 32057 [INFO] config file content:
{"ListenAddress":{"Host":"","Port":5010,"DebugPort":5013,"Certificate":null},"Gpfdist":{"Host":"rabbitmq-1","Port":5011,"ReuseTables":false,"Certificate":null,"BindAddress":"0.0.0.0"},"logging":{},"cluster":{"id":"dev","port":5012}}
20240416 11:11:14 - 32057 [INFO] gpss-listen-address-prefix: :5010
20240416 11:11:14 - 32057 [INFO] init instance, instance id:523d4c6b-b61e-4dd5-bd84-f51d45b71ebe, cluster id:dev
20240416 11:11:14 - 32057 [INFO] config Cluster.Etcd is missing, use default etcd config:{Endpoints:[localhost:2379] DialTimeout:5 UserName: Password: Certificate:<nil>}
20240416 11:11:14 - 32057 [INFO] [cluster event] instance joins, instance id:523d4c6b-b61e-4dd5-bd84-f51d45b71ebe, cluster:dev
20240416 11:11:14 - 32057 [INFO] initialize cluster config informer, add /gpss/dev/configs/instance.rpc-timeout:10
20240416 11:11:14 - 32057 [INFO] initialize cluster config informer, add /gpss/dev/configs/scheduler.global-rescheduling-threshold:100
20240416 11:11:14 - 32057 [INFO] initialize cluster config informer, add /gpss/dev/configs/scheduler.inspection-interval:10
20240416 11:11:14 - 32057 [INFO] initialize cluster config informer, add /gpss/dev/configs/scheduler.job-lease-timeout:60
20240416 11:11:14 - 32057 [INFO] initialize cluster config informer, add /gpss/dev/configs/session.timeout:10
20240416 11:11:14 - 32057 [WARNING] [Cluster.Host] is unspecified, use host: 10.117.190.125, please specify it manually in config file if it's unexpected
20240416 11:11:14 - 32057 [INFO] create session with timeout: 10s
...
20240416 11:11:14 - 32057 [INFO] session connected, lease:7587872855518817843
20240416 11:11:14 - 32057 [INFO] put instance, instance:[id:523d4c6b-b61e-4dd5-bd84-f51d45b71ebe, host:10.117.190.125, port:5010], lease: 7587872855518817843
20240416 11:11:14 - 32057 [INFO] start campaigning coordinator
20240416 11:11:14 - 32057 [INFO] start watching coordinator
20240416 11:11:14 - 32057 [INFO] [cluster event] coordinator changed, coordinator:523d4c6b-b61e-4dd5-bd84-f51d45b71ebe
20240416 11:11:14 - 32057 [INFO] [cluster event] instance is promoted to coordinator
20240416 11:11:14 - 32057 [INFO] start periodic inspection, round:1
20240416 11:11:14 - 32057 [INFO] stop campaigning coordinator
```

Some important cluster specific logs have the prefix **[cluster event]**, e.g.

```
20240416 11:11:14 - 32057 [INFO] [cluster event] instance joins, instance id:523d4c6b-b61e-4dd5-bd84-f51d45b71ebe, cluster:dev
20240416 11:11:14 - 32057 [INFO] [cluster event] coordinator changed, coordinator:523d4c6b-b61e-4dd5-bd84-f51d45b71ebe
20240416 11:11:14 - 32057 [INFO] [cluster event] instance is promoted to coordinator
```

# 4.Main features

## 4.1 list instances

use the following command to list all cluster instances:

`gpsscli list instance `

the output looks like this in my dev cluster with 3 instances on same host

```
ClusterId Id       Host             Port                                            Role            Jobs    Age
dev      302c1866  10.117.190.125   5020[grpc],5021[gpfdist],5022[cluster]          worker          1       10m59s
dev      42fb0ca4  10.117.190.125   5030[grpc],5031[gpfdist],5032[cluster]          worker          0       10m59s
dev      523d4c6b  10.117.190.125   5010[grpc],5011[gpfdist],5012[cluster]          coordinator     0       10m59s
```

Although instances have different roles(coordinator/worker), there is no difference when they handle requests from gpsscli, so you can use `--gpss-host` and `--gpss-port` to specify any gpss instance to handle the request, not necessarily gpss coordianator. 

You can use some reverse proxy(e.g. nginx) to load balance requests to all instances for convience.

When deployed on k8s, a service is created automatically to handle gpsscli requests.

## 4.2 submit/list/start/stop jobs

You can still use gpsscli submit/list/start/stop commands, 

Now let's see some examples.

First let's submit a job and check its status with`gpsscli submit kafka_job1.yml --gpss-port 5010`

then`gpsscli list --all --gpss-port 5010`

the output is:

![architecture](doc/ch4_1.png)

Its status is **JOB_SUBMITTED** now.

Now let's start the job with `gpsscli start kafka_job1 --gpss-port 5010` then list again.

the output is:

![image-20240416151454493](doc/ch4_2.png)

Its status is **JOB_RUNNING** and it is running on instance `832d6598-9f31-4f6b-bf98-9f2f0156300f`.

> note: The job will transfer to **JOB_PENDING** status when it's started, then transfer to **JOB_RUNNING** when it's scheduled to run on some instance. Because the scheduling progress happens very fast, so we can't catch **JOB_PENDING** status here. If the job can't be scheduled, e.g. there's no gpss worker available, the job will stay in **JOB_PENDING** status.

Then let's stop the job with `gpsscli stop kafka_job1 --gpss-port 5010` and list again

![image-20240416152413730](doc/ch4_3.png)

## 4.3 fault tolerance

Fault tolerance is performed automatically inside the cluster without user's intervention. In the following sections, we will show several different scenarios and see what will happen in the cluster. 

### 4.3.1 fault tolerance when coordinator crashes

In this example, we start 3 instances and start 1 job, we can see **e51a033b** is coordinator and the job is running on worker **7ce493a3**

![image-20240417144558514](doc/ch4_4.png)

Now let's kill coordinator and see what will happen.

![image-20240417144906904](doc/ch4_5.png)

We can see **7ce493a3** is elected as new coordinator and the job is rescheduled to worker **c490c458**

### 4.3.2 fault tolerance when worker crashes

In this example, we start 3 instances and start 1 job, we can see **7ce493a3** is coordinator and the job is running on worker **c490c458**

![image-20240417145309978](doc/ch4_6.png)

Now let's kill worker **c490c458** and see what will happen.

![image-20240417145755570](doc/ch4_7.png)

We can see the job is rescheduled to another worker **8a12446d**

## 4.4 horizontal scaling 

When there're too many jobs running on current cluster, you can add new gpss instance to the cluster, coordinator will reschdule some jobs to the new instance to make the workload more balanced. 

Coordinator will also check the workload periodically, if the workload is too skewed(>scheduler.global-rescheduling-threshold), it will reschedule the jobs too.

![image-20240417161028737](doc/ch4_8.png)

In this example, there're 3 jobs running on worker **087c7d62**.

Now let's start a new instance to see what will happen.

![image-20240417161407677](doc/ch4_9.png)

Now we can see a job(kafka_job3) is rescheduled to the new instance **da301f48**

## 4.5 cluster level configs

There're some cluster level configs which will influent cluster's behavior. They don't belong to any single gpss instance or any single job.

We store gpss cluster configs in etcd with path **/gpss/<cluster-id>/configs/<config-name>**

| #    | name                                        | description                                                  | type | default |
| ---- | ------------------------------------------- | ------------------------------------------------------------ | ---- | ------- |
| 1    | **session.timeout**                         | a gpss instance is treated to leave the cluster <br>if it doesn't keep alive with etcd cluster for session.timeout seconds | int  | 5       |
| 2    | **scheduler.global-rescheduling-threshold** | the threshold to trigger a global rescheduling, (0,100]      | int  | 80      |
| 3    | **scheduler.inspection-interval**           | how many seconds should scheduler wait before next inspection is triggered | int  | 10      |
| 4    | **scheduler.job-lease-timeout**             | how many seconds is the job lease effective.<br>if worker can't extend lease anymore after it's timeout,<br> it must stop running the job,<br>coordinator guarantees the job will not be rescheduled until the lease is timeout | int  | 10      |
| 5    | **instance.rpc-timeout**                    | the rpc timeout in seconds between cluster instances         | int  | 3       |

Currently there's no **gpsscli** commands to change cluster level configs, but you can change them with **etcdctl** if needed.

# 5.Limitation and known issues

## 5.1 gpsscli progress

gpsscli progress command is not supported now in cluster mode

# 6. FAQs

## 6.1 will message be lost or duplicated if job is rescheduled to another worker?

No.

Because we save the consuming history(message offset) in gpdb history table, history is committed together with data in one transaction.

## 6.2 will same job be executed simultaneously on 2 workers in some special scenario(e.g. network partition)?

<img src="doc/ch6_1.png" alt="image-20240417152602970" style="zoom:80%;" />

In the above example, if there's a network partition between worker2 and other members of cluster, will job2 be rescheduled to worker1, so job2 is running simultaneously on worker1 and worker2?

The answer is no.

We introduced a lease mechanism. When worker is going to run a job, it must acquire a lease first, each lease has a timeout, the worker must extend the lease periodically to ensure it's not expired during running the job. If worker can't extend the lease and it's timeout, the worker must stop running the job. Coordinator will not try to reschedule the job to another worker until the lease is expired.

## 6.3 Is cluster size fixed or dynamic?

Cluster size is dynamic. You can expand or shrink the cluster size dynamically as needed.

Instances which connect to same etcd and have same cluster id will join the same cluster. 

When a instance is stopped gracefully, it will leave the cluster explicitly. 

When a instance is crashed, it will be treated as leaving the cluster after **session.timeout** seconds.
