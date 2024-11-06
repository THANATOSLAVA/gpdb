#!/usr/bin/env bash

set -ex

# shellcheck source=/dev/null
source "$CI_REPO_DIR/common/entry_common.sh"
install_perl_packages

yum install -y bc

create_fake_gpdb_src
start_gpdb

dir_path=$(dirname "$0")
isolation2_path="$dir_path"/../tests/isolation2
install_pg_isolation2_regress "$isolation2_path"
install_tap_tests
