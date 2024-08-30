#!/bin/bash
# Deploy the gpdb binary.
# To find the gpdb binary tarball:
# 1. If $GPDB_BIN_PATH is not empty, the value of it will be used as the tarball path.
# 2. Otherwise it searches for the single '.tar.gz' file under '/home/gpadmin/gpdb_bin'
#    and use it. More than one `.tag.gz` files exist under that directory causes a error.
# 3. Report an error if above steps cannot find a tarball.

set -ex

GPDB_BIN_TMP_DIR=${GPDB_BIN_TMP_DIR-"/home/gpadmin/gpdb_bin_tmp"}
GPDB_BIN_DIR=${GPDB_BIN_DIR-"/home/gpadmin/gpdb_bin"}
COORDINATOR_DATA_DIRECTORY=${MASTER_DATA_DIRECTORY}

SEGMENT_BASE_DIRS=${SEGMENT_BASE_DIRS-" "}
SEGMENT_PER_HOST=${SEGMENT_PER_HOST-3}
PGPORT=${PGPORT-15432}
PORT_BASE=${PORT_BASE-6000}

_setup_ssh() {
    mkdir -p "${HOME}/.ssh"
    touch "${HOME}/.ssh/authorized_keys" "${HOME}/.ssh/known_hosts" "${HOME}/.ssh/config"
    if [ ! -f "${HOME}/.ssh/id_rsa" ]; then
      ssh-keygen -t rsa -N "" -f "${HOME}/.ssh/id_rsa"
    fi
    cat "${HOME}/.ssh/id_rsa.pub" >> "${HOME}/.ssh/authorized_keys"
    chmod 0600 "${HOME}/.ssh/authorized_keys"
    ssh-keyscan $(hostname) > ${HOME}/.ssh/known_hosts
    cat << 'NOROAMING' >> "${HOME}/.ssh/config"
Host *
  UseRoaming no
NOROAMING
    chown -R "${user}" "${HOME}/.ssh"
}

_generate_gpfdist_certs() {
    local csr="server.req"
    local key="server.key"
    local cert="server.crt"

    mkdir -p /home/gpadmin/.rnd
    # create the csr
    openssl req -new -passin pass:password -passout pass:password -text -out $csr 2>&1 <<-EOF
US
California
Palo Alto
Pivotal
GPDB
127.0.0.1
gpdb@127.0.0.1
.
.
EOF

    [ -f ${csr} ] && openssl req -text -noout -in ${csr} 2>&1

    # create the key
    openssl rsa -in privkey.pem -passin pass:password -passout pass:password -out ${key}

    # create the certificate
    openssl x509 -in ${csr} -out ${cert} -req -signkey ${key} -days 1000

    chmod og-rwx ${key}

    mkdir -p ${COORDINATOR_DATA_DIRECTORY}/gpfdists

    # The certificates need to be existing on coordinator and all segments
    cp server.key ${COORDINATOR_DATA_DIRECTORY}/gpfdists/server.key
    cp server.crt ${COORDINATOR_DATA_DIRECTORY}/gpfdists/server.crt
    cp server.key ${COORDINATOR_DATA_DIRECTORY}/gpfdists/client.key
    cp server.crt ${COORDINATOR_DATA_DIRECTORY}/gpfdists/client.crt
    cp server.crt ${COORDINATOR_DATA_DIRECTORY}/gpfdists/root.crt
    for dir in $(find ${SEGMENT_BASE_DIR} -name pg_hba.conf)
    do
        cp -r ${COORDINATOR_DATA_DIRECTORY}/gpfdists $(dirname $dir)
    done

    rm -f server.* privkey.pem
}

_generate_signed_cert() {
    openssl req -new -newkey rsa:2048 -nodes -subj "/C=US/ST=State/L=Locality/O=Pivotal/CN=$1" -keyout $1.key -out $1.csr
    openssl x509 -req -in $1.csr -CA ca.crt -CAkey ca.key -days 365 -out $1.crt -sha256 -CAcreateserial \
      -extfile <(printf "subjectAltName=IP:127.0.0.1,DNS:localhost")
    chmod 600 $1.key
}

_set_ssl_on() {
    echo "ssl=on" >> $1/postgresql.conf
    echo "GPDB_VERSION: ${GPDB_VERSION}"
    if [ ! ${GPDB_VERSION} = "5" ]; then
    cat >> $1/postgresql.conf <<-EOF
ssl_cert_file='server.crt'
ssl_key_file='server.key'
ssl_ca_file='root.crt'
EOF
    fi

    echo "hostssl     all         ssltestuser 0.0.0.0/0    cert" >> $1/pg_hba.conf
    echo "hostssl     all         gpadmin 0.0.0.0/0    trust" >> $1/pg_hba.conf
    echo "hostnossl     all         testnossl 0.0.0.0/0    trust" >> $1/pg_hba.conf
}

