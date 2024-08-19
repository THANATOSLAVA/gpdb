#!/bin/bash

platform() {
	local name version
	if [ -f /etc/redhat-release ]; then
		release=$(cat /etc/redhat-release)
		if [[ $release == *"CentOS"* ]]; then
			name="CentOS"
		elif [[ $release == *"Rocky"* ]]; then
			name="Rocky"
		fi
		version=$(sed </etc/redhat-release 's/.*release *//' | cut -f1 -d.)
	fi

	if [ -f /etc/os-release ]; then
		if grep --quiet ubuntu /etc/os-release; then
			name="ubuntu"
			version=$(awk -F " *= *" '$1 == "VERSION_ID" { print $2 }' /etc/os-release | tr -d \")
		elif grep --quiet ol /etc/os-release; then
			name="oel"
			version=$(awk -F " *= *" '$1 == "VERSION_ID" { print $2 }' /etc/os-release | tr -d \" | cut -f1 -d.)
		elif grep --quiet photon /etc/os-release; then
			name="photon"
			version=$(awk -F " *= *" '$1 == "VERSION_ID" { print $2 }' /etc/os-release | cut -f1 -d.)
		fi
	fi
	echo "${name}${version}"
}

function deploy_repo_ssh_key() {
    local git_key=$1
    local ssh_key_path=$2
    local host_name=$3

    if [ -z "${git_key}" ]; then
        echo "No git_key provided, fail"
        return 1
    fi

    if [ -z "${ssh_key_path}" ]; then
        echo "No ssh_key_path provided, fail"
        return 1
    fi

    if [ -z "${host_name}" ]; then
        echo "No host_name provided, fail"
        return 1
    fi

    # Create .ssh directory if it doesn't exist
    mkdir -p ~/.ssh

    # Add github.com to known_hosts if not already present
    if ! ssh-keygen -F github.com > /dev/null; then
        ssh-keyscan github.com >> ~/.ssh/known_hosts
        echo "add github.com into known_hosts."
    fi

    # Create or overwrite the ssh key
    echo "${git_key}" > "${ssh_key_path}"
    chmod 600 "${ssh_key_path}"

    # Configure SSH config if host_name is provided
    ssh_config_file=~/.ssh/config
    if [ -n "${host_name}" ]; then
        # Check if the host configuration already exists
        if ! grep -q "Host $host_name" "${ssh_config_file}" 2>/dev/null; then
            cat >> "${ssh_config_file}" <<EOF
Host $host_name
  HostName github.com
  IdentityFile $ssh_key_path
  IdentitiesOnly yes
EOF
        fi
    fi

    echo "SSH key deployed successfully"
    return 0
}


function setup_gpss_dependency_repo() {
    # deploy SSH keys
    local pq_key=$1
    local gss_key=$2

    deploy_repo_ssh_key "${pq_key}" ~/.ssh/pq_id_bot pq.github.com
    deploy_repo_ssh_key "${gss_key}" ~/.ssh/gss_id_bot gss.github.com
    # configure Git URL
    git config --global url."git@pq.github.com:greenplum-db/gp-pq".insteadOf "https://github.com/greenplum-db/gp-pq"
    git config --global url."git@gss.github.com:greenplum-db/gp-gssapi".insteadOf "https://github.com/greenplum-db/gp-gssapi"
    # configure Go private repo
    export GOPRIVATE=github.com/greenplum-db/gp-pq,github.com/greenplum-db/gp-gpssapi
}