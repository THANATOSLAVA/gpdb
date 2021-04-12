## gpsscli submit

Submit a job which loads data from kafka into greenplum

### Synopsis

Submit a job which loads data from kafka into greenplum

```
gpsscli submit [config file] [flags]
```

### Options

```
  -f, --force                     force load config when submitting a job which is already running
  -h, --help                      help for submit
      --name string               job's name
  -p, --property stringToString   Specify a value to set for a property in the config file (default [])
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

