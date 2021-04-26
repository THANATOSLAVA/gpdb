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
      --clear-job-store     clear JobStore before gpss starts
      --color               enable log colors. if --csv-log is true, will ignore  --color option
  -c, --config string       gpss json configuration file. it's preferred to be set.
      --csv-log             enable csv log formatter in frontend log
      --debug-port string   enable pprof debug server at specified port
  -h, --help                help for gpss
  -l, --log-dir string      log directory, default is $HOME/gpAdminLogs
      --verbose             enable debug log
```

