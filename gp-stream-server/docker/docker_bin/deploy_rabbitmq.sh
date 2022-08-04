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
	rhel7|rhel8)
		sudo /usr/sbin/rabbitmq-plugins enable rabbitmq_stream
		nohup sudo /usr/sbin/rabbitmq-server &
		;;
	ubuntu18.04)
		sudo /usr/sbin/rabbitmq-plugins enable rabbitmq_stream
		sudo /usr/sbin/rabbitmq-server -detached
		;;
	*)  
		echo "The system does not support rabbitmq."
        return 0
        ;;
	esac

	# on centos7 docker container, we don't known when the rabbitmq-server is ready
	while ! netstat -tunlp | grep :5672; do
		echo "rabbitmq server is not ready."
		sleep 5
	done

	# on centos7 docker container, we don't known when the rabbitmq-server stream is ready
	while ! netstat -tunlp | grep :5552; do
		echo "rabbitmq stream server is not ready."
		sleep 5
	done

	# We can use rabbitmqctl cli after listening port 25672 successfully
	while ! netstat -tunlp | grep :25672; do
		echo "rabbitmq node port is not ready."
		sleep 5
	done

	sudo rabbitmqctl await_startup

	echo "Cool, rabbitmq server is ready."
}

_config-rabbitmq() {
	sudo rabbitmqctl add_vhost vhost_gpss

	sudo rabbitmqctl add_user gpadmin changeme
	sudo rabbitmqctl set_permissions -p vhost_gpss gpadmin ".*" ".*" ".*"
	sudo rabbitmqctl set_permissions -p / gpadmin ".*" ".*" ".*"
	sudo rabbitmqctl set_user_tags gpadmin administrator
}

main() {
	_start-rabbitmq
	case ${OS} in
	rhel7|rhel8|ubuntu18.04)
		_config-rabbitmq
		echo "deploy rabbitmq server successfully"
		;;
	*)
		echo "The system does not support rabbitmq."
		;;
	esac
}

main
