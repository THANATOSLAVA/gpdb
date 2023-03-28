#!/bin/bash

if [ "$#" -ne 1 ]; then
    echo "Usage: gen_grpc_certs.bash PATH"
    exit 1
fi

CERTS_PATH=$1

function generate_certs() {
	mkdir -p ${CERTS_PATH}
	pushd ${CERTS_PATH}
	rm -f *.crt *.key *.csr *.srl

  openssl req -x509 -newkey rsa:4096 -sha256 -days 3650 -nodes \
    -keyout root.key -out root.crt -extensions san -config \
    <(echo "[req]";
      echo distinguished_name=req;
      echo "[san]";
      echo subjectAltName=DNS:localhost
      echo basicConstraints=CA:TRUE
      ) \
    -subj "/CN=localhost"

  openssl genrsa -out server.key 4096
  openssl req -new -sha256 -key server.key -subj "/CN=localhost" -out server.csr

  openssl x509 -req -sha256 -in server.csr -CA root.crt -CAkey root.key -CAcreateserial -days 3650 -out server.crt \
    -extfile <(printf "subjectAltName=DNS:localhost")

  openssl genrsa -out client.key 4096
  openssl req -new -sha256 -key client.key -subj "/CN=localhost" -out client.csr

  openssl x509 -req -sha256 -in client.csr -CA root.crt -CAkey root.key -CAcreateserial -days 3650 -out client.crt \
    -extfile <(printf "subjectAltName=DNS:localhost")

	rm -f *.csr *.srl
	chmod +r *.key
	popd
}

generate_certs
