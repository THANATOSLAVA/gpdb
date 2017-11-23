# gpss
Greenplum Stream Server

## How to setup golang environment

    GOPATH
    PATH

## How to resolve dependency

gpss use golang dep to manage dependencies.

To get golang dep binary

    go get -u github.com/golang/dep/cmd/dep

To initialize dependency management using dep, run below in root directory first

    dep init

To resolve dependency

    dep ensure

To add a new dependency:

    dep ensure -add github.com/foo/bar

Other useful commands:

    dep status
    dep ensure -update github.com/another/project
    dep ensure -update

## How to run test

Install ginkgo BDD test framework

    go get github.com/onsi/ginkgo/ginkgo
    go get github.com/onsi/gomega

Run test

    make test

Get coverage report

    make coverage

## How to generate golang rpc code

Download protobuf compiler(protoc) [here](https://github.com/google/protobuf/releases), and add protoc to PATH

Download protobuf golang plugin by

    go get -u github.com/golang/protobuf/protoc-gen-go


Run

    make proto
