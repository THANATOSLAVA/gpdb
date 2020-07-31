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
      --config string                  gpss json configuration file. it's preferred to be set.
      --debug-port string              enable pprof debug server at specified port
  -f, --force                          force load config when submitting a job which is already running
      --force-reset-earliest           continue to load from earliest available message
      --force-reset-latest             continue to load from new messages
      --force-reset-timestamp string   continue to load from offset corresponding to the input timestamp, the timestamp should be millisecond format
      --gpfdist-host string            gpfdist host address. it will override the value of gpss config.
      --gpfdist-port int32             gpfdist host port. it will override the value of gpss config.
  -h, --help                           help for load
      --name string                    job's name
  -p, --parameter stringToString       Specify a value to set for a variable in the config file (default [])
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

