#!/bin/bash

pushd /opt

wget --no-check-certificate https://ftp.gnu.org/gnu/binutils/binutils-2.27.tar.gz
tar xvf binutils-2.27.tar.gz
cd ./binutils-2.27
./configure --prefix=/opt/binutils-2.27/build
make -j
make install
popd
