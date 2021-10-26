## gpsscli put

Remote load data into greenplum

### Synopsis

Remote load data into greenplum

```
gpsscli put [config file] [flags]
```

### Options

```
  -h, --help   help for put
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

