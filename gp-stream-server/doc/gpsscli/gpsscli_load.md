## gpsscli load

Load data from kafka into greenplum

### Synopsis

Load data from kafka into greenplum

```
gpsscli load [config file] [flags]
```

### Options

```
  -f, --force                          force load config when submitting a job which is already running
      --force-reset-earliest           continue to load from earliest available message
      --force-reset-latest             continue to load from new messages
      --force-reset-timestamp string   continue to load from offset corresponding to the input timestamp, the timestamp should be millisecond format
  -h, --help                           help for load
      --name string                    job's name
      --partition                      display progress info by partition
  -p, --property stringToString        Specify a value to set for a property in the config file (default [])
      --quit-at-eof                    quit after reading kafka EOF
  -s, --show                           show loading progress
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

