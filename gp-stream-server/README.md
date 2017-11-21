# gpss
Greenplum Stream Server

## How to setup golang environment

```
GOPATH
PATH
```

## How to generate golang rpc code

Download protobuf compiler(protoc) [here](https://github.com/google/protobuf/releases), and add protoc to PATH

Download protobuf golang plugin by
```
go get -u github.com/golang/protobuf/protoc-gen-go
```

Run
```
make proto
```
