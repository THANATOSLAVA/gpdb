## gpsscli start

Start loading data from kafka into greenplum

### Synopsis

Start loading data from kafka into greenplum

```
gpsscli start [job name] [flags]
```

### Options

```
      --force-reset-earliest           continue to load from earliest available message
      --force-reset-latest             continue to load from new messages
      --force-reset-timestamp string   continue to load from offset corresponding to the input timestamp, the timestamp should be millisecond format
  -h, --help                           help for start
      --no-reuse                       job will not reuse the existing external table
      --quit-at-eof                    quit after reading kafka EOF
```

### Options inherited from parent commands

```
      --config string      gpsscli JSON configuration file
      --gpss-host string   gpss host address (default "127.0.0.1")
      --gpss-port string   gpss host port (default "5000")
  -l, --log-dir string     log directory, default is $HOME/gpAdminLogs
      --no-check-ca        allow connections to gpss server without certs
      --verbose            enable debug log
```

### SEE ALSO

* [gpsscli](gpsscli.md)	 - gpsscli is client command utility for the Greenplum Stream Server.

