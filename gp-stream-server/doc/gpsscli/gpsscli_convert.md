## gpsscli convert

converts V1/V2 style config yaml file to new style yaml file

### Synopsis

when submitting a job, gpss has V1/V2 style config file,
but these config files's structure is different from the gpss open proto file.
So we provide a tool to help customers convert V1/V2 config file to new style
config file whose structure is the same as the open proto.
if flage --edit-in-place(-i) is set, the origin file will be replaced

```
gpsscli convert <file.yaml | /path/file.yaml> [flags]
```

### Options

```
  -i, --edit-in-place   convert the file in place
  -h, --help            help for convert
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

