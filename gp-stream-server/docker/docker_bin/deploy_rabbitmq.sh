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

	rabbitmqctl await_startup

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
	_start-rabbitmq
	_config-rabbitmq
	echo "deploy rabbitmq server successfully"
}

main
