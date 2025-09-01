# Scheduling Automatic Recovery for the Greenplum Database Cluster

The `gpservice task` scheduler can automate the Greenplum database segment recovery operations to reduce
manual intervention and improve cluster reliability. This topic provides guidance for configuring
automatic recovery tasks using `gprecoverseg`.

The following is a sample task configuration for scheduling automatic recovery. Add this configuration
to your existing task configuration file or create one if not present, and schedule the tasks again to enable automatic recovery:

```yaml
- name: autorecover_job
  cmd: $GPHOME/bin/gprecoverseg -a -b 64 -B 16
  schedule: '* */2 * * *'
  log_command_error: true
  log_command_output: true
```

## Task Configuration Parameters

| Parameter  | Value                         | Description                             |
|------------|-------------------------------|-----------------------------------------|
| `name`     | `autorecover_job`             | Unique identifier for the recovery task |
| `cmd`      | `gprecoverseg -a -b 64 -B 16` | Main recovery command                   |
| `schedule` | `* */2 * * *`                 | Run every 2 hours                       |

## gprecoverseg command options

| Option   | Description                              | Recommended Value              |
|----------|------------------------------------------|--------------------------------|
| `-a`     | Automatic mode (no user interaction)     | Always use for scheduled tasks |
| `-b N`   | Segments per host to recover in parallel | Based on host capacity         |
| `-B N`   | Number of hosts to work on in parallel   | Based on cluster size          |
| `-d DIR` | Master data directory                    | Master data directory          |

For more information, see [gprecoverseg](gprecoverseg.html.md).

## Managing the Automatic Recovery

Refer to these sections for instructions on managing automatic recovery.


### Enable the Automatic Recovery

To enable automatic recovery:

1. Save the existing task configuration in a file by running:

   ```console
   gpservice task export >> task_config.yaml
   ```

2. Add the given sample `autorecover_job` configuration to the file `task_config.yaml`.
3. Edit the configuration parameters as required.
4. Ensure that the current shell has the environment set. For example, `PGPORT`,
   `MASTER_DATA_DIRECTORY`, and `GPHOME` must be set correctly.
5. Schedule the tasks by running:

   ```console
   gpservice task schedule --config-file task_config.yaml
   ```

6. Update `autorecover_job` task configuration by editing the task configuration file and then by running the `gpservice task schedule` command again.

### Check the Status of Automatic Recovery

To check the status of automatic recovery:

1. Check the status of `autorecover_job` by running:

   ```console
   gpservice task status --name autorecover_job
   ```

2. Get information about the current status and history of the last 10 executions by running:

   ```console
   gpservice task status --name autorecover_job --detail
   ```

### Pause the Automatic Recovery

To temporarily pause, the automatic recovery, run:

```console
gpservice task pause --name autorecover_job
```

The history of the last 10 executions is maintained. View the history by running the `gpservice task status` command.

### Delete the Automatic Recovery Task

The automatic recovery task deletion process deletes the task and the associated history.

1. Pause the `autorecover_job` tasks by running:

   ```console
   gpservice task pause --name autorecover_job
   ```

2. Save the existing task configuration in a file by running:

   ```console
   gpservice task export >> task_config.yaml
   ```

3. Edit `task_config.yaml` to remove the section pertaining to `autorecover_job`.

4. Schedule the tasks by running:

   ```console
   gpservice task schedule --config-file task_config.yaml
   ```

### Performance Considerations

- **Start conservatively**: Use the `gprecoverseg` command, which is typically used to recover the cluster in your environment.
- **Monitor system resources**: Higher parallelism uses more CPU, memory, and I/O.
- **Consider network bandwidth**: Recovery operations transfer data between segments.

### Scheduling Recommendations

- **Frequency**: Adjust based on your RTO requirements.
- **Timing**: Avoid peak business hours for aggressive recovery operations.
- **Coordination**: Pause the automatic recovery task during backup or maintenance window by
  running the command `gpservice task pause --name autorecover_job`.

> **Important** Ensure that the environment variables `GPHOME`, `MASTER_DATA_DIRECTORY`, and `PGPORT` are set properly before running the `gpservice task schedule` command.

## Scheduling Cluster Rebalance

Cluster rebalance operation can temporarily impact active workloads by aborting in-flight queries.
Therefore, it's recommended to schedule these operations during periods of low cluster utilization, such as weekends or maintenance windows.

To automatically rebalance the cluster every Saturday, add the following task to your `task_config.yaml`:

```yaml
- name: autorebalance_job
  cmd: $GPHOME/bin/gprecoverseg -r -a -b 2 -B 2
  schedule: '0 10 * * 6'
  log_command_error: true
  log_command_output: true
```

Above example schedules the rebalance operation to run at 10:00 AM every Saturday. Edit the task
configuration based on your requirement and schedule by running the `gpservice task schedule`
command.

## Using Pre and Post Hooks

Pre and post hooks are commands or scripts that can be configured to run before and after the main task command. This provides greater flexibility for automating tasks. For example, you can use hooks to send notifications, perform cleanup operations, or integrate with other monitoring systems.

-   `pre_hook`: A command or script that runs before the main `cmd`. If the `pre_hook` fails (returns a non-zero exit code), the main `cmd` and `post_hook` will not be executed.
-   `post_hook`: A command or script that runs after the main `cmd` has completed. If the main `cmd` fails (returns non zero status), `post_hook` will not be executed.

### Example: Using Hooks for Notifications

In this example,
a `pre_hook` sends an email notification to log start of the recovery process
and a `post_hook` sends an email notification with the status of the recovery.

First, create a script to send notifications, for example `/home/gpadmin/send_notification.sh`:

```bash
#!/bin/bash
SUBJECT=$1
MESSAGE=$2
echo "$MESSAGE" | mail -s "$SUBJECT" admin_email@example.com
```

Make the script executable: `chmod +x /home/gpadmin/send_notification.sh`.

Next, update your `task_config.yaml` to include the hooks:

```yaml
- name: autorecover_job
  cmd: $GPHOME/bin/gprecoverseg -a -b 64 -B 16
  schedule: '* */2 * * *'
  log_command_error: true
  log_command_output: true
  pre_hook: /home/gpadmin/send_notification.sh "Starting Automatic Segment Recovery" "The autorecover_job is about to start."
  post_hook: /home/gpadmin/send_notification.sh "Automatic Segment Recovery Finished" "The autorecover_job has finished. Check logs for details."
```

In this configuration:
-   Before `gprecoverseg` runs, the `pre_hook` executes `send_notification.sh` to send an email indicating that the recovery process is starting.
-   After `gprecoverseg` finishes, the `post_hook` is triggered to send another email, notifying that the process has completed.

## <a id="section10"></a> See also

- [gpservice](gpservice.html.md)
- [gpssh-exkeys](gpssh-exkeys.html)
- [Initializing Greenplum Database](../../install_guide/init_gpdb.html)
