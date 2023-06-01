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

	sudo mkdir -p /etc/rabbitmq/ssl
	sudo chown -R gpadmin /etc/rabbitmq

	# Prepare the SSL directory tree
	mkdir /tmp/testca/
	mkdir /tmp/testca/certs
	mkdir /tmp/testca/private/
	mkdir /tmp/server_gpadmin
	mkdir /tmp/client_gpadmin

	# Prepare the SSL configuration file
	touch /tmp/testca/index.txt
	touch /tmp/testca/index.txt.attr
	touch /tmp/testca/certs/01.pem
	touch /tmp/testca/certs/02.pem
	touch /tmp/testca/serial
	echo '01' > /tmp/testca/serial

	export GODEBUG=x509sha1=1

	# Generate a root CA and two certificate/key pairs (server and client)
	openssl req -config ${GPSS_SRC_PATH}/docker/cfg/openssl.cnf -x509 -days 365 -newkey rsa:2048 -keyout /tmp/testca/private/cakey.pem -out /tmp/testca/cacert.pem -outform PEM -subj /CN=TLSGenSelfSignedtRootCA/L=$$$$/ -nodes

	# The specified certificate file is converted to CER format and output to the specified file
	openssl x509 -in /tmp/testca/cacert.pem -out /tmp/testca/cacert.cer -outform DER

	# Generate leaf certificate and key pair for server
	openssl genpkey -algorithm RSA -outform PEM -out /tmp/server_gpadmin/key.pem -pkeyopt rsa_keygen_bits:2048

	# Generate a new certificate request file, and use the private key file to sign the certificate request, and finally generate a certificate file in PEM format, which contains a new self-signed certificate.
	openssl req -config ${GPSS_SRC_PATH}/docker/cfg/openssl.cnf -new -key /tmp/server_gpadmin/key.pem -keyout /tmp/server_gpadmin/cert.pem -out /tmp/server_gpadmin/req.pem -outform PEM -subj /CN=gpadmin/O=server/L=$$$$/ -nodes

	# Generate a server-side certificate according to the specified OpenSSL configuration file, certificate signing request, certificate authority's private key and certificate and other parameters.
	openssl ca -config ${GPSS_SRC_PATH}/docker/cfg/openssl.cnf -days 3650 -cert /tmp/testca/cacert.pem -keyfile /tmp/testca/private/cakey.pem -in /tmp/server_gpadmin/req.pem -out /tmp/server_gpadmin/cert.pem -outdir /tmp/testca/certs -notext -batch -extensions server_extensions

	# Write out database with new entries
	# Package the specified server certificate, private key, and root certificate of the issuing authority into PKCS#12 format, and generate a keystore file with an empty password.
	openssl pkcs12 -export -out /tmp/server_gpadmin/keycert.p12 -in /tmp/server_gpadmin/cert.pem -inkey /tmp/server_gpadmin/key.pem -certfile /tmp/testca/cacert.pem -passout pass:

	# Will generate leaf certificate and key pair for client
	openssl genpkey -algorithm RSA -outform PEM -out /tmp/client_gpadmin/key.pem -pkeyopt rsa_keygen_bits:2048

	# Generate a new certificate request file, and use the private key file to sign the certificate request, and finally generate a certificate file in PEM format, which contains a new self-signed certificate.
	openssl req -config ${GPSS_SRC_PATH}/docker/cfg/openssl.cnf -new -key /tmp/client_gpadmin/key.pem -keyout /tmp/client_gpadmin/cert.pem -out /tmp/client_gpadmin/req.pem -outform PEM -subj /CN=gpadmin/O=client/L=$$$$/ -nodes

	# Generate a client certificate based on the specified OpenSSL configuration file, certificate signing request, certificate authority's private key and certificate, and other parameters.
	openssl ca -config ${GPSS_SRC_PATH}/docker/cfg/openssl.cnf -days 3650 -cert /tmp/testca/cacert.pem -keyfile /tmp/testca/private/cakey.pem -in /tmp/client_gpadmin/req.pem -out /tmp/client_gpadmin/cert.pem -outdir /tmp/testca/certs -notext -batch -extensions client_extensions

	# Write out database with new entries
	# Pack the specified client certificate, private key, and authority root certificate into PKCS#12 format, and generate a keystore file with an empty password.
	openssl pkcs12 -export -out /tmp/client_gpadmin/keycert.p12 -in /tmp/client_gpadmin/cert.pem -inkey /tmp/client_gpadmin/key.pem -certfile /tmp/testca/cacert.pem -passout pass:

	sudo cp /tmp/server_gpadmin/cert.pem /etc/rabbitmq/ssl/
	sudo chmod 777 /etc/rabbitmq/ssl/cert.pem

	sudo cp /tmp/server_gpadmin/key.pem /etc/rabbitmq/ssl/
	sudo chmod 777 /etc/rabbitmq/ssl/key.pem

	sudo cp /tmp/testca/cacert.pem /etc/rabbitmq/ssl/
	sudo chmod 777 /etc/rabbitmq/ssl/cacert.pem

	echo '
listeners.tcp.default            = 127.0.0.1:5672
listeners.ssl.default            = 127.0.0.1:5671
stream.listeners.tcp.1           = 5552
stream.listeners.ssl.1           = 5551

management.tcp.port              = 15672

ssl_options.cacertfile           = /etc/rabbitmq/ssl/cacert.pem
ssl_options.certfile             = /etc/rabbitmq/ssl/cert.pem
ssl_options.keyfile              = /etc/rabbitmq/ssl/key.pem
ssl_options.verify               = verify_peer
ssl_options.fail_if_no_peer_cert = true
ssl_options.versions.1           = tlsv1.1
ssl_options.versions.2           = tlsv1.2
auth_backends.1                  = rabbit_auth_backend_internal
auth_mechanisms.1                = PLAIN
auth_mechanisms.2                = EXTERNAL
ssl_cert_login_from              = common_name' >  /etc/rabbitmq/rabbitmq.conf

	case ${OS} in
	rhel7|rhel8)
		sudo /usr/sbin/rabbitmq-plugins enable rabbitmq_stream
		sudo /usr/sbin/rabbitmq-plugins enable rabbitmq_auth_mechanism_ssl
		nohup sudo /usr/sbin/rabbitmq-server &
		;;
	ubuntu18.04)
		sudo /usr/sbin/rabbitmq-plugins enable rabbitmq_stream
		sudo /usr/sbin/rabbitmq-plugins enable rabbitmq_auth_mechanism_ssl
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
