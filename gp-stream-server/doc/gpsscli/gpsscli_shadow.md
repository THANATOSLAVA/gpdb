## gpsscli shadow

shadow your password using the shadow key in config or a default key

### Synopsis

shadow command shadows your password using the key in config.json
or a default key which is hadden.
Using AES256 and the CBC mode to encrypt and decrypt.

```
gpsscli shadow [flags]
```

### Options

```
  -h, --help   help for shadow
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

