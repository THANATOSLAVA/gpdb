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
		# reference from: https://www.rabbitmq.com/install-debian.html#apt-quick-start-packagecloud
#		 apt update -y && apt install -y apt-utils && apt install -y curl gnupg debian-keyring debian-archive-keyring apt-transport-https
#
#		apt-key adv --keyserver "hkps://keys.openpgp.org" --recv-keys "0x0A9AF2115F4687BD29803A206B73A36E6026DFCA"
#		apt-key adv --keyserver "keyserver.ubuntu.com" --recv-keys "F77F1EDA57EBB1CC"
#		curl -1sLf 'https://packagecloud.io/rabbitmq/rabbitmq-server/gpgkey' | sudo apt-key add -
#
#		tee /etc/apt/sources.list.d/rabbitmq.list <<EOF
#deb http://ppa.launchpad.net/rabbitmq/rabbitmq-erlang/ubuntu bionic main
#deb-src http://ppa.launchpad.net/rabbitmq/rabbitmq-erlang/ubuntu bionic main
#
#deb https://packagecloud.io/rabbitmq/rabbitmq-server/ubuntu/ bionic main
#deb-src https://packagecloud.io/rabbitmq/rabbitmq-server/ubuntu/ bionic main
#EOF
		;;
	esac
}

_install-rabbitmq() {
	case ${OS} in
	rhel6)
		yum install -y socat logrotate erlang-22.3.4.12-1.el6.x86_64 rabbitmq-server-3.8.9-1.el6.noarch
		;;
	rhel7)
		yum install -y socat logrotate erlang-23.3.4.3-1.el7.x86_64 rabbitmq-server-3.8.16-1.el7.noarch
		;;
	rhel8)
		yum install -y socat logrotate erlang-23.3.4.3-1.el8.x86_64 rabbitmq-server-3.8.16-1.el8.noarch
		;;
	photon3)
		echo -e "password\npassword" | passwd root -x 3650
		yum install -y rabbitmq-server
		ln -s /usr/lib/rabbitmq/lib/rabbitmq_server-*/sbin/* /usr/sbin/
		;;
	ubuntu18.04)
		apt-get update -y
#		apt-get install -y erlang-base \
#			erlang-asn1 erlang-crypto erlang-eldap erlang-ftp erlang-inets \
#			erlang-mnesia erlang-os-mon erlang-parsetools erlang-public-key \
#			erlang-runtime-tools erlang-snmp erlang-ssl \
#			erlang-syntax-tools erlang-tftp erlang-tools erlang-xmerl
#
#		apt-get install -y rabbitmq-server --fix-missing
		apt-get install -y rabbitmq-server

		;;
	esac
}

_start-rabbitmq() {
	case ${OS} in
	rhel6)
		/etc/init.d/rabbitmq-server start
		;;
	rhel7|photon3|rhel8)
		nohup /usr/sbin/rabbitmq-server &
		;;
	ubuntu18.04)
		/etc/init.d/rabbitmq-server start
		;;
	esac

	# on centos7 docker container, we don't known when the rabbitmq-server is ready
	while ! netstat -tunlp | grep :5672; do
		echo "rabbitmq server is not ready."
		sleep 5
	done

	# We can use rabbitmqctl cli after listening port 25672 successfully
	while ! netstat -tunlp | grep :25672; do
		echo "rabbitmq node port is not ready."
		sleep 5
	done

  if [[ "${OS}" == "ubuntu18.04" ]]; then
  	sleep 15
  else
		rabbitmqctl await_startup
	fi

	echo "Cool, rabbitmq server is ready."
}

_config-rabbitmq() {
	rabbitmqctl add_vhost vhost_gpss

	rabbitmqctl add_user gpadmin changeme
	rabbitmqctl set_permissions -p vhost_gpss gpadmin ".*" ".*" ".*"
	rabbitmqctl set_permissions -p / gpadmin ".*" ".*" ".*"
	rabbitmqctl set_user_tags gpadmin administrator
}

main() {
	_install-dependencies
	_install-rabbitmq
	_start-rabbitmq
	_config-rabbitmq
	echo "deploy rabbitmq server successfully"
}

main
