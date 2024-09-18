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
