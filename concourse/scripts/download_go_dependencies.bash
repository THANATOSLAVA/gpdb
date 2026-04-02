#!/bin/bash

set -e

set +x
# Add auth token to git url so we can pull a private module
git config --global \
url."https://oauth2:${GIT_TOKEN}@github.gwd.broadcom.net/TNZ".insteadOf \
"https://github.gwd.broadcom.net/TNZ"

set -x
export GOPATH=$(pwd)
export PATH=$PATH:${GOPATH}/bin

pushd gpdb_src/gpMgmt/bin/go-tools/gpservice
  make vendor
popd

pushd gpdb_src/gpMgmt/bin/go-tools/gpctl
  make vendor
popd
