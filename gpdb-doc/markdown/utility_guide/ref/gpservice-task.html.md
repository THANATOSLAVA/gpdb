# gpservice task 

The `gpservice task` is a Greenplum serviceability task scheduler designed to execute repetitive tasks while monitoring their status and execution within a Greenplum Database-aware environment.


## <a id="section2"></a>Synopsis 

```
gpservice task [flags] [command]

Available Commands:
  execute     Instantly execute the configured gpservice task
  export      Display current gpservice tasks configuration in yaml format
  pause       Pause the scheduled gpservice tasks
  resume      Resume the configured gpservice tasks operation
  schedule    Add, update and delete gpservice tasks
  status      Displays execution status of configured gpservice tasks

Available flags: 
  --show-env Show current task environment
  --help     Show help for gpservice task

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
The Greenplum serviceability task scheduler is a powerful tool designed to automate, monitor, and manage recurring maintenance and operational tasks in Greenplum Database environments. This tool reduces manual intervention and enhances serviceability by providing a robust framework for task execution and orchestration.

Users often face challenges with recurring operations, such as:
- Running utilities like `gprecoverseg` to recover and rebalance clusters.
- Performing disaster recovery operations, such as continuous data replication to a recovery site.

Tasks that demand regular attention and manual effort can turn into a significant challenge. The task scheduler addresses this by providing a robust mechanism to automate, schedule, and orchestrate workflows, ensuring reliability and ease of use.

`gpservice task` provides the ability to execute additional operations before or after a task.

- Pre-hook: Command to be run before the main command. (e.g., checking cluster health).
- Post-hook: Command to be run after the main command. 

The Greenplum serviceability task scheduler empowers users to handle critical tasks effortlessly, improving overall cluster management and reliability.

> **Note** To schedule and run the task, `gpservice` must initialize [`gpservice init`](gpservice.html.md#section4) and start the [hub](gpservice.html.md#section5)  service [`gpservice start --hub`]. 
 
#### Basic Features
  - **Scheduling**: Add, update, delete, or pause tasks using YAML configuration.
  - **Instant Task Execution**: Execute tasks on-demand.
  - **Predefined Hooks**: Use pre-hooks and post-hooks for custom operations.
  - **Dynamic Status Reporting**: Monitor task execution and status.
  - **Export Task Configuration**: Export and view task configurations in YAML format for review or reuse.
  - **Pause and Resume**: Manage tasks easily with graceful, forceful, or all-task options.


`gpservice task `requires a task configuration file in YAML format to schedule a task. A sample initialization
configuration file can be found at the following location:
`$GPHOME/docs/cli_help/gpconfigs/gpservice_task_configuration_template.yaml`.

#### Task Configuration File Guidelines
The configuration file must follow the YAML format.

#### Parameters
- **`name`**: A unique identifier for the task. It must be alphanumeric and can include spaces or underscores. Maximum length: 80 characters.
- **`cmd`**: The main command to be executed (e.g., Greenplum utilities). 
             If the `cmd` main command fails and returns a non-zero value, the `post_hook` will not be executed. 
- **`schedule`**: Specifies the task schedule time. 
  - The **``schedule``** option in configuration file uses the standard cron syntax, in which * means "run every time period",
and a specific number means "but only at this time":

     ```
             ┌───────────── min (0 - 59)
             │ ┌────────────── hour (0 - 23)
             │ │ ┌─────────────── day of month (1 - 31) or last day of the month ($)
             │ │ │ ┌──────────────── month (1 - 12)
             │ │ │ │ ┌───────────────── day of week (0 - 6) (0 to 6 are Sunday to
             │ │ │ │ │                  Saturday, or use names; 7 is also Sunday)
             │ │ │ │ │
             │ │ │ │ │
             * * * * *
    ```
- **`pre_hook`** (Optional): A command to be executed before the main command.
If this command fails and its exit status is a non-zero value, neither the main `cmd` nor the `post_hook` will be executed.
- **`post_hook`** (Optional): A command to be executed after the main command.
- **`log_command_error`** (Optional): Logs the standard error output of the command. Default: `true`.
- **`log_command_output`** (Optional): Logs the standard output of the command. Default: `false`.

#### Task Configuration File Example

````yaml
#  gpservice task configuration file sample
#
# Note that if the commands specified in pre_hook or cmd fail, then the execution for that run will be stopped and the
# entire task will be re-run again at the next scheduled interval

################################################################################################################
# Task 1:
################################################################################################################
# task name should be unique and can only contain alpha numeric characters, spaces and underscores. Maximum supported length is 80 characters.
- name: sample_task_1

  # (Optional) pre-hook command.
  # Pre hook command to be run before the main command
  pre_hook: echo "Execute the Pre-hook"

  # (Mandatory) main greenplum command.
  cmd: gprecoverseg --help

  # (Optional) post-hook command.
  # Post hook command to be run after the main command
  post_hook: echo "Execute the Post-hook"

  # (Optional) log command's stderr
  # Applies to pre_hook, cmd and post_hook commands
  # Default: true
  log_command_error : false

  # (Optional) log command's stdout
  # Applies to pre_hook, cmd and post_hook commands
  # Default: false
  log_command_output : true

  # (Mandatory) cron Job Style schedule. See cron docs for more details
  # Schedule value must be provided in double quotes " " or single quote ' '
  # Following example is to make the task run every minute from Mon-Fri
  schedule: '* * * * 0-4'

################################################################################################################
# Task 2:
################################################################################################################
- name: sample_task_2
  pre_hook: echo "Execute the Pre-hook"
  cmd: gprecoverseg --help
  post_hook: echo "Execute the Post-hook"
  log_command_error : false
  log_command_output : true
  schedule: '* * * * 5-6'
````

While adding new tasks, deleting tasks, or updating the tasks, the current environment variables are preserved and utilized during the execution of task's pre-hooks, post-hooks and main command.

The task environment also gets updated when the user deletes all tasks by executing the command `gpservice task schedule --delete-all`.

The `gpservice task schedule` command will show a difference of current task environment and newly updated environment while scheduling.

The following example shows scheduling tasks with the above task configuration file and environment variable applied to all tasks:

  ```bash
  export COORDINATOR_DATA_DIRECTORY=<coordinator_env_location>
  export PGPORT=<coodinator-port> 
  gpservice task schedule --config-file <config-file-name> 
  ```
Preference will be given to the variables defined with the command.

The following example shows setting specific environment variables if required for an individual task for command parameter in task configuration file:

  ```yaml
    cmd : export COORDINATOR_DATA_DIRECTORY=<coordinator_env_location> & gprecoverseg -a 
  ```

**Examples Where Pre-hook and Post-hook Can Be Useful:**
* **Determining and Recovering the Greenplum Segment Status and Recovering:**
  - `pre_hook`: Use a command to check the status of Greenplum database segments (e.g., with `gpstate -e`) to determine if any segments are down.
  - `cmd` : Automatically recover those segments that are down using the `gprecoverseg` utility.
  This ensures that recovery actions are triggered only when segments are down, improving the reliability of the cluster without manual intervention.

* **Creating Backups and Copying Data:**
  - `pre_hook`: Perform preparatory tasks such as verifying cluster health or validating disk space before taking a backup.
  - `cmd`: Use `gpbackup` to create a backup of a specified database or table.
  - `post_hook`: Transfer the backup data to a secure location using `rsync` or similar tools, ensuring data safety and accessibility.

    
## Getting Started Basic Command Syntax of Task Scheduler

Run the following command to start the command syntax of the task scheduler:

```bash
gpservice task [command] [flags]
```
### Available Flags
| Flag         | Description                                      |
|--------------|--------------------------------------------------|
| `--show-env` | Shows a list of current task environment.           |

### Available Commands

| Command   | Description                                      |
|-----------|--------------------------------------------------|
| `execute` | Instantly execute a specified task.              |
| `export`  | Export current task configurations in YAML.      |
| `pause`   | Pause one or more tasks with various options.    |
| `resume`  | Resume paused tasks.                             |
| `schedule`| Add, update, or delete task configurations.      |
| `status`  | Display the status of current or past task runs. |

Use `gpservice task [command] --help` for more details on each command.


#### Examples 

`gpservice task [command]`  

##  Scheduling Tasks (`schedule`)

The `schedule` command is used to add, update, or delete tasks based on the [task configuration](#task-configuration-file-guidelines) file. By default, 
any newly added tasks are scheduled immediately.

   > **Note** Task environment will be updated  every time you schedule the tasks. Even if there's no change in the tasks, current shell environment variables will be updated based on current environment. This environment will be applicable for all task commands, pre-hook and post-hooks. When there is no change in the environment and the tasks, no updates will be made.


To pause a task explicitly, you can use the `--pause flag` for a specific task or the `--pause-all` flag to pause all tasks.

### **Examples**
1. To add a new task, add the task entry in the task configuration and run below command.

    ```bash
       gpservice task schedule --config-file /path/to/config.yaml
    ```
    
   * Example:  

        ```
        gpservice task schedule --config-file $GPHOME/docs/cli_help/gpconfigs/gpservice_task_configuration_template.yaml 
        ```

   > **Limitation** If the hub service goes down or stops, all tasks are automatically paused. If the hub service is restarted, you must resume all tasks manually.  
   
   > **Task Environment** `gpservice task schedule` command saves current environment from the shell and uses when tasks are run.

2. To pause all the tasks added as part of initial configuration.

    ```bash
    gpservice task schedule --config-file /path/to/config.yaml --pause-all
    ```
   
3. To pause a single/multiple task added as part of initial configuration, provide a comma-separated task name as part 
of '--pause' flag.

    ```bash
    gpservice task schedule --config-file /path/to/config.yaml --pause "sample_task_1,sample_task_2"
    ```
   
4. To update any existing configured task, modify the task configuration as required and run the following command.

    ```bash
     gpservice task schedule --config-file /path/to/updated/task_config.yaml
    ```
    > **Note** All task configuration update will get updated after the current scheduled execution cycle.
   
5. To delete all the configured tasks added as part of initial configuration, run the following command.

    ```bash
    gpservice task schedule --delete-all
    ```
    > **Note** Before invoking the `--delete-all` option, ensure that there are no active scheduled tasks. If there are one or more scheduled tasks, they must be paused before they can be deleted.

6. To delete a single task, remove the task entry from the task configuration and run below command.
    ```bash
    gpservice task schedule --config-file /path/to/updated/task_config.yaml
    ```
    > **Note**: Any old tasks that are deleted in the updated configuration should not be in the scheduled state.

7. To only update the environment without updating the tasks, set the current environment and use the `gpservice task schedule --config-file <config-file>` command with the same config file as before.

    ```bash
   # Schedule tasks for first time
   gpservice task schedule --config-file task-config-file1.yaml

   # Update required shell variables
   export PGPORT=7000
   export COORDINATOR_DATA_DIRECTORY=/data/qddir/

   # Use the same task configuration file as before, execute task schedule again
   gpservice task schedule --config-file task-config-file1.yaml
    ```
## View Task Configuration (`export`)

Use the `export` command to export the current task configuration in YAML format for review or reuse for updating schedule task.

```bash
gpservice task export
```
### Examples

1. Exporting task to update task configuration.
    ```bash
   gpservice task export > /path/to/updated/task_config.yaml
   # Update the schedule task configuration .
   gpservice task schedule --config-file /path/to/updated/task_config.yaml
   ```

## Viewing Task Environment (`--show-env`)
Use the `--show-env` flag under `gpservice task` to view current gpservice common task environment used for executing tasks. When tasks are added, deleted or updated using `gpservice task schedule` command, environment gets updated. Current task environment can be viewed with the following command:

   ```bash
   gpservice task --show-env
   ```


## Pausing Tasks (`pause`)

Use `pause` to pause scheduled gpservice tasks. The pause operation for gpservice tasks is a serialized process, pausing one task at a time.

### Examples

1. To pause single task say "sample_task_1", pass the task name to `--name` option.

    ```bash
    gpservice task pause --name sample_task_1
    ```
   
2. To pause multiple tasks say sample_task_1 and sample_task_2, pass the tasks name to --name option. 

    ```bash
    gpservice task pause --name "sample_task_1,sample_task_2"
    ```
   > Tasks are paused sequentially: sample_task_1 will be paused first, followed by sample_task_2.
   
3. To pause all tasks which is schedule.

    ```bash
    gpservice task pause --all
    ```

There are three pause modes for running tasks:  
- **`--force`**: Forcefully kills the entire process group for the triggered task and all its children on the same host by sending a `SIGKILL` signal, and then pauses it. It has the highest priority.
- **`--graceful`**: Terminates the entire process group for the triggered task and all its children on the same host by sending a SIGTERM signal, and then pauses it.
- **Default** (none of the above two flags are specified): Waits until the running task completes and then pauses it. Default mode has the lowest priority.

To pause a specific task gracefully, run the following command:

```bash
gpservice task pause --name sample_task_1 --graceful
```

## Resuming Tasks (`resume`)

Use `resume` to restart tasks according to their schedules. The resume operation for gpservice tasks is a serialized process,
resuming one task at a time.

### Examples

1. To resume single task say sample_task_1, pass the task name to the `--name` option.

    ```bash
     gpservice task resume --name sample_task_1
    ```

2. To resume multiple task say sample_task_1 and sample_task_2, pass the tasks name as comma separated values to `--name` option.

    ```bash
    gpservice task resume --name "sample_task_1,sample_task_2"
    ```
    > **Note** The resume operation is carried out sequentially, in the order of the given task list.
   
3. To resume all tasks which are paused, run below command.

    ```bash
     gpservice task resume --all
    ```

## Monitoring Task Status (`status`)

Use `status` to display execution status of configured gpservice tasks.

### Examples

1. To display the current status of gpservice tasks run below command.

    ```bash
    gpservice task status
    ```

2. To get more detailed information about previous 9 execution status, run the following command and also
to see more information on current running task.

    ```bash
    gpservice task status --detail
    ```
    The logs for failed operations can be found at the following location:
     `~/gpAdminLogs/greenplum-<version>/gpservice_hub_<time>.log`

3. To get filtered output for a specific task run below command. 

    ```bash
     gpservice task status --name task_name1,task_name2
    ```

## Execute a Task Immediately (`execute`)

Use `execute` to instantly execute the configured gpservice task.

### Example

1. Executes the configured 'sample_task_1' task immediately
    ```bash
    gpservice task execute --name sample_task_1
    ```
    > **Limitations** 
    > - Only one task can be executed at a time using the `execute` command.
    > - If the scheduled task is in a running state, attempting to execute the same task will still execute it.
    > - Executing a task using the `execute` command does not affect the status of scheduled tasks.

> **Limitation**
> - Deleting [hub](gpservice.html.md#section7) service doesn't delete task schedule configuration.
> - For deleting tasks, see [delete tasks](gpservice-task.html.md#delete-tasks) information before deleting service.

## <a id="section10"></a>See Also
[gpservice](gpservice.html.md), [gpctl-init](gpctl-init.html.md),[gpssh-exkeys](gpssh-exkeys.html), [Initializing Greenplum Database](../../install_guide/init_gpdb.html).