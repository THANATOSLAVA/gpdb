## gpsscli

gpsscli is client command utility for the Greenplum Stream Server.

### Synopsis

gpsscli provides subcommands to manage Greenplum Stream Server load jobs
and to view job status, progress, and history.

```
gpsscli [flags]
```

### Options

```
      --color              enable log colors. if --csv-log is true, will ignore  --color option
      --config string      gpsscli JSON configuration file
      --csv-log            enable csv log formatter in frontend log
      --gpss-host string   gpss host address (default "127.0.0.1")
      --gpss-port string   gpss host port (default "5000")
  -h, --help               help for gpsscli
  -l, --log-dir string     log directory, default is $HOME/gpAdminLogs
      --no-check-ca        allow connections to gpss server without certs
      --verbose            enable debug log
  -v, --version            show version information
```

### SEE ALSO

* [gpsscli convert](gpsscli_convert.md)	 - converts V1/V2 style config yaml file to new style yaml file
* [gpsscli dryrun](gpsscli_dryrun.md)	 - dryrun a job by yaml file
* [gpsscli list](gpsscli_list.md)	 - List gpss jobs and status
* [gpsscli load](gpsscli_load.md)	 - Load data from kafka into greenplum
* [gpsscli progress](gpsscli_progress.md)	 - progress loading data from kafka into greenplum
* [gpsscli put](gpsscli_put.md)	 - Remote load data into greenplum
* [gpsscli remove](gpsscli_remove.md)	 - Remove job from stream server
* [gpsscli shadow](gpsscli_shadow.md)	 - shadow your password using the shadow key in config or a default key
* [gpsscli start](gpsscli_start.md)	 - Start loading data from kafka into greenplum
* [gpsscli status](gpsscli_status.md)	 - Show GPSS job status
* [gpsscli stop](gpsscli_stop.md)	 - Stop a gpss job or all jobs
* [gpsscli submit](gpsscli_submit.md)	 - Submit a job which loads data from kafka into greenplum
* [gpsscli wait](gpsscli_wait.md)	 - Wait a gpss job until stop

