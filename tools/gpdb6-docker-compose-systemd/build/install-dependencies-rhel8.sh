#!/bin/bash

set -euxo pipefail

# Enable EPEL repository
sudo dnf install -y https://dl.fedoraproject.org/pub/epel/epel-release-latest-8.noarch.rpm

# Install required packages
dnf install -y passwd procps-ng vim polkit nc lsof

# Install the required Python package
pip2 install --upgrade pip

# Determine architecture
ARCH="amd64"
if [[ $(arch) == "aarch64" ]]; then
	ARCH="arm64"
fi
