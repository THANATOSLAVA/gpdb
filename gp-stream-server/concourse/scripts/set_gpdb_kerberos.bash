#!/bin/bash
echo "host all all 0.0.0.0/0 gss include_realm=1 krb_realm=GPDF.CI" >> ${MASTER_DATA_DIRECTORY}/pg_hba.conf
gpconfig -c krb_server_keyfile -v '/var/kerberos/krb5kdc/gpdb.keytab'
gpstop -ar
