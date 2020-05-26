# gpss
Greenplum Stream Server. 
Currently this repository includes both gpss and gpkafka module.

## Code structure
```
├── cert -- SSL certificate used by tests
├── concourse -- Concourse pipeline definition and scripts
├── config -- Sample configs to run gpss
├── extensions -- Formatters of gpss extension
│   ├── avro_fmt -- AVRO type custom formatter for gpdb external table
│   ├── binary_fmt -- Binary type custom formatter for gpdb external table
│   ├── confluent_avro_fmt -- Confluent AVRO type custom formatter for gpkafka
│   ├── delimiter_fmt -- Delimited CSV/text type custom formatter for gpdb external table
│   ├── json_fmt -- JSON type custom formatter for gpdb external table
│   ├── kafka_fmt -- Key-Value custom formatter for gpkafka
│   └── protobuf_fmt -- Protocol buffer custom formatter for gpdb external table
├── fileloader -- Sample tool to load csv file through gpss
├── kafkaload -- Greenplum-Kafka connector code 
│   ├── common -- gpkafka configuration file structure and parser
│   ├── config -- gpkafka sample config file and all config files for unit test and end to end test
│   ├── end2end -- gpkafka end to end test cases
│   └── format -- Generate formatted data for all kinds of formatters
├── mock -- mockgen scripts
├── server -- gpss code
│   ├── api
│   │   └── proto
│   │       ├── c -- Generated c++ code for protobuf data format
│   │       ├── go -- Generated golang code for gpss grpc api
│   │       └── java -- Java maven project to generate the gpss grpc api jar
│   ├── controller -- main server code
│   └── end2end -- gpss end to end test cases
├── test
│   └── regress
│       └── client -- blackbox regression test for gpss
├── utils -- shared golang util libraries
│   ├── db -- Database common operations
│   ├── dbgserver -- HTTP debug server for golang
│   ├── exttable -- external table operations
│   ├── flow -- flow control for gpss and gpkafka
└── └── gpfdist -- gpfdist server
```

## Requirements

 * [librdkafka](https://github.com/edenhill/librdkafka)

## Build

*We are migrating to cmake build system, below steps still works until the project fully switched to cmake. To know more information about cmake & gpss, see [project README](README.md) and [extentions README](extentions/README.md)*

### How to setup golang environment

    GOPATH
    export PATH=`go env GOPATH`/bin:$PATH

### How to resolve dependency

gpss use golang modules to manage dependencies.

To initialize dependency management using go mod, run below in root directory first

    go mod init

To resolve dependency

    go mod vendor

More usages about gomod are [here](https://github.com/golang/go/wiki/Modules)

PS: the current protoc-gen-go tool we are using is v1.2.0, get this tool by
```
go get -u github.com/golang/protobuf/protoc-gen-go
cd ~/go/src/github.com/golang/protobuf/protoc-gen-go
git reset --hard v1.3.4
go install
```

Please keep using this specific version before we plan to upgrade the golang grpc, newer version of
this tool will lead to compile error.

### How to build gpss

```
make gpss
```

### How to build gpkafka

#### build librdkafka
```
  ./configure
  make
  make install
```
#### export PKG_CONFIG_PATH
```
  export PKG_CONFIG_PATH=$PKG_CONFIG_PATH:/path/to/librdkafka/builddir/lib/pkgconfig/
```
#### build gpkafka
```
  make gpkafka
```

### How to make gpss extension

Build all dependencies(Refer to build guide for [avro-c](https://docs.google.com/document/d/1ShLmz_IMumz1yAVMP1ZbW3N0x2IR1vRKs3xZzchFYF0/edit) and [protoc](https://docs.google.com/document/d/1AzldNPRK5Vz3nBjzV1Mivo81HXeWg3CRHHjtQKk5SDE/edit))

Run
```
  make extension
```

## Test

### How to run a linting tool that checks for basic coding errors

Install the linting tool

	make depend

Check code for basic errors

	make lint

### How to run test

Install ginkgo BDD test framework

    go get github.com/onsi/ginkgo/ginkgo
    go get github.com/onsi/gomega

Run gpss regression test

    make regress

Run gpkafka test (**make sure kafka server is started before test**)

    make kafkatest

Get coverage report

    make coverage
    
## RPC API
### Connection 

    connect()
    disconnect()

### Session

    open()
    write()
    close()

#### write

write() might return error while indicates INSERT SQL complete successfully.
One case is if SQL contains LIMIT like "SELECT * FROM exttable LIMIT 10", then
there is no need to write all data, and need to stop earlier.
