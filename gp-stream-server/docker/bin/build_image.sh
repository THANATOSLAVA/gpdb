#!/bin/sh
# Concourse for building docker DOESN'T have BASH!!!!
# Build & test dockers for gpss

set -exo pipefail

export BIN_DIR="$(cd "$(dirname "$0")" && pwd)"
source ${BIN_DIR}/env.sh

IMAGE_DIR="${DOCKER_BUILD_DIR}/images"
BUILD_TMP_DIR="${DOCKER_BUILD_DIR}/tmp"
WORK_DIR="/home/gpadmin"
IMAGE_TAG="latest"

# To download a default version gpdb which will be copied to the docker images.
function download_gpdb() {
    if [ "${IMAGE_TO_BUILT}" == "centos7" ] || [ "${IMAGE_TO_BUILT}" == "oel7" ]; then
        # gpdb6_centos7
        gsutil cp -n \
            gs://pivotal-gpdb-concourse-resources-prod/server/published/gpdb6/server-rc-6.12.0+dev.38.gd0921a8-rhel7_x86_64.tar.gz \
            "${BUILD_TMP_DIR}/gpdb6-centos7.tar.gz"
    elif [ "${IMAGE_TO_BUILT}" == "centos6" ]; then
        # gpdb6_centos6
        gsutil cp -n \
            gs://pivotal-gpdb-concourse-resources-prod/server/published/gpdb6/server-rc-6.12.0+dev.38.gd0921a8-rhel6_x86_64.tar.gz \
            "${BUILD_TMP_DIR}/gpdb6-centos6.tar.gz"
    elif [ "${IMAGE_TO_BUILT}" == "ubuntu18" ]; then
        # gpdb6_ubuntu18
        gsutil cp -n \
            gs://pivotal-gpdb-concourse-resources-prod/server/published/gpdb6/server-rc-6.12.0+dev.38.gd0921a8-ubuntu18.04_x86_64.tar.gz \
            "${BUILD_TMP_DIR}/gpdb6-ubuntu18.tar.gz"
    elif [ "${IMAGE_TO_BUILT}" == "rhel8" ]; then
        # gpdb6_redhat8
        gsutil cp -n \
            gs://pivotal-gpdb-concourse-resources-prod/server/published/gpdb6/server-rc-6.19.1+dev.14.g3592c3e-rhel8_x86_64.tar.gz \
            "${BUILD_TMP_DIR}/gpdb6-rhel8.tar.gz"
    elif [ "${IMAGE_TO_BUILT}" == "rhel9" ]; then
        # gpdb6_redhat9
        gsutil cp -n \
            gs://pivotal-gpdb-concourse-resources-prod/server/published/gpdb6/server-rc-6.25.1+dev.18.g9d65b5b093-rhel9_x86_64.tar.gz \
            "${BUILD_TMP_DIR}/gpdb6-rhel9.tar.gz"
    elif [ "${IMAGE_TO_BUILT}" == "rocky8" ]; then
        # gpdb7_rocky8
        gsutil cp -n \
            gs://pivotal-gpdb-concourse-resources-prod/server/published/main/server-rc-7.0.0-beta.3+dev.223.g71ba71f71e-el8_x86_64.tar.gz \
            "${BUILD_TMP_DIR}/gpdb7-rocky8.tar.gz"
    elif [ "${IMAGE_TO_BUILT}" == "oel8" ]; then
        # gpdb7_oel8
        gsutil cp -n \
            gs://pivotal-gpdb-concourse-resources-prod/server/published/main/server-rc-7.0.0-beta.3+dev.223.g71ba71f71e-el8_x86_64.tar.gz \
            "${BUILD_TMP_DIR}/gpdb7-oel8.tar.gz"
    elif [ "${IMAGE_TO_BUILT}" == "rhel8" ]; then
        # gpdb7_redhat8
        gsutil cp -n \
            gs://pivotal-gpdb-concourse-resources-prod/server/published/main/server-rc-7.0.0-beta.3+dev.223.g71ba71f71e-el8_x86_64.tar.gz \
            "${BUILD_TMP_DIR}/gpdb7-rhel8.tar.gz"
    elif [ "${IMAGE_TO_BUILT}" == "rhel9" ]; then
        # gpdb7_redhat9
        gsutil cp -n \
            gs://pivotal-gpdb-concourse-resources-prod/server/published/main/server-build-7.0.0-beta.5+dev.187.g535b2026ba-el9_x86_64.tar.gz \
            "${BUILD_TMP_DIR}/gpdb7-rhel9.tar.gz"
    fi
}

# copy the scripts which is needed by Dockerfile
function copy_scripts() {
    for f in `find ${IMAGE_DIR}/${IMAGE_TO_BUILT}/ -type f -name "*.sh"`
    do
        cp "$f" "${BUILD_TMP_DIR}"
    done;

    cp -a "${IMAGE_DIR}/install_rabbitmq.sh" "${BUILD_TMP_DIR}"
}

