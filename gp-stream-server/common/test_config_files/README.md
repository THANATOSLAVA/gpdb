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
            "CAFile": "rootCA.pem",
            "MinTLSVersion": "1.3"
        }
    },
    "Gpfdist": {
        "Host": "gpss",
        "Port": 5001,
        "ReuseTables": false,
        "BindAddress": "127.0.0.1",
        "Certificate": {
            "CertFile": "server.crt",
            "KeyFile": "server.key",
            "CAFile": "rootCA.pem",
            "MinTLSVersion": "1.3"
        }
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
    },
    "ServerID": "server1",
    "KeepAlive": {
        "MaxConnectionIdle": "1m",
        "Time": "30s",
        "Timeout": "5s",
        "MinTime": "5s",
        "PermitWithoutStream": true
    }
}
```

## fields illustration

- [ ] ListenAddress
- [ ] Gpfdist
- [x] Certificate
- [ ] Shadow
- [x] Logging
- [x] Monitor
- [ ] JobStore
- [x] ServerID
- [x] KeepAlive

## Certificate

Certificate is used to enabled TLS support in gpss. It's valid for both ListenAddress and Gpfdist.

- CertFile: Server certificate file in pem format
- KeyFile: Private key file in pem format
- CAFile: Trusted root CA certificate file in pem format
- MinTLSVersion: Minimum TLS version allowed. Default is 1.0. It can be used to filter out relatively weak cipher suites.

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
## ServerID

ServerID indicates the GPSS server's identity if multiple servers are deployed for loading data in parallel.
### default value
ServerID is an optional configuration. Its default value is empty.

## KeepAlive

KeepAlive are used for configuring gRPC keepalive parameters on the server-side.
For how to configure keepalive, see [grpc-go keepalive](https://github.com/grpc/grpc-go/blob/master/Documentation/keepalive.md) for options.

**Note:** keepalive can't control the connection between GPSS and GPDB, it is only about the gRPC connection from client to GPSS server.

### default value
If all or partial keepalive fields are empty, the default value is same as [gRPC keepalive default value](https://pkg.go.dev/google.golang.org/grpc/keepalive)