#!/bin/sh
# Concourse for building docker DOESN'T have BASH!!!!
# Build & test dockers for gpss

set -exo pipefail

export BIN_DIR="$(cd "$(dirname "$0")" && pwd)"
source ${BIN_DIR}/env.sh

IMAGE_DIR="${DOCKER_BUILD_DIR}/images"
BUILD_TMP_DIR="${DOCKER_BUILD_DIR}/tmp"
WORK_DIR="/home/gpadmin"
IMAGE_TAG=${IMAGE_TAG:latest}
JFROG_USER=${JFROG_USER}
JFROG_PASSWORD=${JFROG_PASSWORD}
JFROG_URL=${JFROG_URL}
DOCKER_URL=${DOCKER_URL}

docker login ${DOCKER_URL} -u ${JFROG_USER} -p ${JFROG_PASSWORD}

function build_image_local() {
    local reffile="$1"
    local target="${1/_"abi"/"-abi"}"
    docker build . -f ${IMAGE_DIR}/${reffile}/Dockerfile -t "${IMAGE_PREFIX}${target}:${IMAGE_TAG}"
}

function push_image() {
    local target="${1/_"abi"/"-abi"}"
    docker push "${IMAGE_PREFIX}${target}:${IMAGE_TAG}"
}

function show_usage() {
    echo "Usage: build.sh [DistributionName] -- on local dev"
    echo "       DOCKERFILE=<DockerfilePath> build.sh  -- on CI"
    echo "Build GPSS docker image"
}

if [ -z "$DOCKERFILE" ]; then
    # Build locally
    pushd "${DOCKER_BUILD_DIR}"
    if [ -z "${IMAGE_TO_BUILT}" ]; then
        IMAGE_TO_BUILT="${1}"
    fi
    mkdir -p "$BUILD_TMP_DIR"
    build_image_local ${IMAGE_TO_BUILT}
    push_image ${IMAGE_TO_BUILT}
    popd
fi
