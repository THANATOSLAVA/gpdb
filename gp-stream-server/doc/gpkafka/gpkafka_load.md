## gpkafka load

load command loads a job quickly

### Synopsis

load will be discarded in the future, you should use the gpss and gpsscli command instead.
It's internally a combination of commands including:
start a gpfdist server, submit a job, start the job and show progress of the job

```
gpkafka load <job config yml file> [flags]
```

### Options

```
  -f, --force                          force load config when submitting a job which is already running
      --force-reset-earliest           continue to load from earliest available message
      --force-reset-latest             continue to load from new messages
      --force-reset-timestamp string   continue to load from offset corresponding to the input timestamp, the timestamp should be millisecond format
      --gpfdist-host string            gpfdist host address. If set, it's preferred. (default "localhost")
      --gpfdist-port int32             gpfdist host port. If set, it's preferred. (default 8080)
  -h, --help                           help for load
      --name string                    job's name
      --no-reuse                       job will not reuse the existing external table
      --partition                      display progress info by partition
      --quit-at-eof                    quit after reading kafka EOF
```

### Options inherited from parent commands

```
  -l, --log-dir string   log directory, default is $HOME/gpAdminLogs
      --verbose          enable debug log
```

### SEE ALSO

* [gpkafka](gpkafka.md)	 - gpkafka is a quick start for a kafka load job

