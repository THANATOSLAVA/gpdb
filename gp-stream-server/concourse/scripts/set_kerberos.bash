#!/bin/bash
set -ex
#To clean kerberos env
#/bin/systemctl stop krb5kdc.service
#/bin/systemctl stop kadmin.service
#kdestroy
TARGET_OS=$1
export LD_LIBRARY_PATH=
rm -rf /var/kerberos/krb5kdc/principal*
rm -rf /var/kerberos/krb5kdc/*.keytab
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
 renew_lifetime = 7d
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
if [[ $TARGET_OS == centos* ]]; then
    sed -i 's/EXAMPLE.COM/GPDF.CI/g' /var/kerberos/krb5kdc/kadm5.acl
    sed -i 's/EXAMPLE.COM/GPDF.CI/g' /var/kerberos/krb5kdc/kdc.conf
elif [[ $TARGET_OS == ubuntu* ]]; then
    touch /etc/krb5kdc/kadm5.acl
    sed -i 's/EXAMPLE.COM/GPDF.CI/g' /etc/krb5kdc/kdc.conf
fi
kdb5_util create -r GPDF.CI -s -P changeme
krb5kdc
kadmin.local -q "addprinc -randkey gpss/localhost@GPDF.CI"
kadmin.local -q "addprinc -randkey postgres/localhost@GPDF.CI"
kadmin.local -q "addprinc -randkey gpdb/localhost@GPDF.CI"
kadmin.local -q "ktadd  -norandkey -k /var/kerberos/krb5kdc/gpss.keytab gpss/localhost@GPDF.CI"
kadmin.local -q "ktadd  -norandkey -k /var/kerberos/krb5kdc/gpdb.keytab postgres/localhost@GPDF.CI"
kadmin.local -q "ktadd  -norandkey -k /var/kerberos/krb5kdc/gpdb.keytab gpdb/localhost@GPDF.CI"

chown gpadmin:gpadmin /var/kerberos/krb5kdc/gpdb.keytab
chown gpadmin:gpadmin /var/kerberos/krb5kdc/gpss.keytab
su gpadmin -c 'LD_LIBRARY_PATH= kinit -k -t /var/kerberos/krb5kdc/gpss.keytab gpss/localhost@GPDF.CI && LD_LIBRARY_PATH= klist'
