## gpss

gpss command starts a greenplum stream server

### Synopsis

gpss command starts a greenplum stream server that 
include a gpfdist sever and a rpc server

```
gpss <config file> [flags]
```

### Options

```
      --debug-port string   enable pprof debug server at specified port
      --gpss-host string    gpss host address (default "127.0.0.1")
      --gpss-port string    gpss host port (default "5000")
  -h, --help                help for gpss
  -l, --log-dir string      log directory, default is $HOME/gpAdminLogs
      --verbose             enable debug log
```

