#!/bin/bash
# Copyright (c) 2017-Present Broadcom, Inc. or its affiliates

set -eu -o pipefail

# Initialize an array to store the IP and Hostname pairs of all containers
declare -A container_info

# Loop over all running containers and gather their IPs and Hostnames
for container in $(docker ps -q); do
    # Get the container name (hostname) and IP address
    container_info_raw=$(docker inspect --format '{{.Name}} {{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' $container | sed 's#/##')

    # Extract container's name (hostname) and IP address
    hostname=$(echo $container_info_raw | awk '{print $1}')
    ip_address=$(echo $container_info_raw | awk '{print $2}')

    # Store the IP and Hostname in the array, using the container ID as key
    container_info["$container"]="$ip_address $hostname"
done

# Loop over all running containers again to update /etc/hosts
for container in $(docker ps -q); do
    echo "Updating /etc/hosts for container $container..."

    # Build the hosts lines for the current container, excluding itself
    host_entries=""
    for other_container in "${!container_info[@]}"; do
        if [[ "$container" != "$other_container" ]]; then
            host_entries+="${container_info[$other_container]}\n"
        fi
    done

    # Append the entries to /etc/hosts in the current container
    docker exec $container bash -c "echo -e '$host_entries' >> /etc/hosts"

    echo "Updated /etc/hosts for container $container"
done

echo "Hosts file updated for all containers."

