#!/bin/bash
# Copyright (c) 2017-Present Broadcom, Inc. or its affiliates

set -eu -o pipefail

: ${BRCM_JFROG_USER:?BRCM_JFROG_USER must be set}
: ${BRCM_JFROG_TOKEN:?BRCM_JFROG_TOKEN must be set}

: ${OS_TYPE:?OS_TYPE must be set}
: ${NUMBER_OF_NODES:?NUMBER_OF_NODES must be set}

GPDB_VERSION=${GPDB_VERSION:-"6"}
export RESERVE_SPARE_HOSTS=${RESERVE_SPARE_HOSTS:-false}
export SUDO_ACCESS_ON_HOSTS=${SUDO_ACCESS_ON_HOSTS:-0}
export GPDB_SRC=$(pwd)/gpdb_src
export CHOWN_GPDB_SRC=${CHOWN_GPDB_SRC:-true} # Used to determine if we want to skip chown during install-and-prep-for-gpdb.bash
export INSTALL_TYPE=${INSTALL_TYPE:-source} # Either "source" to use tar.gz or "rpm"
export ADDITIONAL_VOLUMES=${ADDITIONAL_VOLUMES:-}
export GPDB_INITIALIZE=${GPDB_INITIALIZE:-true}

echo "Using..."
echo "  OS_TYPE=$OS_TYPE"
echo "  GPDB_VERSION=$GPDB_VERSION"
echo "  NUMBER_OF_NODES=$NUMBER_OF_NODES"
echo "  RESERVE_SPARE_HOSTS=$RESERVE_SPARE_HOSTS"
echo "  SUDO_ACCESS_ON_HOSTS=$SUDO_ACCESS_ON_HOSTS"
echo "  GPDB_SRC=$GPDB_SRC"
echo "  CHOWN_GPDB_SRC=$CHOWN_GPDB_SRC"
echo "  INSTALL_TYPE=$INSTALL_TYPE"
echo "  ADDITIONAL_VOLUMES=$ADDITIONAL_VOLUMES"
echo "  GPDB_INITIALIZE=$GPDB_INITIALIZE"

build_dockerfile() {
    # TODO: Upgrade to v2 docker compose (https://docs.docker.com/compose/install/linux/#install-the-plugin-manually)
    DOCKER_CONFIG=${DOCKER_CONFIG:-$HOME/.docker}
    PATH_TO_DOCKERFILE="./Dockerfile_${OS_TYPE}"
    echo "building Dockerfile ${PATH_TO_DOCKERFILE}"
    mkdir -p $DOCKER_CONFIG/cli-plugins
    curl -SL https://github.com/docker/compose/releases/download/v2.24.1/docker-compose-linux-x86_64 -o $DOCKER_CONFIG/cli-plugins/docker-compose
    chmod +x $DOCKER_CONFIG/cli-plugins/docker-compose

    echo "${BRCM_JFROG_TOKEN}" | docker login --username="${BRCM_JFROG_USER}" --password-stdin https://tds-greenplum-docker-virtual.usw1.packages.broadcom.com/greenplum/data-gpdb-public-images
    pushd gpdb_src/tools/gpdb6-docker-compose-systemd/build
        docker build -f "$PATH_TO_DOCKERFILE" -t gpdb6-multinode-cluster/gpdb-systemd-image .
    popd
}


create_gpdb_docker_compose_env_file() {
    # For docker compose v2, all the env paths should be absolute
    cat > ~/gpdb-docker-compose-env-file <<-EOF
				BASE_DIR=$(pwd)
				GPDB_SRC=${GPDB_SRC}
				GPDB_VERSION=${GPDB_VERSION}
EOF

    if [ "${INSTALL_TYPE}" = "source" ]; then
        export BIN_GPDB=$(pwd)/bin_gpdb
        mkdir -p "$BIN_GPDB"
        echo "BIN_GPDB=$(pwd)/bin_gpdb" >> ~/gpdb-docker-compose-env-file
    fi

    echo "created ~/gpdb-docker-compose-env-file:"
    echo "======================================="
    cat ~/gpdb-docker-compose-env-file
    echo "======================================="
}

create_host_files() {
    SEGMENT_HOSTS=${NUMBER_OF_NODES}
    allhosts_file="${GPDB_SRC}/tools/gpdb6-docker-compose-systemd/scripts/configs/allhosts"
    hosts_file="${GPDB_SRC}/tools/gpdb6-docker-compose-systemd/scripts/configs/hostfile"

    echo "creating ${allhosts_file}"
    echo "cdw" >>"$allhosts_file"
    for ((i = 1; i < SEGMENT_HOSTS; i++)); do
      echo "sdw$i" >>"$allhosts_file"
    done

    if [ "$RESERVE_SPARE_HOSTS" = true ]; then
        SEGMENT_HOSTS=$((SEGMENT_HOSTS - 2))
    fi

    echo "creating ${hosts_file}"
    : > "$hosts_file"
    if [ "$SEGMENT_HOSTS" -le 1 ]; then
        # Single-host: cdw is coordinator and only segment host
        echo "cdw" >>"$hosts_file"
    else
        for ((i = 1; i < SEGMENT_HOSTS; i++)); do
            echo "sdw$i" >>"$hosts_file"
        done
    fi

    cp $allhosts_file /tmp/allhosts
}