# Build the share image. The share image contains direct download packages
# which will be used by all images.  The share image should not be pushed.
function build_share_image() {
    # DOCKER_BUILDKIT=1 to use the download cache.
    # See https://github.com/moby/moby/issues/15717#issuecomment-493854811
    DOCKER_BUILDKIT=1 docker build . -f ${IMAGE_DIR}/Dockerfile.share -t gpss-build
}

function build_image_local() {
    local target=$1

    docker build . -f ${IMAGE_DIR}/${target}/Dockerfile -t "${IMAGE_PREFIX}${target}:${IMAGE_TAG}"
}

function build_image_ci() {
    # oci-build-task is used on CI to build docker. https://github.com/vito/oci-build-task
    local target=$(echo $DOCKERFILE | sed 's/.*images\/\(.*\)\/Dockerfile/\1/')
    local dock_file="${IMAGE_DIR}/${target}/Dockerfile"
    local dock_file_org="${dock_file}.org"

    # oel7 and centos7 share the same gpdb binary release.
    if [ ${target} == "oel7" ]; then
        target="centos7"
    fi
    # remove gpdb version info for rhel8.
    if [ ${target} == "gpdb7_rhel8" ]; then
        target="rhel8"
    fi
    # remove gpdb version info for rhel9.
    if [ ${target} == "gpdb7_rhel9" ]; then
        target="rhel9"
    fi
    # remove gpdb version info for rhel9.
    if [ ${target} == "gpdb7_oel9" ]; then
        target="oel9"
    fi
    # remove gpdb version info for rocky9.
    if [ ${target} == "gpdb7_rocky9" ]; then
        target="rocky9"
    fi

    # Copy the bin_gpdb tarball
    mkdir -p ${BUILD_TMP_DIR}
    if [ -d bin_gpdb6_${target} ]; then
        mv bin_gpdb6_${target}/*.tar.gz ${BUILD_TMP_DIR}/gpdb6-${target}.tar.gz
    fi
    if [ -d bin_gpdb7_${target} ]; then
        mv bin_gpdb7_${target}/*.tar.gz ${BUILD_TMP_DIR}/gpdb7-${target}.tar.gz
    fi
    # Copy scripts
    copy_scripts

    # Merge the staging docker. oci-build-task doesn't handle seperated staging dockerfile well.
    if [ ! -f "${dock_file_org}" ]; then
        cp "${dock_file}" "${dock_file_org}"
    fi
    cat ${IMAGE_DIR}/Dockerfile.share ${dock_file_org} > ${dock_file}

    if [ ! -z "$DOCKER_KEY" ]; then
        AUTH="$(echo -n "_json_key:${DOCKER_KEY}" | base64 | tr -d "\n")"
        url=https://gcr.io
        echo "${AUTH}"
        mkdir -p docker_creds
        cat>docker_creds/config.json<<EOF
{ "auths": { "$url": { "auth": "$AUTH" }}}
EOF
        # 'build' is supplied by oci-build-task
        DOCKER_CONFIG=docker_creds build
    else
        # 'build' is supplied by oci-build-task
        build
    fi
}

function test_image() {
    local target=$1
    local gpdb=$2
    docker run \
        --entrypoint="" \
        -e GPDB_BIN_PATH=/home/gpadmin/${gpdb}.tar.gz \
        -v ${GPSS_SRC_DIR}:${WORK_DIR}/gpss_src\
        -it "${IMAGE_PREFIX}${target}:${IMAGE_TAG}" \
        bash ${WORK_DIR}/gpss_src/docker/docker_bin/task_test_image.sh
}

function show_usage() {
    echo "Usage: build.sh [DistributionName] -- on local dev"
    echo "       DOCKERFILE=<DockerfilePath> build.sh  -- on CI"
    echo "Build GPSS docker image"
}

while [[ $# -gt 0 ]]
do
    key="$1"

    case $key in
        centos*|ubuntu*|oel*|rhel8|rocky*|rhel9)
            IMAGE_TO_BUILT="$key"
            shift # past argument
            ;;
        -h|--help)    # unknown option
            show_usage
            exit 0
            ;;
        *)
            show_usage
            exit 1
            ;;
    esac
done

if [ -z "$DOCKERFILE" ]; then
    # Build locally
    pushd "${DOCKER_BUILD_DIR}"
    if [ -z "${IMAGE_TO_BUILT}" ]; then
        IMAGE_TO_BUILT=${DEFAULT_DISTRO}
    fi
    mkdir -p "$BUILD_TMP_DIR"
    download_gpdb
    copy_scripts
    build_share_image
    build_image_local ${IMAGE_TO_BUILT}

    # test
    case ${IMAGE_TO_BUILT} in
        centos6)
            test_image ${IMAGE_TO_BUILT} gpdb6
            ;;
        centos7)
            test_image ${IMAGE_TO_BUILT} gpdb6
            test_image ${IMAGE_TO_BUILT} gpdb7
            ;;
        ole7)
            test_image ${IMAGE_TO_BUILT} gpdb6
            ;;
        ubunt18)
            test_image ${IMAGE_TO_BUILT} gpdb6
            ;;
    esac

    popd
else
    # Build on CI
    build_image_ci
    # Tests are handled by the concourse yaml
fi
