#!/bin/bash
_generate_signed_cert() {
    openssl req -new -newkey rsa:2048 -nodes -subj "/C=US/ST=State/L=Locality/O=Pivotal/CN=$1" -keyout $1.key -out $1.csr
    openssl x509 -req -in $1.csr -CA ca.crt -CAkey ca.key -days 365 -out $1.crt -sha256 -CAcreateserial
    chmod 600 $1.key
}

openssl req -new -newkey rsa:2048 -days 365 -nodes -x509 -subj "/C=US/ST=State/L=Locality/O=Pivotal/CN=rootca" -keyout ca.key  -out ca.crt

_generate_signed_cert localhost
_generate_signed_cert ssltestuser
mv localhost.crt ${MASTER_DATA_DIRECTORY}/server.crt
mv localhost.key ${MASTER_DATA_DIRECTORY}/server.key
mv ssltestuser.crt postgresql.crt
mv ssltestuser.key postgresql.key
cp ca.crt root.crt
cp ca.crt ${MASTER_DATA_DIRECTORY}/root.crt

echo "ssl=on" >> ${MASTER_DATA_DIRECTORY}/postgresql.conf

echo "GPDB_VERSION: ${GPDB_MAJOR_VERSION}"
if [ ${GPDB_MAJOR_VERSION} = "gpdb6" ]; then
    cat >> ${MASTER_DATA_DIRECTORY}/postgresql.conf <<-EOF
ssl_cert_file='server.crt'
ssl_key_file='server.key'
ssl_ca_file='root.crt'
EOF
fi

echo "hostssl     all         ssltestuser 0.0.0.0/0    cert" >> ${MASTER_DATA_DIRECTORY}/pg_hba.conf
echo "hostssl     all         gpadmin 0.0.0.0/0    trust" >> ${MASTER_DATA_DIRECTORY}/pg_hba.conf
gpstop -ar