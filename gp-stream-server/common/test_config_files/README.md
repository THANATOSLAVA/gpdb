# gpss server configuration

These json files are used for gpss server.

## case-insensitive

All fields are case insensitive.

ex: `ListenAddress`, `listenaddress` and  `LISTENADDRESS` are equal.

## A complete example

```json
{
    "ListenAddress": {
        "Host": "",
        "Port": 5000,
        "Certificate": {
            "CertFile": "server.crt",
            "KeyFile": "server.key",
            "CAFile": "rootCA.pem"
        }
    },
    "Gpfdist": {
        "Host": "gpss",
        "Port": 5001,
        "ReuseTables": false,
        "BindAddress": "127.0.0.1"
    },
    "Shadow" : {
        "Key": "long live friendship"
    },
    "Logging": {
        "BackendLevel": "debug",
        "FrontendLevel": "debug"
    },
    "Monitor": {
        "Prometheus": {
            "Listening": "0.0.0.0:5001"
        }
    },
    "JobStore": {
        "File": {
            "Directory": "/test/path"
        }
    }
}
```

## fields illustration

- [ ] ListenAddress
- [ ] Gpfdist
- [ ] Shadow
- [x] Logging
- [x] Monitor
- [ ] JobStore

## Logging

Logging specifics the gpss logging level for backend and frontend.
backend is usually the log file, ex: gpss server log/ gpsscli log and etc.
frontend is the command line ouput, ex the standard output of gpsscli command.

### **valid levels**

Both backend and frontend can be set to one of these levels below:

- debug
- info
- warn/warning
- error

### default values

The default logging field is empty which means that the levels of backend and frontend are determined by the binary uses it.

Currently, we have three binaries can using the json file: gpss, gpsscli and gpkafka.

Refer to the [story](https://www.pivotaltracker.com/story/show/173603306) to find the default values for each binary.

## Monitor

The monitor field is used to monitor the gpss program.

Currently, we only only Prometheus flag which provides a port for a Prometheus server to pull metrics.

`Monitor.Prometheus.Listening` specifics the listen address.

### default values

The default monitor values is empty which means that gpss program won't export a port for a Prometheus server.

### valid config

1. without `Monitor`

2. without `Monitor.Prometheus`

    ```json
        "Monitor": {}
    ```

3. with `Monitor.Prometheus.Listening`

    ```json
        "Monitor": {
            "Prometheus": {
                "Listening": "0.0.0.0:5001"
            }
        },
    ```

### invalid config

1. with `Monitor.Prometheus.Listening`, but value is empty

    ```json
        "Monitor": {
            "Prometheus": {
                "Listening": ""
            }
        },
    ```
