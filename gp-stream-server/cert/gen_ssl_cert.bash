#!/bin/bash

function generate_server_certs() {
  openssl req -x509 -newkey rsa:4096 -sha256 -days 3650 -nodes \
    -keyout rootCA.key -out rootCA.pem -extensions san -config \
    <(echo "[req]";
      echo distinguished_name=req;
      echo "[san]"
      ) \
    -subj "/CN=gpss_s"

  openssl genrsa -out server.key 2048
  openssl req -new -key server.key -subj "/CN=gpss_s" -out server.csr

  openssl x509 -req -in server.csr -CA rootCA.pem -CAkey rootCA.key -CAcreateserial -days 3650 -out server.crt

  chmod +r *.key
}

function generate_client_certs() {
  openssl req -x509 -newkey rsa:4096 -sha256 -days 3650 -nodes \
    -keyout ca.key -out ca.crt -extensions san -config \
    <(echo "[req]";
      echo distinguished_name=req;
      echo "[san]"
      ) \
    -subj "/CN=gpss_s"

  openssl genrsa -out client.key 2048
  openssl req -new -key client.key -subj "/CN=gpss_s" -out client.csr

  openssl x509 -req -in client.csr -CA ca.crt -CAkey ca.key -CAcreateserial -days 3650 -out client.crt

  chmod +r *.key
}

generate_server_certs
generate_client_certs