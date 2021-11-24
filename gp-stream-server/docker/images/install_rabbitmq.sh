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
	rhel6)
		curl -s https://packagecloud.io/install/repositories/rabbitmq/erlang/script.rpm.sh | sudo bash
		curl -s https://packagecloud.io/install/repositories/rabbitmq/rabbitmq-server/script.rpm.sh | sudo bash
		;;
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
	rhel6)
		yum install -y socat logrotate erlang-22.3.4.12-1.el6.x86_64 rabbitmq-server-3.8.9-1.el6.noarch
		;;
	rhel7)
		yum install -y socat logrotate erlang-23.3.4.3-1.el7.x86_64 rabbitmq-server-3.8.9-1.el7.noarch
		;;
	rhel8)
		yum install -y socat logrotate erlang-23.3.4.3-1.el8.x86_64 rabbitmq-server-3.8.9-1.el8.noarch
		;;
	photon3)
		echo -e "password\npassword" | passwd root -x 3650
		yum install -y rabbitmq-server
		ln -s /usr/lib/rabbitmq/lib/rabbitmq_server-*/sbin/* /usr/sbin/
		;;
	ubuntu18.04)
		apt-get update -y
		apt-get install -y wget logrotate socat

		wget https://packages.erlang-solutions.com/erlang/debian/pool/esl-erlang_23.1-1~ubuntu~bionic_amd64.deb
		wget --content-disposition https://packagecloud.io/rabbitmq/rabbitmq-server/packages/ubuntu/bionic/rabbitmq-server_3.8.9-1_all.deb/download.deb

		apt install -fy ./esl-erlang_23.1-1~ubuntu~bionic_amd64.deb
		apt install -fy ./rabbitmq-server_3.8.9-1_all.deb
		;;
	esac
}

main() {
	_install-dependencies
	_install-rabbitmq
	echo "install rabbitmq server successfully"
}

main
