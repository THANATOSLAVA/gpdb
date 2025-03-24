#! /bin/bash
set -ex

BUILD=${2:-"source"}

if [ $BUILD != "rpm" ] && [ $BUILD != "source" ]; then
	echo "Invalid argument: $BUILD"
	exit 1
fi

# Install and prepare for GPDB
while read host; do
	docker exec ${host} /gpdb-scripts/install-and-prep-for-gpdb.sh $BUILD
done </tmp/allhosts

docker exec -it cdw /gpdb-scripts/create-gpdb-cluster.sh "$1"

# FIXME:
#if [[ -z "$4" ]]; then
#	docker exec -it cdw /gpdb-scripts/create-gpdb-cluster.sh "$1"
#	docker exec -it cdw /gpdb-scripts/run_behave_tests.sh "$3"
#else
#	docker exec -it -e LANG=C.UTF-8 -e LC_CTYPE=C.UTF-8 -e LC_NUMERIC=C.UTF-8 -e LC_TIME=C.UTF-8 -e LC_COLLATE=C.UTF-8 cdw /gpdb-scripts/run_integration_tests.sh "$3" "$4"
#fi
