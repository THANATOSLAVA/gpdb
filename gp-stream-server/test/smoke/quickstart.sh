#!/bin/bash -xe

//requirement: devtoolset-7, wget, git and pre-installed gpdb

source scl_source enable devtoolset-7

wget -c https://dl.google.com/go/go1.14.linux-amd64.tar.gz
tar xzf go1.14.linux-amd64.tar.gz


# protobuf
pushd .
wget -c https://github.com/protocolbuffers/protobuf/releases/download/v3.5.1/protobuf-all-3.5.1.tar.gz
tar xzf protobuf-all-3.5.1.tar.gz
cd protobuf-3.5.1
./configure  --prefix=/home/gpadmin/dependencies/ --with-pic
make -j4 && make install
popd

# pkg-config
pushd .
wget -c https://pkg-config.freedesktop.org/releases/pkg-config-0.29.2.tar.gz
tar xzf pkg-config-0.29.2.tar.gz
cd pkg-config-0.29.2
./configure --prefix=/home/gpadmin/dependencies/ --with-internal-glib
make -j2 && make install
popd

# librdkafka
pushd .
git clone https://github.com/edenhill/librdkafka.git --branch v1.1.0 --single-branch --depth 1 -b v1.1.0 librdkafka
cd librdkafka
./configure --prefix=/home/gpadmin/dependencies/ --disable-ssl --disable-gssapi --disable-sasl --disable-lz4-ext --disable-lz4
make -j4 && make install
popd

pushd .
git clone git@github.com:pivotal/gp-stream-server.git
cd gp-stream-server
make prepare
make quick
sudo make installquick
popd
