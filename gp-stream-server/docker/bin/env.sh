#!/bin/bash
# Set basic environment variables for all local bash script.

if [ -z "$DEFAULT_DISTRO" ]; then
    export DEFAULT_DISTRO=centos7
fi
if [ -z "$DEFAULT_GPDB" ]; then
    export DEFAULT_GPDB=gpdb5
fi
export IMAGE_PREFIX="asia.gcr.io/data-gpdb-clients/gpss-"
export GPSS_SRC_DIR="${BIN_DIR}/../.."
export DOCKER_BUILD_DIR="${GPSS_SRC_DIR}/docker"
export GPSS_DOCKER_CACHE_DIR="${HOME}/.cache/gpss_docker"
