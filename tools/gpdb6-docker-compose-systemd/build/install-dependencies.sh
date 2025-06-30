#! /bin/bash

set -euxo pipefail

echo "retries=5" >> /etc/yum.conf # set global yum retry
yum install -y epel-release
yum install -y emacs-nox procps vim polkit nc lsof

# Install the required Python package
curl --silent --show-error --retry 5 https://bootstrap.pypa.io/pip/2.7/get-pip.py | python2.7

ARCH="amd64"
if [[ $(arch) == "aarch64" ]]; then
	ARCH="arm64"
fi
