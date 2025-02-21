# gpservice Architecture

gpservice is a communication platform for a distributed system. It uses a hub-agent model where the hub and agents exchange information through gRPC requests and responses. Both the hub and agents run as gRPC server processes, managed by systemd.

Note: On 6X_STABLE, only the hub is backported, as the gpservice framework is enabled solely to support the task framework. In other words, the agents cannot be created on 6X_STABLE.
### Hub

The hub process is a gRPC server running on the coordinator host, listening to requests from external clients (like the CLI). This process coordinates all tasks to be performed by the agents.


### Supported Platforms on 6X_STABLE
Currently, gpservice is only supported on RHEL8+/ROCKY8+/Ubuntu 18.04+ versions.
Support for other lower versions is limited due to the following reasons.
CentOS7/RHEL7:  is limited as these platforms do not support running systemd services at user level.0
RHEL6/CentOS6: These platforms do not have systemd support.

### How to run gpservice tasks on 6X_STABLE

```
start the gpservice in no-tls mode. By default the gpservice uses no-tls mode
#gpservice init

Start the hub service. Agent service will not be created and started.
#gpservice start

Schedule/pause/execute/
gpservice task schedule --config-file /path/to/config.yaml --pause-all

```

### Agent

The agent process is a gRPC server running on all hosts, including the coordinator host. Only the hub can act as a client to the agent server. This server executes tasks on the respective hosts where they are running.
```
+--------------------------------------+                                               
|                                      |                                               
|        +-------------------+         |                                               
|        |                   |         |                                               
|        |     Utilities     |         |                                               
|        |                   |         |                                               
|        +---------+---------+         |      +---------------------------------------+
|                  |                   |      |                                       |
|                  |                   |      |                                       |
|        +---------v---------+         |      |        +---------------------+        |
|        |                   +---------+------+------->|                     |        |
|        |                   |         |      |        |                     |        |
|        |  gRPC Hub Server  |         |      |        |  gRPC Agent Server  |        |
|        |                   |         |      |        |                     |        |
|        |                   |<--------+------+--------+                     |        |
|        +-----+-------^-----+         |      |        +-----+---------^-----+        |
|              |       |               |      |              |         |              |
|              |       |               |      |              |         |              |
|              |       |               |      |        +-----v---------+-----+        |
|        +-----v-------+-----+         |      |        |    Execute Task     |        |
|        |                   |         |      |        +---------------------+        |
|        |                   |         |      |                                       |
|        | gRPC Agent Server |         |      |                                       |
|        |                   |         |      +---------------------------------------+
|        |                   |         |                   Segment Hosts               
|        +-----+-------^-----+         |                                               
|              |       |               |                                               
|              |       |               |                                               
|        +-----v-------+-----+         |                                               
|        |   Execute Task    |         |                                               
|        +-------------------+         |                                               
|                                      |                                               
|                                      |                                               
+--------------------------------------+                                               
           Coordinator Host
```

## Maintaining the configuration for the services

Currently, all configuration required by `gpservice` is stored in a flat file in JSON format. The default location of this file is the `$GPHOME` environment value and is named `gpservice.conf`. This file is present on all hosts in the same location and contains the `gpservice` configurations mentioned below.

```
hubPort: The port value which the hub server will use (default: 4242)
agentPort: The port on which the agent server will be running (default: 8000)
hostnames: List of all the hosts where the agents need to be initialized
hubLogDir: Directory path where the service log files will be created
serviceName: Prefix which will be used while registering the services with systemd
gphome: Path to the GPDB installation
credentials: If TLS enabled then stores the file paths for the TLS certificates

```

Sample `gpservice.conf` file

```
{
   "hubPort":4242,
   "agentPort":8000,
   "hostnames":[
      "cdw",
      "sdw1",
      "sdw2",
      "sdw3"
   ],
   "hubLogDir":"/home/gpadmin/gpAdminLogs",
   "serviceName":"gpservice",
   "gphome":"/usr/local/greenplum-db",
   "defaultConfig":false,
   "Credentials":{
      "caCert":"/tmp/certificates/ca-cert.pem",
      "serverCert":"/tmp/certificates/server-cert.pem",
      "serverKey":"/tmp/certificates/server-key.pem",
      "tlsEnabled":true
   }
}
```
