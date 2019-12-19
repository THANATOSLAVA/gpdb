#!/bin/bash
set -eox pipefail

export ORDERED_VERSIONS=$@

function run_cross_load_test() {
    source /usr/local/greenplum-db/greenplum_path.sh
    source /opt/rh/devtoolset-6/enable
    cd /tmp/build
    export GOPATH=`pwd`/gopath
    export PATH=$GOPATH/bin:/tmp/build/confluent-5.0.0/bin:$PATH
    export PGPORT=15432
    cd gopath/src/github.com/pivotal/gp-stream-server/end2end/multi_host/crossload
    export PKG_CONFIG_PATH=/usr/local/gpfmt/lib/pkgconfig
    ginkgo -v
}

function _main() {
  run_cross_load_test
}

_main