#!/bin/bash -l
set -eox pipefail

install_kerberos(){
if [[ $TARGET_OS == centos* ]]; then
    yum -y install krb5-libs krb5-server krb5-workstation krb5-auth-dialog
    yum -y install cyrus-sasl-gssapi
    export KDC_PATH=/var/kerberos/krb5kdc
elif [[ $TARGET_OS == ubuntu* ]]; then
    apt-get install -y krb5-kdc krb5-admin-server krb5-config
    apt-get install -y libsasl2-modules-gssapi-mit
    export KDC_PATH=/etc/krb5kdc
    mkdir -p /var/kerberos/krb5kdc
fi
}
