#! /bin/bash

set -ex

test -n $CONTAINER_REGISTRY || exit 1
test -n $CONTAINER_REGISTRY_PROJECT || exit 1
test -n $CONTAINER_REGISTRY_USERNAME || exit 1
test -n $CONTAINER_REGISTRY_CREDENTIALS || exit 1

# Upgrade to v2 docker compose (https://docs.docker.com/compose/install/linux/#install-the-plugin-manually)
DOCKER_CONFIG=${DOCKER_CONFIG:-$HOME/.docker}
PATH_TO_DOCKERFILE="./Dockerfile_${OS_TYPE}"
mkdir -p $DOCKER_CONFIG/cli-plugins
curl -SL https://github.com/docker/compose/releases/download/v2.24.1/docker-compose-linux-x86_64 -o $DOCKER_CONFIG/cli-plugins/docker-compose
chmod +x $DOCKER_CONFIG/cli-plugins/docker-compose

echo "${CONTAINER_REGISTRY_CREDENTIALS}" | docker login --username="${CONTAINER_REGISTRY_USERNAME}" --password-stdin https://"${CONTAINER_REGISTRY}"/"${CONTAINER_REGISTRY_PROJECT}"
pushd gpdb_src/tools/gpdb6-docker-compose-systemd/build
docker build -f "$PATH_TO_DOCKERFILE" -t gpdb6-multinode-cluster/gpdb-systemd-image .
popd

# # Move rpms into an input directory
# mkdir test_input_dir
# cp gpdb_rpm_installer_rocky8/greenplum-db-server-*.rpm test_input_dir/.
# tar -xzf gpdr_bundle_rpm_installer_rocky8/${ARTIFACTORY_REPO_PATH}/gpdr*.tgz -C test_input_dir/.

# For docker compose v2, all the env paths should be absolute
cat >~/gpdb-docker-compose-env-file <<EOF
GPDB6_SRC=$(pwd)/gpdb_src
GPDB_VERSION=${GPDB_VERSION}
EOF

SEGMENT_HOSTS=${NUMBER_OF_NODES}
RESERVE_SPARE_HOSTS=${RESERVE_SPARE_HOSTS}
allhosts_file="gpdb_src/tools/gpdb6-docker-compose-systemd/scripts/configs/allhosts"
hosts_file="gpdb_src/tools/gpdb6-docker-compose-systemd/scripts/configs/hostfile"

# create an allhost file
echo "cdw" >>"$allhosts_file"

for ((i = 1; i < SEGMENT_HOSTS; i++)); do
	echo "sdw$i" >>"$allhosts_file"
done

if [ "$RESERVE_SPARE_HOSTS" = true ]; then
	SEGMENT_HOSTS=$((SEGMENT_HOSTS - 2))
fi

# create host file
for ((i = 1; i < SEGMENT_HOSTS; i++)); do
	echo "sdw$i" >>"$hosts_file"
done

cp $allhosts_file /tmp/allhosts

# Based on number of nodes run the docker compose
CLUSTER_NODE_FILES="docker-compose-${NUMBER_OF_NODES}node-gpdb.yml"
export GPDB6_SRC=$(pwd)/gpdb_src
docker compose --env-file ~/gpdb-docker-compose-env-file --file gpdb_src/tools/gpdb6-docker-compose-systemd/"$CLUSTER_NODE_FILES" up -d

echo '[url "ssh://git@github.gwd.broadcom.net/"]
        insteadOf = https://github.gwd.broadcom.net/' >>~/.gitconfig

SUDO_ACCESS_ON_HOSTS=${SUDO_ACCESS_ON_HOSTS:-0}

pushd gpdb_src/tools/gpdb6-docker-compose-systemd/scripts

if (($SUDO_ACCESS_ON_HOSTS)); then
	bash provide_sudo_access.sh
fi

# create /etc/hosts file with all container ip addresses
bash create_etc_hosts_file.sh
SEGMENT_HOSTS=$((SEGMENT_HOSTS - 1))

if [ -z "$BEHAVE_FLAGS" ]; then
	bash coordinate-everything.sh "$SEGMENT_HOSTS" "source" "$utility" "$package"
else
	bash coordinate-everything.sh "$SEGMENT_HOSTS" "source" "$BEHAVE_FLAGS"
fi

popd
