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
		apt-get update -y
		apt-get install -y wget logrotate socat curl gnupg apt-transport-https

		curl -1sLf "https://keys.openpgp.org/vks/v1/by-fingerprint/0A9AF2115F4687BD29803A206B73A36E6026DFCA" | sudo gpg --dearmor | sudo tee /usr/share/keyrings/com.rabbitmq.team.gpg > /dev/null
		curl -1sLf https://github.com/rabbitmq/signing-keys/releases/download/3.0/cloudsmith.rabbitmq-erlang.E495BB49CC4BBE5B.key | sudo gpg --dearmor | sudo tee /usr/share/keyrings/rabbitmq.E495BB49CC4BBE5B.gpg > /dev/null
		curl -1sLf https://github.com/rabbitmq/signing-keys/releases/download/3.0/cloudsmith.rabbitmq-server.9F4587F226208342.key | sudo gpg --dearmor | sudo tee /usr/share/keyrings/rabbitmq.9F4587F226208342.gpg > /dev/null

		sudo tee /etc/apt/sources.list.d/rabbitmq.list <<EOF
deb [signed-by=/usr/share/keyrings/rabbitmq.E495BB49CC4BBE5B.gpg] https://ppa1.novemberain.com/rabbitmq/rabbitmq-erlang/deb/ubuntu bionic main
deb-src [signed-by=/usr/share/keyrings/rabbitmq.E495BB49CC4BBE5B.gpg] https://ppa1.novemberain.com/rabbitmq/rabbitmq-erlang/deb/ubuntu bionic main
deb [signed-by=/usr/share/keyrings/rabbitmq.E495BB49CC4BBE5B.gpg] https://ppa2.novemberain.com/rabbitmq/rabbitmq-erlang/deb/ubuntu bionic main
deb-src [signed-by=/usr/share/keyrings/rabbitmq.E495BB49CC4BBE5B.gpg] https://ppa2.novemberain.com/rabbitmq/rabbitmq-erlang/deb/ubuntu bionic main
deb [signed-by=/usr/share/keyrings/rabbitmq.9F4587F226208342.gpg] https://ppa1.novemberain.com/rabbitmq/rabbitmq-server/deb/ubuntu bionic main
deb-src [signed-by=/usr/share/keyrings/rabbitmq.9F4587F226208342.gpg] https://ppa1.novemberain.com/rabbitmq/rabbitmq-server/deb/ubuntu bionic main
deb [signed-by=/usr/share/keyrings/rabbitmq.9F4587F226208342.gpg] https://ppa2.novemberain.com/rabbitmq/rabbitmq-server/deb/ubuntu bionic main
deb-src [signed-by=/usr/share/keyrings/rabbitmq.9F4587F226208342.gpg] https://ppa2.novemberain.com/rabbitmq/rabbitmq-server/deb/ubuntu bionic main
EOF
		;;
	esac
}

_install-rabbitmq() {
	case ${OS} in
	rhel7)
		wget https://github.com/rabbitmq/erlang-rpm/releases/download/v26.1.2/erlang-26.1.2-1.el7.x86_64.rpm
		wget https://github.com/rabbitmq/rabbitmq-server/releases/download/v3.12.10/rabbitmq-server-3.12.10-1.el8.noarch.rpm
		yum install -y socat logrotate erlang-26.1.2-1.el7.x86_64.rpm rabbitmq-server-3.12.10-1.el8.noarch.rpm
		;;
	rhel8)
		yum install -y socat logrotate erlang-26.1.2-1.el8.x86_64 rabbitmq-server-3.12.10-1.el8.noarch
		;;
	ubuntu18.04)
		sudo apt-get update -y
		sudo apt-get install -y erlang-base \
                        erlang-asn1 erlang-crypto erlang-eldap erlang-ftp erlang-inets \
                        erlang-mnesia erlang-os-mon erlang-parsetools erlang-public-key \
                        erlang-runtime-tools erlang-snmp erlang-ssl \
                        erlang-syntax-tools erlang-tftp erlang-tools erlang-xmerl

		sudo apt-get install rabbitmq-server=3.12.10-1 -y --fix-missing
		;;
	esac
}

main() {
	_install-dependencies
	_install-rabbitmq
	echo "install rabbitmq server successfully"
}

main
