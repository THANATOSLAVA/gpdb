# Introduction
  This doc is a quick start guide about how to build a minimal gpss to evaluate. It doesn't support avro, SSL and Kerberos but it is enough for end to end test with json format. If you want to go deep about how to build the full featured gpss, please refert [this](README.devel.md) and its concourse scrpit [here](concourse/scripts)
# Prepare

## Greenplum
You need a Greenplum binary to build the extension. Either a product version from Pinvet or binary built from source code is OK. Assume you install an official 6.4.0 RPM with following command
```bash
sudo yum -y install greenplum-db-6.4.0-rhel7-x86_64.rpm
```

## GNU tools
Take CentOS 7 as example. Let's install required tools first. you can  skip this step if you have a gcc that support c99 by default.
```bash
sudo yum install -y centos-release-scl wget git
sudo yum install -y devtoolset-7
```

## Source code
Suppose you have enough permisson to access the source code.
```bash
git clone git@github.com:pivotal/gp-stream-server.git
```

## Golang tool
We use 1.14 here
```bash
wget https://dl.google.com/go/go1.14.linux-amd64.tar.gz
tar xzf go1.14.linux-amd64.tar.gz
```

## Dependencies
GPSS depends on some C libraries. Let's install one by one. We would install them on a seperated folder (/home/gpadmin/dependencies) to avoid conflict with others. You can change the `prefix` config parameter accordingly.

### protobuf
Now only protobuf 3.5.1 is supported
```bash
wget https://github.com/protocolbuffers/protobuf/releases/download/v3.5.1/protobuf-all-3.5.1.tar.gz
tar xzf protobuf-all-3.5.1.tar.gz
cd protobuf-3.5.1
./configure  --prefix=/home/gpadmin/dependencies/ --with-pic
make -j4 && make install
```

### pkg-config
golang depends on pkg-config to find required dependencies.
```bash
wget https://pkg-config.freedesktop.org/releases/pkg-config-0.29.2.tar.gz
tar xzf pkg-config-0.29.2.tar.gz
cd pkg-config-0.29.2
./configure --prefix=/home/gpadmin/dependencies/ --with-internal-glib
make -j2 && make install
```

### librdkafka
This step is not needed if you use a Greenplum production package (the rpm from pivnet) because it ships librdkafka already. If you build your own Greenplum from source code, then building librdkafka is needed.
This librdkafka  disable all extra features (Kerberos, SSL, etc)
```
git clone https://github.com/edenhill/librdkafka.git --branch v1.1.0 --single-branch --depth 1 -b v1.1.0 librdkafka
cd librdkafka
./configure --prefix=/home/gpadmin/dependencies/ --disable-ssl --disable-gssapi --disable-sasl --disable-lz4-ext --disable-lz4
make -j4 && make install
```

## Environment 
Now we have everything to build gpss. The last step is to setup the environment.
```bash
source /usr/local/greenplum-db/greenplum_path.sh
export PATH=/home/gpadmin/dependencies/bin:/home/gpadmin/go/bin:$PATH
export LD_LIBRARY_PATH=/home/gpadmin/dependencies/lib:$LD_LIBRARY_PATH
```

# Build
## Sync golang package
```bash
cd gp-stream-server
make prepare
```

## Build gpss
```bash
# scl enable devtoolset-7 bash 
make quick
make installquick 
```
You would need `sudo` to run the last command if you use the official distribution. You should enable gcc7 with `scl` if your default gcc doesn't support c99.

# Run single job
Suppose that you have a kafka topic with json message and you want to insert them to the `data` column of `testjson` table.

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
