#! /bin/bash

set -eux -o pipefail

su - gpadmin <<EOF
source /usr/local/greenplum-db/greenplum_path.sh
[ -f ~/env.sh ] && source ~/env.sh
export PATH=/usr/local/go/bin:\$PATH
export GPHOME=/usr/local/greenplum-db

mkdir -p /home/gpadmin/.config/systemd/user
cd /home/gpadmin/
/gpdb_scripts/generate_ssl_cert_multi_host.bash
cd /gpdb_src/gpMgmt/bin/go-tools/
make integration FILE=/gpdb_scripts/configs/allhosts UTILITY="${utility}" PACKAGE="${package}"
EOF
