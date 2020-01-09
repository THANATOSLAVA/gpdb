## gpsscli history

show gpsscli job loading history

### Synopsis

show gpsscli job loading history

```
gpsscli history [config file] [flags]
```

### Options

```
  -h, --help                         help for history
      --show-commit-history string   all: print all commit history
                                     latest: print commit history of last batch
                                      (default "latest")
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

