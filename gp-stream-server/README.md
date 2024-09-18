# Introduction

This doc is a quick start guide about how to build a minimal gpss to evaluate. 

## Prepare

---

### Greenplum

You need a Greenplum binary to build the extension. Either a product version from Pivnet or binary built from source code is OK. Suggest to use the latest Greenplum version.
Assume you install an official 6.21.0 RPM with following command

```bash
sudo yum -y install greenplum-db-6.21.0-rhel7-x86_64.rpm
```

### GNU tools for Centos 7

Let's install required tools first. You can skip this step if you have a gcc that support c99 by default.

```bash
sudo yum install -y centos-release-scl wget git xz-devel patch curl-devel cyrus-sasl-devel rpm-build
sudo yum install -y devtoolset-7
```

### GNU tools for Centos 8 & 9

Let's install required tools first. You can skip this step if you have a gcc that support c99 by default.

```bash
sudo dnf install -y wget git xz-devel patch curl-devel cyrus-sasl-devel rpm-build
sudo dnf -y groupinstall "Development Tools"
```

### Source code

Suppose you have enough permission to access the source code.

```bash
git clone git@github.com:pivotal/gp-stream-server.git
cd gp-stream-server
```

### Golang tool

We use 1.19.1:

```bash
wget https://dl.google.com/go/go1.19.1.linux-amd64.tar.gz
tar xzf go1.19.1.linux-amd64.tar.gz -C $GOROOT
```

### Other Dependencies

- **cmake** (version >= `3.13`). Use your package tool to install it or follow [Installing Cmake](https://cmake.org/install/).
We use 3.17.3 here

```bash
wget https://github.com/Kitware/CMake/releases/download/v3.17.3/cmake-3.17.3-Linux-x86_64.tar.gz
sudo tar xzf cmake-3.17.3-Linux-x86_64.tar.gz -C /opt/
```

### Environment

Now we have everything to build gpss. The last step is to setup the environment.

```bash
export PATH=/opt/go/bin:/opt/cmake-3.17.3-Linux-x86_64/bin:$PATH
source /usr/local/greenplum-db/greenplum_path.sh
# Only for CentOS 7
scl enable devtoolset-7 bash
```

## Build

---

### Create build directory and initialize the cmake build:

```bash
# cd gp-stream-server
mkdir -p build && cd build && cmake ..
```

### Build extensions:

```bash
# Under the build directory
cmake --build extensions -j
```

### Install extensions to the gpdb directory:

```bash
# Under the build directory
cmake --build extensions --target install
```

### Build gpss, gpsscli and gpkafka:

```bash
# Under the build directory
cmake --build . -j
```
If need to enter github password, you need to run:
`go clean -modcache`

Then execute the following:
```
export GOPRIVATE=*.gwd.broadcom.net/*
git config --global --add url."git@github.gwd.broadcom.net:".insteadOf "https://github.gwd.broadcom.net/"
```
### Build kafkacat:
```bash
# Under the build directory
make kafkacat
```

You can build a specific target only, to list all available targets:

```bash
# Under the build directory
make help
```

To see more information about building extensions alone, see [extensions' README](extensions/README.md).

### Create installation packages

```bash
# Under the build directory
# Create gppkg package (build target needs to be executed first)
# After 'make', 'make kafkacat' and 'cmake --build extensions'
make gppkg

# Build ETL package
make etlpkg

# Build tarball
make tarpkg
```

## Start gpss server

---

``` bash
./gpss gpss_server_config.json
```

For description about gpss server config, please refer to [server config's README](common/test_config_files/README.md)


## Run single job

---

If the `gpss` complains about finding `librdkafka.so`:

> ./gpss: error while loading shared libraries: librdkafka.so.1: cannot open shared object file: No such file or directory

Add the so file path to `LD_LIBRARY_PATH`:

```bash
export LD_LIBRARY_PATH=<cmake_build_dir>/3rdparties/lib:$LD_LIBRARY_PATH
```

Suppose that you have a Kafka topic with json message and you want to insert them to the `data` column of `testjson` table.

Sample job definition is below:

```yaml
DATABASE: test
USER: gpadmin
HOST: mdw
PORT: 5432
VERSION: 2
KAFKA:
   INPUT:
      SOURCE:
        BROKERS: kafkahost:9092
        TOPIC: testjson
      VALUE:
        COLUMNS:
          - NAME: c1
            TYPE: json
        FORMAT: json
      ERROR_LIMIT: 0
   OUTPUT:
      TABLE: testjson
      MAPPING:
         data: c1
   COMMIT:
      MINIMAL_INTERVAL: 2000
```

Quickest way to test Kafka ingestion is to run `gpkafka load job.yaml`.
Enjoy!
