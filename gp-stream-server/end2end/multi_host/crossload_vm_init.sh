#!/bin/bash
set -exo

export PREV_TAG=$1
export CUR_TAG=$2

ALL_TAGS=(1.2.6 1.3.0 "$PREV_TAG" "$CUR_TAG")
UNIQUE_ORDERED_TAGS=$(echo "${ALL_TAGS[@]}" | tr ' ' '\n' | sort -u | tr '\n' ' ')
echo "$UNIQUE_ORDERED_TAGS"


cd /home/gpadmin
rm -rf docker_mount

mkdir -p docker_mount/bin_confluent
mkdir -p docker_mount/gpdb_installer
mkdir -p docker_mount/gpss_dependency
aws s3 cp s3://gpdb5-release-builds/deliverables/greenplum-db-5.23.0-rhel7-x86_64.rpm ./docker_mount/gpdb_installer
aws s3 cp s3://gpss-concourse/kafka/confluent-oss-5.0.0-2.11.tar.gz ./docker_mount/bin_confluent
aws s3 cp s3://gpss-concourse/dependency/bin_gpss_dependencies_gpdb5_centos7.tar.gz ./docker_mount/gpss_dependency

for TAG in $UNIQUE_ORDERED_TAGS
do
  mkdir -p docker_mount/bin_gpss_"$TAG"
  aws s3 cp s3://gpdb-stable-concourse-builds/components/gpss/rhel7/gpss-"$TAG".tar.gz ./docker_mount/bin_gpss_"$TAG"
done

cp -r gpss_src docker_mount/

./docker_mount/gpss_src/end2end/multi_host/run.sh "$UNIQUE_ORDERED_TAGS"