parse_additional_volumes() {
    # (OPTIONAL)
    # This is to add a new volume in the docker compose file.
    # This will assume that the base directory is the ${BASE_DIR} and the proper
    # path will be automatically generated when creating the compose file.
    # For example:
    #     ADDITIONAL_VOLUMES: "
    #     gpbackup_src
    #     gppkg_input_dir
    #     "
    #     The new mounted volume will be at the root with the given directory name.
    #     So, gpbackup_src will be mount as /gpbackup_src in docker.
    local new_volumes
    new_volumes=""
    if [ -n "${ADDITIONAL_VOLUMES}" ]; then
        for i in ${ADDITIONAL_VOLUMES}; do
            new_volumes="${new_volumes} -v $i:/$i"
        done
    fi

    echo "$new_volumes"
}

run_install_and_prep_for_gpdb() {
    echo '[url "ssh://git@github.gwd.broadcom.net/"]
		insteadOf = https://github.gwd.broadcom.net/' >>~/.gitconfig

    while read -r host; do
        echo "on host ${host} executing: /gpdb_scripts/install-and-prep-for-gpdb.bash $INSTALL_TYPE ${GPDB_VERSION}"
        docker exec -e CHOWN_GPDB_SRC "${host}" /gpdb_scripts/install-and-prep-for-gpdb.bash "$INSTALL_TYPE" "${GPDB_VERSION}"
    done < /tmp/allhosts
}

main() {
    echo "::group::Building Dockerfile..."
    build_dockerfile
    echo "::endgroup::"

    echo "::group::Creating gpdb-docker-compose-env-file..."
    create_gpdb_docker_compose_env_file
    echo "::endgroup::"

    echo "::group::Creating host files..."
    create_host_files
    echo "::endgroup::"

    echo "::group::Parsing additional volumes..."
    new_volumes=$(parse_additional_volumes)
    echo "Using new_volumes=${new_volumes}"
    echo "::endgroup::"

    echo "::group::Executing generate-docker-compose.py..."
    # default docker doesn't have pyyaml, so using this as a workaround for now
    IMAGE_ID=$(docker image ls gpdb6-multinode-cluster/gpdb-systemd-image --format "{{.ID}}")
    docker run -v ${GPDB_SRC}:/gpdb_src ${IMAGE_ID} bash -c "yum install python3 -y &> /dev/null; python3 -m venv tmp-env; source tmp-env/bin/activate; pip3 install pyyaml &> /dev/null; python3 /gpdb_src/tools/gpdb6-docker-compose-systemd/scripts/generate-docker-compose.py -n ${NUMBER_OF_NODES} ${new_volumes}" > /tmp/docker-compose-gpdb.yml
    echo "created /tmp/docker-compose-gpdb.yml:"
    echo "======================================="
    cat /tmp/docker-compose-gpdb.yml
    echo "======================================="
    echo "::endgroup::"

    echo "::group::Running docker compose up /tmp/docker-compose-gpdb.yml..."
    docker compose --env-file ~/gpdb-docker-compose-env-file --file /tmp/docker-compose-gpdb.yml up -d
    echo "::endgroup::"

    echo "::group::Running install-and-prep-for-gpdb.bash on each host..."
    run_install_and_prep_for_gpdb
    echo "::endgroup::"

    if (( $SUDO_ACCESS_ON_HOSTS )); then
        echo "::group::Running provide_sudo_access.bash..."
        bash gpdb_src/tools/gpdb6-docker-compose-systemd/scripts/provide_sudo_access.bash
        echo "::endgroup::"
    fi

    echo "::group::Running create_etc_hosts_file.bash..."
    bash gpdb_src/tools/gpdb6-docker-compose-systemd/scripts/create_etc_hosts_file.bash
    echo "::endgroup::"

    SEGMENT_HOSTS=$((SEGMENT_HOSTS-1))
    if [ "${GPDB_INITIALIZE}" = true ]; then
        echo "::group::Running create-gpdb-cluster.bash..."
        bash gpdb_src/tools/gpdb6-docker-compose-systemd/scripts/create-gpdb-cluster.bash "${SEGMENT_HOSTS}"
        echo "::endgroup::"
    fi

    echo "::group::Running enable-ssh-to-docker-from-concourse-container.bash..."
    bash gpdb_src/tools/gpdb6-docker-compose-systemd/scripts/enable-ssh-to-docker-from-concourse-container.bash "${allhosts_file}"
    echo "::endgroup::"

    # (OPTIONAL)
    # Script that can be executed right after creating the cluster.
    # For example, you can add the following in concourse:
    #     RUN_SCRIPT: "
    #     bash some-script.bash;
    #     ssh cdw run-script-on-cdw.bash;
    #     etc
    #     "
    #
    # Alternatively, you can call this script (build_docker_compose_cluster.bash) in
    # your general setup and run your commands after this script has been
    # executed.
    echo "::group::Running scripts ${RUN_SCRIPT[*]}..."
    if [ -n "${RUN_SCRIPT}" ]; then
    	  eval "${RUN_SCRIPT}"
    fi
    echo "::endgroup::"
}

log_error() {
    echo "Error: line ${LINENO} $(caller): ${BASH_COMMAND}"
}

trap log_error ERR

main
