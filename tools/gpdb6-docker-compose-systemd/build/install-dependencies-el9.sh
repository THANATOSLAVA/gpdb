#!/bin/bash

set -euxo pipefail

# Enable the EPEL repository for OEL 9
if [ -f /etc/os-release ] && grep -q "Oracle Linux" /etc/os-release; then
    dnf install -y oracle-epel-release-el9
    dnf config-manager --set-enabled ol9_baseos_latest
    dnf config-manager --set-enabled ol9_appstream
fi

# Enable the EPEL repository for Rocky 9
if [ -f /etc/os-release ] && grep -q "Rocky Linux" /etc/os-release; then
    dnf install -y epel-release
    dnf config-manager --set-enabled crb
fi
# Install required packages
dnf install -y net-tools openssh-server openssh-clients passwd iproute procps-ng vim sudo polkit nc python3-pip wget dbus dbus-daemon

# Upgrade pip and install required Python package
pip3 install --upgrade pip
pip3 install psutil==5.7.0

ARCH="amd64"
if [[ $(arch) == "aarch64" ]]; then
    ARCH="arm64"
fi

