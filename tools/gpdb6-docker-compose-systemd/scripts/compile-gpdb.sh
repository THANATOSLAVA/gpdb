#! /bin/bash
set -ex

cd /gpdb_src
./configure --prefix=/usr/local/greenplum-db --without-zstd --disable-gpcloud --enable-debug --enable-depend --disable-orca --with-python --enable-orafce --disable-gpfdist --enable-cassert
export GOFLAGS="-buildvcs=false"
make -j8
