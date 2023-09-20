#!/usr/bin/env bash

set -ex

# shellcheck source=/dev/null
source "$CI_REPO_DIR/common/entry_common.sh"

create_fake_gpdb_src

start_gpdb

install_pg_isolation2_regress
