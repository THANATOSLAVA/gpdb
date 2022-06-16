#!/bin/bash
pushd .
mkdir -p "$1"
cd "$1"

openssl genrsa -out ca.key 2048
openssl req -x509 -new -nodes -key ca.key -sha256 -days 36500 -out ca.pem -subj "/C=CN/ST=Beijing/L=Beijing/O=vmware/OU=cibg/CN=vmware.com"

openssl genrsa -out server.key 2048
openssl req -new -key server.key -out server.csr -subj "/C=CN/ST=Beijing/L=Beijing/O=vmware/OU=cibg/CN=greenplum.vmware.com"
openssl x509 -req -in server.csr -CA ca.pem -CAkey ca.key -CAcreateserial -out server.pem -days 36500 -sha256 -extensions v3_req

openssl genrsa -out client.key 2048
openssl req -new -key client.key -out client.csr -subj "/C=CN/ST=Beijing/L=Beijing/O=vmware/OU=cibg/CN=greenplum.vmware.com"
openssl x509 -req -in client.csr -CA ca.pem -CAkey ca.key -CAcreateserial -out client.pem -days 36500 -sha256 -extensions v3_req

openssl pkcs12 -export -in client.pem -inkey client.key -out client.p12 -password pass:client

rm -f ca.srl client.csr client.p12 server.csr
chmod 600 *.key
popd