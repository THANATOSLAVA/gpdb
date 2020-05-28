## gpsscli progress

progress loading data from kafka into greenplum

### Synopsis

progress loading data from kafka into greenplum

```
gpsscli progress [job name | job ID] [flags]
```

### Options

```
  -h, --help        help for progress
      --partition   display progress info by partition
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

