#!/usr/bin/env bash
set -exo pipefail

_platform() {
	local name version
	if [ -f /etc/redhat-release ]; then
		name="rhel"
		version=$(sed </etc/redhat-release 's/.*release *//' | cut -f1 -d.)
	elif grep --quiet ubuntu /etc/os-release; then
		name="ubuntu"
		version=$(awk -F " *= *" '$1 == "VERSION_ID" { print $2 }' /etc/os-release | tr -d \")
	elif grep --quiet photon /etc/os-release; then
  		name="photon"
  		version=$(awk -F " *= *" '$1 == "VERSION_ID" { print $2 }' /etc/os-release | cut -f1 -d.)
	else
		echo "Could not determine platform" >/dev/stderr
		exit 1
	fi
	echo "${name}${version}"
}

OS=$(_platform)

_install-dependencies() {
	case ${OS} in
	rhel7)
		# force setting ole as rhel platform
		curl -s https://packagecloud.io/install/repositories/rabbitmq/erlang/script.rpm.sh | sudo os="rhel" dist="7" bash
		curl -s https://packagecloud.io/install/repositories/rabbitmq/rabbitmq-server/script.rpm.sh | sudo os="rhel" dist="7" bash
		;;
	rhel8)
		# force setting ole as rhel platform
		curl -s https://packagecloud.io/install/repositories/rabbitmq/erlang/script.rpm.sh | sudo os="rhel" dist="8" bash
		curl -s https://packagecloud.io/install/repositories/rabbitmq/rabbitmq-server/script.rpm.sh | sudo os="rhel" dist="8" bash
		;;
	ubuntu18.04)
		;;
	esac
}

_install-rabbitmq() {
	case ${OS} in
	rhel7)
		yum install -y socat logrotate erlang-23.3.4-1.el7.x86_64 rabbitmq-server-3.9.13-1.el7.noarch 
		;;
	rhel8)
		yum install -y socat logrotate erlang-24.3.4.1-1.el8.x86_64 rabbitmq-server-3.10.5-1.el8.noarch
		;;
	ubuntu18.04)
		apt-get update -y
		apt-get install -y wget logrotate socat curl

		wget https://packages.erlang-solutions.com/erlang/debian/pool/esl-erlang_23.3.4.5-1~ubuntu~bionic_amd64.deb
		apt install -fy ./esl-erlang_23.3.4.5-1~ubuntu~bionic_amd64.deb

		curl -s https://packagecloud.io/install/repositories/rabbitmq/rabbitmq-server/script.deb.sh | sudo bash
		apt-get install rabbitmq-server=3.10.5-1
		;;
	esac
}

main() {
	_install-dependencies
	_install-rabbitmq
	echo "install rabbitmq server successfully"
}

main
