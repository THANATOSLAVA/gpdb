# gpservice

A utility for initializing, managing and monitoring services, as well as scheduling tasks in the Greenplum Database 
environment.


## <a id="section2"></a>Synopsis 

```
gpservice [command]

Available Commands:
  delete      De-register services and cleanup related files
  help        Help about any command
  init        Initialize gpservice as a systemd service
  start       Start the hub service
  status      Display status of hub service
  stop        Stop hub service
  task        Greenplum serviceability task scheduler

Flags:
  -h, --help      Help for gpservice
      --verbose   Provide verbose output

Use "gpservice [command] --help" for more information about a command.

gpservice init [--gphome] [--hub-port] [--log-dir] [--verbose]
gpservice start [--verbose]
gpservice status [--verbose]
gpservice delete [--verbose]
gpservice stop [--verbose]


Task Scheduler : 

gpservice task [flags] [command]

Available Commands:
  execute     Instantly execute the configured gpservice task
  export      Display current gpservice tasks configuration in yaml format
  pause       Pause the scheduled gpservice tasks
  resume      Resumes the configured gpservice tasks operation
  schedule    Add, update and delete gpservice tasks
  status      Display execution status of configured gpservice tasks

Use "gpservice task [command] --help" for more information about a command.

gpservice task schedule [--config-file <string>] [--delete-all] 
    [--pause <strings>] [--pause-all] [--verbose]

gpservice task export [--verbose]
gpservice task status [--detail] [--name <strings>] [--verbose]
gpservice task pause [--all] [--force] [--graceful] [-h] [--name <strings>] [--verbose]
gpservice task resume [--all] [-h] [--name <strings>] [--verbose]
gpservice task execute [--name <string>] [--verbose]

```

## <a id="section3"></a>Description 

The `gpservice` utility is used for initializing, managing, and monitoring services created in the Greenplum environment,
as well as scheduling tasks. gpservice is a platform that helps different parts of a distributed system communicate
effectively. 

**Hub**
- The hub is the main server running on the main machine.
- It listens to requests from external tools (like a command-line interface).

The [`gpservice task`](gpservice-task.html.md) is a Greenplum serviceability task scheduler designed to execute
repetitive tasks  while monitoring their status and execution within a Greenplum Database-aware environment. 

### This utility performs the following tasks:
 - [**Initialize gpservice**](#section4) ( gpservice init )
 - [**Controlling Hub Services**](#section5) ( gpservice [start/stop] )
 - [**Monitoring Service Status**](#section6) ( gpservice status )
 - [**Greenplum Serviceability Task Schedule**](gpservice-task.html.md)r ( gpservice task )
-  [**De-Register Service**](#section7) ( gpservice delete )

## <a id="section4"></a>Initialize gpservice
Initializes Greenplum services (hub) as systemd services, enabling efficient process management.
 This is one-time activity required to generate the required configuration for the hub.

```bash
gpservice init         # It will initialize gpservice  
gpservice init --help  # to view the config options for gpservice 
```

>  Note : 
> - **Systemd** permissions are required to create the service. 
> - After running `gpservice init`, the configuration and default log file will be created.


>  **Limitation :**  
> - The `gpservice init` command is expected to initialize only on the coordinator. Simultaneous initialization on a 
> standby coordinator or other machine is not yet supported.  


#### Flag Options for `gpservice init`

| **Flag**                  | **Description**                                                                            | **Default Value**          |
|---------------------------|--------------------------------------------------------------------------------------------|----------------------------|
| `--gphome`                | Path to the Greenplum installation directory.                                              | `/usr/local/greenplum-db6` |
| `--hub-port`              | Port on which the hub should listen.                                                       | `4242`                     |
| `--log-dir`               | Path to the Greenplum log directory.                                                       | `~/gpAdminLogs`            |
#### Example 
1. Basic Initialization without TLS
    ```commandline
    gpservice init 
    ```

4. Basic Initialization with custom port,log directory, gphome location  
    ```bash
    gpservice init \
      --hub-port 5000 \
      --log-dir /var/log/gpdb \
      --gphome /usr/local/greenplum-db
    ```
## <a id="section5"></a> Controlling Hub Service
Hub Service can be controlled and monitored using the following command:
```
gpservice [start/stop] 
```
Example :
- `gpservice start` starts the hub service
- `gpservice stop` stops the hub service


## Monitoring Service Status <a id="section6"></a>
To check the status of the services, you can use the following command:
```bash 
gpservice status
``` 
This command reports the status of the hub service.


## De-Register Service  <a id="section7"></a> 
De-register services and cleanup related files like configurations, logs, and related files associated with gpservice.
```bash
gpservice delete 
```
> **Warning**: 
> 
>1. This action is irreversible. 
>2. It will stop all services and remove required configurations.


> **Note:**
> Deleting service doesn't delete task schedule configuration.
> For deleting task read [delete tasks](gpservice-task.html.md#delete-tasks) information before deleting service.

## <a id="section10"></a>See Also
[gpservice-task](gpservice-task.html.md), [gpctl-init](gpctl-init.html.md),[gpssh-exkeys](gpssh-exkeys.html), [Initializing Greenplum Database](../../install_guide/init_gpdb.html).