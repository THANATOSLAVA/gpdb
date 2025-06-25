#!/bin/bash
# Copyright (c) 2017-Present Broadcom, Inc. or its affiliates

set -eu -o pipefail

allhosts_file=$1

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
# Inspired by `create_etc_hosts_file.bash`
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