function update_gpdb_certs() {
    for dir in $(find ${COORDINATOR_DATA_DIRECTORY}/../.. -name pg_hba.conf)
        do
            if [[ ${COORDINATOR_DATA_DIRECTORY} -ef $(dirname $dir) ]]; then
                echo "$(dirname $dir) already has certs"
            else
                cp -rf ${COORDINATOR_DATA_DIRECTORY}/server.* $(dirname $dir)/
                cp -rf ${COORDINATOR_DATA_DIRECTORY}/root.crt $(dirname $dir)/
            fi
        done
}

_setup_gpdb_ssl() {
    mkdir -p ~/.postgresql
    pushd ~/.postgresql
    openssl req -new -newkey rsa:2048 -days 365 -nodes -x509 \
        -subj "/C=US/ST=State/L=Locality/O=Pivotal/CN=rootca" -extensions san -config \
        <(echo "[req]";
        echo distinguished_name=req;
        echo "[san]";
        echo subjectAltName=IP:127.0.0.1,DNS:localhost
        echo basicConstraints=CA:TRUE
        ) \
        -keyout ca.key  -out ca.crt

    _generate_signed_cert localhost
    _generate_signed_cert ssltestuser

    mv localhost.crt ${COORDINATOR_DATA_DIRECTORY}/server.crt
    mv localhost.key ${COORDINATOR_DATA_DIRECTORY}/server.key
    mv ssltestuser.crt postgresql.crt
    mv ssltestuser.key postgresql.key
    cp ca.crt root.crt
    mv ca.crt ${COORDINATOR_DATA_DIRECTORY}/root.crt

    update_gpdb_certs
    for dir in $(find $COORDINATOR_DATA_DIRECTORY/../../.. -name pg_hba.conf)
        do
            _set_ssl_on $(dirname $dir)/
    done

    popd
}

# Check if the gpdb has been deployed already
if [ -d ${GPDB_PREFIX} ] && [ ! -z "$(ls -A ${GPDB_PREFIX})" ]; then
   echo "gpdb has been deployed to '${GPDB_PREFIX}'. Nothing will be done."
   exit 0
fi

# Find the gpdb tarball.
if [ "$GPDB_BIN_PATH" != "" ]; then
    # Use the specific tarball
    if [ ! -f "$GPDB_BIN_PATH" ]; then
        >&2 echo "Cannot find the default gpdb tarball '$GPDB_BIN_PATH'."
        exit 1
    fi
else
    # try to find a tarball under '/home/gpadmin/gpdb_bin'
    files=($(find -L ${GPDB_BIN_DIR} -type f -name "*.tar.gz"))
    if [ "${#files[@]}" != "1" ]; then
        >&2 echo "There shoud be one and only one '.tar.gz' file under '${GPDB_BIN_DIR}'."
        exit 1
    fi
    GPDB_BIN_PATH="${files[0]}"
fi

echo "Using gpdb bin tarball from '${GPDB_BIN_PATH}'."

# Create a temp dir to extract tarball
mkdir -p "${GPDB_BIN_TMP_DIR}"
tar -C ${GPDB_BIN_TMP_DIR} -xzf "${GPDB_BIN_PATH}"

