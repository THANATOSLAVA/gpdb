#! /bin/bash

set -ex

test -n $username || exit 1
test -n $password || exit 1

# Upgrade to v2 docker compose (https://docs.docker.com/compose/install/linux/#install-the-plugin-manually)
DOCKER_CONFIG=${DOCKER_CONFIG:-$HOME/.docker}
PATH_TO_DOCKERFILE="./Dockerfile_${OS_TYPE}"
mkdir -p $DOCKER_CONFIG/cli-plugins
curl -SL https://github.com/docker/compose/releases/download/v2.24.1/docker-compose-linux-x86_64 -o $DOCKER_CONFIG/cli-plugins/docker-compose
chmod +x $DOCKER_CONFIG/cli-plugins/docker-compose

echo "${password}" | docker login --username="${username}" --password-stdin https://tds-greenplum-docker-virtual.usw1.packages.broadcom.com/greenplum/data-gpdb-public-images
pushd gpdb_src/tools/gpdb6-docker-compose-systemd/build
docker build -f "$PATH_TO_DOCKERFILE" -t gpdb6-multinode-cluster/gpdb-systemd-image .
popd

# # Move rpms into an input directory
# mkdir test_input_dir
# cp gpdb_rpm_installer_rocky8/greenplum-db-server-*.rpm test_input_dir/.
# tar -xzf gpdr_bundle_rpm_installer_rocky8/${ARTIFACTORY_REPO_PATH}/gpdr*.tgz -C test_input_dir/.

# For docker compose v2, all the env paths should be absolute
cat >~/gpdb-docker-compose-env-file <<EOF
BASE_DIR=$(pwd)
GPDB6_SRC=$(pwd)/gpdb_src
GPDB_VERSION=${GPDB_VERSION}
EOF

export GPDB6_SRC=$(pwd)/gpdb_src
export BASE_DIR=$(pwd)
# Used to determine if we want to skip chown during install-and-prep-for-gpdb.sh
export CHOWN_GPDB_SRC=${CHOWN_GPDB_SRC:-true}
export SOURCE=${SOURCE:-source}
if [ ${SOURCE} == "source" ]; then
  export BIN_GPDB=$(pwd)/bin_gpdb
  echo "BIN_GPDB=$(pwd)/bin_gpdb" >> ~/gpdb-docker-compose-env-file
fi

SEGMENT_HOSTS=${NUMBER_OF_NODES}
RESERVE_SPARE_HOSTS=${RESERVE_SPARE_HOSTS}
allhosts_file="${GPDB6_SRC}/tools/gpdb6-docker-compose-systemd/scripts/configs/allhosts"
hosts_file="${GPDB6_SRC}/tools/gpdb6-docker-compose-systemd/scripts/configs/hostfile"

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
new_volumes=""
if [ -n "${ADDITIONAL_VOLUMES}" ]; then
    for i in ${ADDITIONAL_VOLUMES}; do
        new_volumes="${new_volumes} -v $i:/$i"
    done
fi

# default docker doesn't have pyyaml, so using this as a workaround for now
IMAGE_ID=$(docker image ls gpdb6-multinode-cluster/gpdb-systemd-image --format "{{.ID}}")
docker run -v ${GPDB6_SRC}:/gpdb_src ${IMAGE_ID} bash -c "yum install python3 -y &> /dev/null; python3 -m venv tmp-env; source tmp-env/bin/activate; pip3 install pyyaml &> /dev/null; python3 /gpdb_src/concourse/scripts/generate-docker-compose.py -n ${SEGMENT_HOSTS} ${new_volumes}" > /tmp/docker-compose-gpdb.yml

# Based on number of nodes run the docker compose
docker compose --env-file ~/gpdb-docker-compose-env-file --file /tmp/docker-compose-gpdb.yml up -d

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

bash coordinate-everything.sh "$SEGMENT_HOSTS" "$SOURCE" "$utility" "$package"

# FIXME
#if [ -z "$BEHAVE_FLAGS" ]; then
#	bash coordinate-everything.sh "$SEGMENT_HOSTS" "source" "$utility" "$package"
#else
#	bash coordinate-everything.sh "$SEGMENT_HOSTS" "source" "$BEHAVE_FLAGS"
#fi

if [ ! -f ~/.ssh/id_rsa ]; then
    ssh-keygen -f ~/.ssh/id_rsa -N '' -t rsa
fi

# Enable the main docker to ssh to the docker in docker
while read host; do
    IP=$(docker inspect  --format '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' $host)
    docker exec $host bash -c "echo '$(cat ~/.ssh/id_rsa.pub)' >> /home/gpadmin/.ssh/authorized_keys"
    docker exec $host bash -c "echo '$(cat ~/.ssh/id_rsa.pub)' >> /home/rocky/.ssh/authorized_keys"
    docker exec $host bash -c "echo '$(cat ~/.ssh/id_rsa.pub)' >> /home/cloud-admin/.ssh/authorized_keys"
done < $allhosts_file

# Generate script to automatically update /etc/hosts on the main concourse container
# Inspired by `create_etc_hosts_file.sh`
cat > ~/add_docker_to_etc_host.sh << "SCRIPT"
if docker ps &> /dev/null; then
    # Clear-out entry for /etc/hosts
    sed -ci.back '/\(cdw\|sdw\)/d' /etc/hosts

    for container in $(docker ps -q); do
        echo "updating etc hosts"
        # Get the container name (hostname) and IP address
        container_info_raw=$(docker inspect --format '{{.Name}} {{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' $container | sed 's#/##')
        # Extract container's name (hostname) and IP address
        hostname=$(echo $container_info_raw | awk '{print $1}')
        ip_address=$(echo $container_info_raw | awk '{print $2}')

        echo "inserting info: $ip_address $hostname"
        echo "$ip_address $hostname" >> /etc/hosts
    done
fi
SCRIPT

echo "source ~/add_docker_to_etc_host.sh" >> ~/.bashrc
bash ~/add_docker_to_etc_host.sh

echo "
Host cdw sdw*
 User gpadmin
 StrictHostKeyChecking no
" >> ~/.ssh/config

popd

# (OPTIONAL)
# Script that can be executed right after creating the cluster.
# For example, you can add the following in concourse:
#     RUN_SCRIPT: "
#     bash some-script.sh;
#     ssh cdw run-script-on-cdw.sh;
#     etc
#     "
#
# Alternatively, you can call this script (build_docker_compose_cluster.sh) in
# your general setup and run your commands after this script has been
# executed.
if [ -n "${RUN_SCRIPT}" ]; then
    eval "${RUN_SCRIPT}"
fi
