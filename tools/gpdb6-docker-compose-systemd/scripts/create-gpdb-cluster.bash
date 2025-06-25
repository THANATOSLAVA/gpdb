#!/bin/bash
# Copyright (c) 2017-Present Broadcom, Inc. or its affiliates

set -eu -o pipefail

SEGMENT_HOSTS=$1

docker exec -it cdw /gpdb_scripts/cluster-initialize-with-gpinitsystem.bash "$SEGMENT_HOSTS"
