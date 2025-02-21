#!/bin/bash

set -eux -o pipefail

ccp_src/scripts/setup_ssh_to_cluster.sh

scp cluster_env_files/hostfile_all cdw:/tmp

ssh -n cdw "
    set -eux -o pipefail

    export PATH=/usr/local/go/bin:\$PATH
    source /usr/local/greenplum-db-devel/greenplum_path.sh

    cd /home/gpadmin/gpdb_src/gpMgmt/bin/go-tools/
    ./ci/scripts/generate_ssl_cert_multi_host.bash

    cd /home/gpadmin/gpdb_src/gpMgmt/bin/go-tools/gpservice
    make integration FILE=/tmp/hostfile_all UTILITY=${utility} PACKAGE=${package}
"
