## gpsscli dryrun

dryrun a job by yaml file

### Synopsis

Prepare a batch of Kafka messages for the exteranl table without doing the any insert operation.
Then print SQLs that gpss will run.
It is useful if user need to diagnose a failed job.

```
gpsscli dryrun [flags]
```

### Options

```
  -h, --help                    help for dryrun
      --include-error-process   include error handling process in dryrun command
```

### Options inherited from parent commands

```
      --color              enable log colors. if --csv-log is true, will ignore  --color option
      --config string      gpsscli JSON configuration file
      --csv-log            enable csv log formatter in frontend log
      --gpss-host string   gpss host address (default "127.0.0.1")
      --gpss-port string   gpss host port (default "5000")
  -l, --log-dir string     log directory, default is $HOME/gpAdminLogs
      --no-check-ca        allow connections to gpss server without certs
      --verbose            enable debug log
  -v, --version            show version information
```

### SEE ALSO

* [gpsscli](gpsscli.md)	 - gpsscli is client command utility for the Greenplum Stream Server.

