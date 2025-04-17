#! /bin/bash
set -ex

SEGMENT_HOSTS=$1

docker exec -it cdw /gpdb-scripts/cluster-initialize-with-gpinitsystem.sh "$SEGMENT_HOSTS"

set +ex
