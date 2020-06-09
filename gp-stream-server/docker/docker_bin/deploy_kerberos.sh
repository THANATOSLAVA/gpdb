#!/bin/bash

set -e

if [ -f /var/kerberos/krb5kdc/gpss.keytab ]; then
    echo "kerberos has been deployed before. Nothing will be done."
    exit 0
fi

if [[ $(id -u) -ne 0 ]] ; then
    echo "Please run as root (with sudo or su)"
    exit 1
fi

mkdir -p /var/kerberos/krb5kdc

# Creates configs
echo "
[logging]
default = FILE:/var/log/krb5libs.log
kdc = FILE:/var/log/krb5kdc.log
admin_server = FILE:/var/log/kadmind.log

[libdefaults]
default_realm = GPDF.CI
dns_lookup_realm = false
dns_lookup_kdc = false
ticket_lifetime = 24h
forwardable = true
rdns = false
pkinit_anchors = /etc/pki/tls/certs/ca-bundle.crt
default_realm = GPDF.CI

[realms]
GPDF.CI = {
    kdc = localhost
    admin_server = localhost
}

[domain_realm]
127.0.0.1 = GPDF.CI
localhost = GPDF.CI
" > /etc/krb5.conf

mkdir -p /etc/krb5kdc

echo "
[kdcdefaults]
kdc_ports = 88
kdc_tcp_ports = 88

[realms]
GPDF.CI = {
    acl_file = /etc/krb5kdc/kadm5.acl
    dict_file = /usr/share/dict/words
    admin_keytab = /var/kerberos/krb5kdc/kadm5.keytab
    supported_enctypes = aes256-cts:normal aes128-cts:normal des3-hmac-sha1:normal arcfour-hmac:normal camellia256-cts:normal camellia128-cts:normal des-hmac-sha1:normal des-cbc-md5:normal des-cbc-crc:normal
}
" > /etc/krb5kdc/kdc.conf

echo "
*/admin@GPDF.CI *
" > /etc/krb5kdc/kadm5.acl

# Start kerberos
# Creates kerberos KDC database
kdb5_util create -r GPDF.CI -s -P changeme
KRB5_KDC_PROFILE=/etc/krb5kdc/kdc.conf krb5kdc
kadmin.local -q "addprinc -randkey gpadmin/localhost@GPDF.CI"
kadmin.local -q "addprinc -randkey gpss/localhost@GPDF.CI"
kadmin.local -q "addprinc -randkey gpdb/localhost@GPDF.CI"
kadmin.local -q "addprinc -randkey postgres/localhost@GPDF.CI"
kadmin.local -q "addprinc -randkey zookeeper/localhost@GPDF.CI"
kadmin.local -q "addprinc -randkey kafka/localhost@GPDF.CI"
kadmin.local -q "ktadd  -norandkey -k /var/kerberos/krb5kdc/gpss.keytab gpss/localhost@GPDF.CI"
kadmin.local -q "ktadd  -norandkey -k /var/kerberos/krb5kdc/gpdb.keytab gpdb/localhost@GPDF.CI"
# NOTE: Use the gpdb.keytab for postgress.
# See test "Gpss user for kerberos: gpss/localhost can connect db successfully"
kadmin.local -q "ktadd  -norandkey -k /var/kerberos/krb5kdc/gpdb.keytab postgres/localhost@GPDF.CI"
kadmin.local -q "ktadd  -norandkey -k /var/kerberos/krb5kdc/zookeeper.keytab zookeeper/localhost@GPDF.CI"
kadmin.local -q "ktadd  -norandkey -k /var/kerberos/krb5kdc/kafka.keytab kafka/localhost@GPDF.CI"

chown gpadmin /var/kerberos/krb5kdc/gpdb.keytab
chown gpadmin /var/kerberos/krb5kdc/gpss.keytab
chown gpadmin /var/kerberos/krb5kdc/zookeeper.keytab
chown gpadmin /var/kerberos/krb5kdc/kafka.keytab
su gpadmin -c "kinit -k -t /var/kerberos/krb5kdc/gpss.keytab gpss/localhost@GPDF.CI"
su gpadmin -c "klist"