sudo mkdir -p "${GPDB_PREFIX}"
echo "Copying gpdb to '${GPDB_PREFIX}'..."
sudo mv "${GPDB_BIN_TMP_DIR}"/* "${GPDB_PREFIX}"
rm -rd "${GPDB_BIN_TMP_DIR}"

sudo chown -R gpadmin ${GPDB_PREFIX}

# Source the greenplum_path.sh to get the $GPHOME
source ${GPDB_PREFIX}/greenplum_path.sh
if [ "${GPDB_PREFIX}" != "${GPHOME}" ]; then
    >&2 echo "\$GPDB_PREFIX and \$GPHOME, doesn't match. Something wrong with Dockerfile?"
    >&2 echo "${GPDB_PREFIX} vs ${GPHOME}"
    exit 1
fi
echo "The '\$GPHOME' is ${GPHOME}."
GPDB_VERSION=$(grep GP_MAJOR "${GPHOME}"/include/pg_config.h | awk '{print $3;}' | tr -d \")

# Centos6 & gpdb are stupid enough to not find the right python so file
if [ -e "/etc/centos-release" ] && grep "CentOS release 6" "/etc/centos-release"; then
    sudo ln -s ${GPDB_PREFIX}/ext/python/lib/libpython2.7.so.1.0 /usr/lib64
fi

echo $(hostname) > hosts

# Setup ssh
# Start sshd
if [ -f /etc/redhat-release ]; then
    # For Centos6 we need to start up updated sshd
    if grep -q "CentOS release 6" /etc/redhat-release; then
        sudo /usr/local/sbin/sshd
    else
        sudo /usr/sbin/sshd
    fi
else
    sudo /usr/sbin/sshd
fi
# Setup hosts and exchange ssh-keys
_setup_ssh
# gpssh-exkeys is basically doing the same thing as _setup_ssh. But it doesn't
# play well with hostname "localhost". Use the below one if you meet problem with ssh keys.
#gpssh-exkeys -f hosts

# Initialize gpdb
mkdir -p ${MASTER_BASE_DIR}
mkdir -p ${SEGMENT_BASE_DIR}
for ((i=0; i<$SEGMENT_PER_HOST; i++)); do
    SEGMENT_BASE_DIRS=" $SEGMENT_BASE_DIR$SEGMENT_BASE_DIRS"
done

cat > init_config <<-EOF
ARRAY_NAME="Greenplum Data Platform"
declare -a DATA_DIRECTORY=($SEGMENT_BASE_DIRS)
SEG_PREFIX=gpseg
PORT_BASE=${PORT_BASE}
MASTER_HOSTNAME=$(hostname)
MASTER_PORT=${PGPORT}
MASTER_DIRECTORY=$MASTER_BASE_DIR
TRUSTED_SHELL=ssh
ENCODING=UNICODE
EOF

CLUSTER_CONFIG_POSTGRES_ADDONS=clusterConfigPostgresAddonsFile
if [ -f ${CLUSTER_CONFIG_POSTGRES_ADDONS} ]; then
    rm -f ${CLUSTER_CONFIG_POSTGRES_ADDONS}
fi

# Add fsync-off for all gpdemo deployments
cat >> ${CLUSTER_CONFIG_POSTGRES_ADDONS} <<-EOF
fsync=off
EOF

# Add GUCs for mirror-less GPDB6 and later release
if [ ${GPDB_VERSION} -ge "6" ]; then
    echo "wal_level=minimal" >> ${CLUSTER_CONFIG_POSTGRES_ADDONS}
    echo "max_wal_senders=0" >> ${CLUSTER_CONFIG_POSTGRES_ADDONS}
    echo "gp_dispatch_keepalives_idle=30" >> ${CLUSTER_CONFIG_POSTGRES_ADDONS}
    echo "gp_dispatch_keepalives_interval=10" >> ${CLUSTER_CONFIG_POSTGRES_ADDONS}
    echo "gp_dispatch_keepalives_count=4" >> ${CLUSTER_CONFIG_POSTGRES_ADDONS}
fi
echo ""
echo "==============================================="
echo "CLUSTER_CONFIG_POSTGRES_ADDONS: ${CLUSTER_CONFIG_POSTGRES_ADDONS}"
echo "-----------------------------------------------"
cat ${CLUSTER_CONFIG_POSTGRES_ADDONS}
echo "==============================================="
echo ""

# gpinitsystem doesn't respect the exit code convention
gpinitsystem -a -c init_config -p ${CLUSTER_CONFIG_POSTGRES_ADDONS} -h hosts || echo "gpinitsystem exit code $?"
echo "gpdb cluster setup finished."

# Create a user with password
echo "create a gpdb user 'testpass' with password 'test123'..."
psql -c "DROP ROLE IF EXISTS testpass" postgres
psql -c "CREATE ROLE testpass PASSWORD 'test123' SUPERUSER LOGIN" postgres
echo "host all testpass 127.0.0.1/32 password" >> $COORDINATOR_DATA_DIRECTORY/pg_hba.conf

# Generate gpfdist certificates
_generate_gpfdist_certs
if [ -f /etc/pki/tls/openssl.cnf ]; then
    # centos
    cp /etc/pki/tls/openssl.cnf $GPDB_PREFIX/etc/openssl.cnf
elif [ -f /etc/ssl/openssl.cnf ]; then
    # ubuntu
    cp /etc/ssl/openssl.cnf $GPDB_PREFIX/etc/openssl.cnf
fi

# Setup pgbouncer config
echo '[databases]
* = host=127.0.0.1 port=15432

[pgbouncer]
pidfile = /tmp/pgbouncer.pid
logfile = /tmp/pgbouncer.log
listen_addr = 127.0.0.1
listen_port = 15433
unix_socket_dir = /tmp
auth_type = trust
auth_file = /tmp/userlist.txt
pool_mode = session
max_client_conn = 100
default_pool_size = 5
ignore_startup_parameters = extra_float_digits' >  /tmp/pgbouncer.ini
echo '"gpadmin" "password"' > /tmp/userlist.txt

# Setup gpdb ssl config
_setup_gpdb_ssl ${GPDB_VERSION}

# To let docker's host can access the gpdb through the exposed port
echo "host all gpadmin 0.0.0.0/0 trust" >> ${COORDINATOR_DATA_DIRECTORY}/pg_hba.conf
# Retart with kerberos if the kerberos has been started
if [ -f /var/kerberos/krb5kdc/gpdb.keytab ]; then
    echo "host all gpss/localhost@GPDF.CI 0.0.0.0/0 gss include_realm=1 krb_realm=GPDF.CI" >> ${COORDINATOR_DATA_DIRECTORY}/pg_hba.conf
    USER=gpadmin gpconfig -c krb_server_keyfile -v '/var/kerberos/krb5kdc/gpdb.keytab'
else
    echo "WARNING: kerbose has not been configured thus gpdb started without kerbose support."
fi

gpstop -a -r
