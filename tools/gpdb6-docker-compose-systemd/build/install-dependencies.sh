#! /bin/bash

set -euxo pipefail

yum install -y epel-release
yum install -y emacs-nox procps vim polkit nc lsof

# Install the required Python package
pip2 install --upgrade pip

ARCH="amd64"
if [[ $(arch) == "aarch64" ]]; then
	ARCH="arm64"
fi
