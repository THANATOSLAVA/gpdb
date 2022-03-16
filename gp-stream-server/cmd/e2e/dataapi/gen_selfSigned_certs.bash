#!/bin/bash

if [ "$#" -ne 1 ]; then
    echo "Usage: gen_selfSigned_certs.bash CERTS_PATH"
    exit 1
fi

CERTS_PATH=$1

function generate_certs() {
	mkdir -p ${CERTS_PATH}
	pushd ${CERTS_PATH}
	rm -f *.crt *.key *.csr *.srl

  # gen self-signed server.crt
  openssl req -x509 -newkey rsa:4096 -sha256 -days 3650 -nodes \
    -keyout server.key -out server.crt -extensions san -config \
    <(echo "[req]";
      echo distinguished_name=req;
      echo "[san]";
      echo subjectAltName=IP:127.0.0.1,DNS:gpss_s
      ) \
    -subj "/CN=gpss_s"

	cp server.crt ca.crt

  # gen client key
  openssl genrsa -out client.key 2048
  # gen client csr with SAN
  openssl req -new -key client.key -subj "/CN=gpss_s" \
  -extensions san -config \
    <(echo "[req]";
      echo distinguished_name=req;
      echo "[san]";
      echo subjectAltName=IP:127.0.0.1,DNS:gpss_s
      ) \
  -out client.csr
  # sign client csr by ca.crt(server.crt)
  openssl x509 -req -in client.csr -CA server.crt -CAkey server.key -CAcreateserial -days 3650 -out client.crt

	rm -f *.csr *.srl
	chmod +r *.key
	popd
}

generate_certs