#!/bin/bash
# Run docker with current gpss source directory mounted

set -e

export BIN_DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" >/dev/null 2>&1 && pwd )"
source ${BIN_DIR}/env.sh

NO_GPDB=false
NO_CONFLUENT=false
NO_KERBEROS=false
NO_GO_CACHE=false
NO_EXPOSE_PORT=false
NO_DLV=false
IMAGE_NAME="${IMAGE_PREFIX}${DEFAULT_DISTRO}"
WORK_DIR="/home/gpadmin"

function show_usage() {
    echo "Usage: run.sh [-g|--no-gpdb] [-c|--no-confluent]"
    echo "Starts docker for development"
    echo "  -ng, --no-gpdb: starts docker without deploy gpdb"
    echo "  -nc, --no-confluent: starts docker without deploy confluent"
    echo "  -nk, --no-kerberos: starts docker without deploy kerberos"
    echo "  -nd, --no-dlv: starts docker without dlv port expose"
    echo "  --no-go-cache: starts docker without mount a go directory. without this argument, the \$GPSS_SRC_DIR/docker/tmp/go_cache_xxx will be used to cache the go files."
    echo "  --no-expose-port: starts docker without exposing gpdb/confluent ports to the host."
    echo "Set 'DEFAULT_DISTRO' to choose docker image. e.g.: DEFAULT_DISTRO=centos7 run.sh"
    echo "Set 'DEFAULT_GPDB' to choose docker image. e.g.: DEFAULT_GPDB=gpdb5 run.sh"
}

while [[ $# -gt 0 ]]
do
    key="$1"

    case $key in
        -ng|--no-gpdb)
            NO_GPDB=true
            shift # past argument
            ;;
        -nc|--no-confluent)
            NO_CONFLUENT=true
            shift # past argument
            ;;
        -nd|--no-dlv)
            NO_DLV=true
            shift # past argument
            ;;
        -nk|--no-kerberos)
            NO_KERBEROS=true
            shift # past argument
            ;;
        --no-go-cache)
            NO_GO_CACHE=true
            shift # past argument
            ;;
        --no-expose-port)
            NO_EXPOSE_PORT=true
            shift # past argument
            ;;
        -h|--help)    # unknown option
            show_usage
            exit 0
            ;;
        -*)
            show_usage
            exit 1
            ;;
    esac
done

CMD_LINE=""
if [ "${NO_KERBEROS}" != "true" ]; then
    CMD_LINE="${CMD_LINE} sudo ${WORK_DIR}/gpss_src/docker/docker_bin/deploy_kerberos.sh &&"
fi
if [ "${NO_GPDB}" != "true" ]; then
    CMD_LINE="${CMD_LINE} ${WORK_DIR}/gpss_src/docker/docker_bin/deploy_gpdb.sh &&"
fi
if [ "${NO_CONFLUENT}" != "true" ]; then
    CMD_LINE="${CMD_LINE} ${WORK_DIR}/gpss_src/docker/docker_bin/deploy_confluent.sh &&"
fi
if [ "${NO_GO_CACHE}" != "true" ]; then
    go_cache_dir=${GPSS_DOCKER_CACHE_DIR}/go_cache_${DEFAULT_DISTRO}
    mkdir -p "${go_cache_dir}"
    GO_CACHE_VOL_ARG="-v ${go_cache_dir}:/home/gpadmin/go"
else
    GO_CACHE_VOL_ARG=""
fi
if [ "${NO_EXPOSE_PORT}" != true ]; then
    EXPOSE_PORT_ARG="--hostname localhost"
    EXPOSE_PORT_ARG="${EXPOSE_PORT_ARG} -p 5001:5001" # for prome tests
    if [ "${NO_GPDB}" != "true" ]; then
        EXPOSE_PORT_ARG="${EXPOSE_PORT_ARG} -p 15432:15432"
        # pgbouncer
        EXPOSE_PORT_ARG="${EXPOSE_PORT_ARG} -p 15433:15433"
    fi
    if [ "${NO_CONFLUENT}" != "true" ]; then
        # Zookeeper
        EXPOSE_PORT_ARG="${EXPOSE_PORT_ARG} -p 2181:2181"
        # SSL
        EXPOSE_PORT_ARG="${EXPOSE_PORT_ARG} -p 9091:9091"
        # PLAINTEXT
        EXPOSE_PORT_ARG="${EXPOSE_PORT_ARG} -p 9092:9092"
        # SASL_SSL
        EXPOSE_PORT_ARG="${EXPOSE_PORT_ARG} -p 9093:9093"
        # SASL_PLAINTEXT
        EXPOSE_PORT_ARG="${EXPOSE_PORT_ARG} -p 9094:9094"
        # Registry
        EXPOSE_PORT_ARG="${EXPOSE_PORT_ARG} -p 8081:8081"
        EXPOSE_PORT_ARG="${EXPOSE_PORT_ARG} -p 8082:8082"
        EXPOSE_PORT_ARG="${EXPOSE_PORT_ARG} -p 8083:8083"
    fi
    if [ "${NO_DLV}" != "true" ]; then
        # DLV 
        EXPOSE_PORT_ARG="${EXPOSE_PORT_ARG} -p 2345:2345"
    fi
fi

# Decide the gpdb binary path
GPDB_BIN_PATH=/home/gpadmin/${DEFAULT_GPDB}.tar.gz
CMD_LINE="${CMD_LINE} echo 'Finished setup environment'"

# Check sudo
if [ -z "${SUDO_UID}" ]; then
    user_id=${UID}
else
    export
    user_id=${SUDO_UID}
fi

docker run --entrypoint= \
    --user root \
    ${GO_CACHE_VOL_ARG} \
    -v "${GPSS_SRC_DIR}":/home/gpadmin/gpss_src \
    -v "/home/cc/repo/gpdb":/home/gpadmin/gpdb \
    ${EXPOSE_PORT_ARG} \
    --env GPDB_BIN_PATH="${GPDB_BIN_PATH}" \
    --privileged \
    -it "${IMAGE_NAME}" \
    gpss_src/docker/docker_bin/run_cmd.sh ${user_id} "${CMD_LINE}"
