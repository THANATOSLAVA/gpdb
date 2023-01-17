#!/bin/bash

if [ "$#" -ne 1 ]; then
    echo "Usage: gen_incorrect_certs.bash PATH"
    echo "gen_incorrect_certs.bash generates incorrect certs to PATH/incorrect_s & PATH/incorrect_c"
    exit 1
fi

CERTS_PATH=$1
SERVER_PATH=$CERTS_PATH/incorrect_s
CLIENT_PATH=$CERTS_PATH/incorrect_c

function generate_server_certs() {
	mkdir -p ${SERVER_PATH}
	pushd ${SERVER_PATH}
	rm -f *.crt *.key *.csr *.srl

  openssl req -x509 -newkey rsa:4096 -sha256 -days 3650 -nodes \
    -keyout rootCA.key -out rootCA.crt -extensions san -config \
    <(echo "[req]";
      echo distinguished_name=req;
      echo "[san]";
      echo subjectAltName=IP:127.0.0.1,DNS:gpss_s
      ) \
    -subj "/CN=gpss_s"

  openssl req -x509 -new -nodes -key rootCA.key -sha256 -days 36500 -out rootCA.pem -subj "/CN=gpss_s"

  openssl genrsa -out server.key 2048
  openssl req -new -key server.key -subj "/CN=gpss_s" -out server.csr

  openssl x509 -req -in server.csr -CA rootCA.crt -CAkey rootCA.key -CAcreateserial -days 3650 -out server.crt \
    -extfile <(printf "subjectAltName=IP:127.0.0.1,DNS:gpss_s")

	rm -f *.csr *.srl
	chmod +r *.key
	popd
}

function generate_client_certs() {
	mkdir -p ${CLIENT_PATH}
	pushd ${CLIENT_PATH}
	rm -f *.crt *.key *.csr *.srl

  openssl req -x509 -newkey rsa:4096 -sha256 -days 3650 -nodes \
    -keyout ca.key -out ca.crt -extensions san -config \
    <(echo "[req]";
      echo distinguished_name=req;
      echo "[san]";
      echo subjectAltName=IP:127.0.0.1,DNS:gpss_s
      ) \
    -subj "/CN=gpss_s"

  openssl genrsa -out client.key 2048
  openssl req -new -key client.key -subj "/CN=gpss_s" -out client.csr

  openssl x509 -req -in client.csr -CA ca.crt -CAkey ca.key -CAcreateserial -days 3650 -out client.crt \
    -extfile <(printf "subjectAltName=IP:127.0.0.1,DNS:gpss_s")

	rm -f *.csr *.srl
	chmod +r *.key
	popd
}

generate_server_certs
generate_client_certs