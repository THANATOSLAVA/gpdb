#!/bin/bash
# Run tasks in docker
set -e

function show_usage() {
    echo "Usage: run_task.sh [options] [task1] [task2] [taskx]"
    echo "Run tasks with docker."
    echo "If no tasks are given, it will run all default tasks."
    echo "Set 'DEFAULT_DISTRO' to choose docker image. e.g.: DEFAULT_DISTRO=centos7 run_task.sh"
    echo "Set 'DEFAULT_GPDB' to choose docker image. e.g.: DEFAULT_GPDB=gpdb5 run_task.sh"
    echo "  --no-go-cache: starts docker without mount a go directory. without this argument, the \$GPSS_SRC_DIR/docker/tmp/go_cache_xxx will be used to cache the go files."
    echo "  -l show available tasks."
    echo "  -h show usage."
}

function show_tasks() {
    echo "Available tasks:"
    ls ${GPSS_SRC_DIR}/docker/docker_bin/task_* | sed "s/.*task_\(.*\)\.sh/\1/"
}

export BIN_DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" >/dev/null 2>&1 && pwd )"
source ${BIN_DIR}/env.sh
NO_GO_CACHE=false

# Get the tasks from command line
tasks_to_run=()

while [[ $# -gt 0 ]]
do
    key="$1"

    case $key in
        --no-go-cache)
            NO_GO_CACHE=true
            shift # past argument
            ;;
        -h|--help)    # unknown option
            show_usage
            exit 0
            ;;
        -l|--list)
            show_tasks
            exit 0
            ;;
        -*)
            show_usage
            exit 1
            ;;
        *)
            tasks_to_run+=($key)
            shift # past argument
    esac
done

if [ "${#tasks_to_run[@]}" == 0 ]; then
    # If no tasks are supplied, just run all tasks.
    tasks_to_run=(build test test_gpkafka)
fi

task_cmd=""
for task in "${tasks_to_run[@]}"
do
    if [ "${task_cmd}" != "" ]; then
        task_cmd="${task_cmd} && "
    fi
    if [ ! -f "${GPSS_SRC_DIR}/docker/docker_bin/task_${task}.sh" ]; then
        echo "Script for task '${task}' doesn't exist."
        show_tasks
        exit 1
    fi
    task_cmd="${task_cmd}\${GPSS_SRC_PATH}/docker/docker_bin/task_${task}.sh"
    echo $task_cmd
done

IMAGE_NAME="${IMAGE_PREFIX}${DEFAULT_DISTRO}"
GPDB_BIN_PATH=/home/gpadmin/${DEFAULT_GPDB}.tar.gz

if [ "${NO_GO_CACHE}" != "true" ]; then
    go_cache_dir=${GPSS_DOCKER_CACHE_DIR}/go_cache_${DEFAULT_DISTRO}
    mkdir -p "${go_cache_dir}"
    GO_CACHE_VOL_ARG="-v ${go_cache_dir}:/home/gpadmin/go"
else
    GO_CACHE_VOL_ARG=""
fi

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
    --env GPDB_BIN_PATH="${GPDB_BIN_PATH}" \
    -it "${IMAGE_NAME}" \
    gpss_src/docker/docker_bin/run_cmd.sh ${user_id} "( ${task_cmd} ) ; echo 'Finished tasks'"
