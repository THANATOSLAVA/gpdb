#!/bin/bash

set -eox pipefail
export HOME_DIR=$PWD

source $HOME_DIR/gpss_src/concourse/scripts/common.bash
source $HOME_DIR/gpss_src/concourse/scripts/set_test_env.bash

function setup_pgbouncer() {
echo '[databases]
* = host=127.0.0.1 port=15432

[pgbouncer]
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
}

# run test function
function run_test() {
    cd $HOME_DIR

    mkdir gopath
    export PATH=/usr/local/bin:$PATH
    export GOPATH=$HOME_DIR/gopath
    export PATH=$GOPATH/bin:$PATH
    export GO111MODULE=on
    export GOPROXY=https://proxy.golang.org/
    go get github.com/onsi/ginkgo/ginkgo

    SRC_PATH=$GOPATH/src/github.com/pivotal
    mkdir -p $SRC_PATH
    export GPSS_SRC_PATH=$SRC_PATH/gp-stream-server
    cp -r `pwd`/gpss_src $GPSS_SRC_PATH
    cd $GPSS_SRC_PATH

    . $GPDB_PREFIX/greenplum_path.sh
    . $HOME_DIR/gpdb_src/gpAux/gpdemo/gpdemo-env.sh
    mkdir -p /tmp/gpkafka_coverage/

    setup_pgbouncer
    # run test
    make cmde2e
    make gpkafkatest
    pushd kafkaload
    make test
    popd

    # Check code coverage
    if [ -z "$MIN_COVERAGE_PERCENT" ]; then
        echo 'FATAL: Need to set $MIN_COVERAGE_PERCENT'
        exit 1
    fi

    echo 'mode: count' > coverage_full
	tail -q -n +2 /tmp/gpkafka_coverage/* | grep -f coverage_package | grep -v mock >> coverage_full

    go tool cover -func=coverage_full
    PERCENT=`go tool cover -func=coverage_full|tail -1| awk '{print $3}' | tr -d '%'`
    MORE_CODE_COVERAGE=`echo $PERCENT $MIN_COVERAGE_PERCENT| awk '{print ($1 < $2)}'`
    if [ $MORE_CODE_COVERAGE -eq 1 ]; then
        echo "FATAL: Need more test cases"
        exit 1
    else
        echo "Coverage passed"
    fi
}

function setup_kerberos() {
    export LD_LIBRARY_PATH=
    install_kerberos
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
 localhost = GPDF.CI
" > /etc/krb5.conf
    sed -i 's/EXAMPLE.COM/GPDF.CI/g' ${KDC_PATH}/kdc.conf
    if [[ $TARGET_OS == centos* ]]; then
        sed -i 's/EXAMPLE.COM/GPDF.CI/g' ${KDC_PATH}/kadm5.acl
    else
        touch ${KDC_PATH}/kadm5.acl
    fi
    kdb5_util create -r GPDF.CI -s -P changeme
    kadmin.local -q "addprinc -pw changeme admin/admin"

    krb5kdc
    kadmind

    kadmin.local -q "addprinc -randkey zookeeper/localhost@GPDF.CI"
    kadmin.local -q "addprinc -randkey kafka/localhost@GPDF.CI"
    kadmin.local -q "addprinc -randkey gpss/localhost@GPDF.CI"
    kadmin.local -q "ktadd  -norandkey -k /var/kerberos/krb5kdc/zookeeper.keytab zookeeper/localhost@GPDF.CI"
    kadmin.local -q "ktadd  -norandkey -k /var/kerberos/krb5kdc/kafka.keytab kafka/localhost@GPDF.CI"
    kadmin.local -q "ktadd  -norandkey -k /var/kerberos/krb5kdc/gpss.keytab gpss/localhost@GPDF.CI"
}


function prepare_kafka_kerberos() {
    mkdir -p /etc/kafka
    echo '
Server{
    com.sun.security.auth.module.Krb5LoginModule required
    useKeyTab=true
    storeKey=true
    useTicketCache=false
    keyTab="/var/kerberos/krb5kdc/zookeeper.keytab"
    principal="zookeeper/localhost@GPDF.CI";
};' >  /etc/kafka/zookeeper_jaas.conf

    echo '
authProvider.1=org.apache.zookeeper.server.auth.SASLAuthenticationProvider
requireClientAuthScheme=sasl
jaasLoginRenew=3600000' >> etc/kafka/zookeeper.properties

    echo '
KafkaServer {
    com.sun.security.auth.module.Krb5LoginModule required
    useKeyTab=true
    storeKey=true
    keyTab="/var/kerberos/krb5kdc/kafka.keytab"
    principal="kafka/localhost@GPDF.CI";
};

Client {
    com.sun.security.auth.module.Krb5LoginModule required
    useKeyTab=true
    storeKey=true
    keyTab="/var/kerberos/krb5kdc/zookeeper.keytab"
    principal="zookeeper/localhost@GPDF.CI";
};' >  /etc/kafka/kafka_server_jaas.conf

}

function install_startup_kafka() {
    
    tar xf $HOME_DIR/bin_confluent/confluent-oss-5.0.0-2.11.tar.gz
    cd confluent-5.0.0
    prepare_kafka_kerberos
    export KAFKA_OPTS="-Djava.security.krb5.conf=/etc/krb5.conf -Djava.security.auth.login.config=/etc/kafka/zookeeper_jaas.conf"
    bin/zookeeper-server-start -daemon etc/kafka/zookeeper.properties

    sed -i 's/#listeners=PLAINTEXT:\/\/:9092/listeners=PLAINTEXT:\/\/:9092, SSL:\/\/:9091, SASL_SSL:\/\/localhost:9093, SASL_PLAINTEXT:\/\/localhost:9094/g' etc/kafka/server.properties
    echo >> etc/kafka/server.properties
    echo 'auto.create.topics.enable=false' >> etc/kafka/server.properties
    echo 'delete.topic.enable=true' >> etc/kafka/server.properties
    echo 'security.protocol=TLS' >>  etc/kafka/server.properties
    echo 'ssl.enabled.protocols=TLSv1.2,TLSv1.1,TLSv1' >> etc/kafka/server.properties
    echo 'ssl.keystore.type=JKS' >>  etc/kafka/server.properties
    echo 'ssl.keystore.password=abcdefgh'>>  etc/kafka/server.properties
    echo 'ssl.key.password=abcdefgh' >>  etc/kafka/server.properties
    echo 'ssl.keystore.location='${HOME_DIR}'/gpss_src/kafkaload/end2end/ssl_test/cert/kafka-broker/brokerserver.keystore.jks' >> etc/kafka/server.properties
    echo 'ssl.truststore.type=JKS' >>  etc/kafka/server.properties
    echo 'ssl.truststore.location='${HOME_DIR}'/gpss_src/kafkaload/end2end/ssl_test/cert/client.truststore.jks' >> etc/kafka/server.properties
    echo 'ssl.truststore.password=abcdefgh' >>  etc/kafka/server.properties
    echo 'ssl.client.auth=required' >>  etc/kafka/server.properties
    echo "security.inter.broker.protocol=PLAINTEXT" >>  etc/kafka/server.properties
    echo "sasl.mechanism.inter.broker.protocol=GSSAPI" >>  etc/kafka/server.properties
    echo "sasl.enabled.mechanisms=GSSAPI" >>  etc/kafka/server.properties
    echo "sasl.kerberos.service.name=kafka" >>  etc/kafka/server.properties
    export KAFKA_OPTS='-Djava.security.krb5.conf=/etc/krb5.conf -Djava.security.auth.login.config=/etc/kafka/kafka_server_jaas.conf'
    bin/kafka-server-start -daemon etc/kafka/server.properties
    echo >> etc/schema-registry/schema-registry.properties
    echo 'kafkastore.bootstrap.servers=PLAINTEXT://localhost:9092' >> etc/schema-registry/schema-registry.properties
    export KAFKA_OPTS=''
    bin/schema-registry-start -daemon etc/schema-registry/schema-registry.properties
    export PATH=`pwd`/bin:$PATH
}

function setup_gpdb_cluster() {
    export PGPORT=15432

    case "${GPDB_MAJOR_VERSION}" in
      gpdb5)
        time configure
        time install_gpdb
        ;;

      gpdb6)
        time install_and_configure_gpdb
        ;;

      *)
      echo "GPDB_MAJOR_VERSION not set"
      exit 1
      ;;
    esac

    time setup_gpadmin_user

    export WITH_MIRRORS=false
    time make_cluster

    if [[ $TARGET_OS == ubuntu* ]]; then
        cp /etc/ssl/openssl.cnf $GPDB_PREFIX/etc/openssl.cnf
    else
        cp /etc/pki/tls/openssl.cnf $GPDB_PREFIX/etc/openssl.cnf
    fi

    gpdb_src/gpAux/gpdemo/generate_certs.sh
    for dir in $(find gpdb_src/gpAux/gpdemo -name pg_hba.conf)
    do
        cp -r certificate/gpfdists $(dirname $dir)
        chown -R gpadmin:gpadmin $(dirname $dir)/gpfdists
    done

    su gpadmin -c '. $GPDB_PREFIX/greenplum_path.sh; . gpdb_src/gpAux/gpdemo/gpdemo-env.sh; mkdir ~/.postgresql; cd ~/.postgresql; . ${HOME_DIR}/gpss_src/concourse/scripts/set_gpdb_ssl.bash'
}

function set_env() {
    export HOME_DIR=$PWD
    export GOPATH=$HOME_DIR/gopath
    export PATH=$GOPATH/bin:$PATH
    export PATH=$HOME_DIR/confluent-5.0.0/bin:$PATH
    export PKG_CONFIG_PATH=/usr/local/lib/pkgconfig
    export LD_LIBRARY_PATH=/usr/local/lib
    if [[ $TARGET_OS == ubuntu16 ]]; then
        export GPDB_PREFIX=/usr/local/gpdb
    else
        export GPDB_PREFIX=/usr/local/greenplum-db-devel
    fi
    if [ $TARGET_OS == "centos6" ]; then
        export JAVA_HOME=/usr/lib/jvm/jre-1.8.0-openjdk.x86_64
        export PATH=/usr/lib/jvm/jre-1.8.0-openjdk.x86_64/bin:$PATH
    elif [ $TARGET_OS == "centos7" ]; then
        export JAVA_HOME=/usr/lib/jvm/jre-1.8.0-openjdk
        export PATH=/usr/lib/jvm/jre-1.8.0-openjdk/bin:$PATH
    fi
    source $GPDB_PREFIX/greenplum_path.sh
    source $HOME_DIR/gpdb_src/gpAux/gpdemo/gpdemo-env.sh
    export INSTALL_PREFIX=/usr/local/gpfmt
    export PKG_CONFIG_PATH=$INSTALL_PREFIX/lib/pkgconfig:$PKG_CONFIG_PATH
    export PATH=/usr/local/bin:/usr/local/go/bin:$PATH
    export PGPORT=15432
}

function install_components() {
    tar -xzf component_gpss/component_gpss_${GPDB_MAJOR_VERSION}_${TARGET_OS}.tar.gz -C $GPDB_PREFIX
    tar -xzf component_formatter/component_formatter_${GPDB_MAJOR_VERSION}_${TARGET_OS}.tar.gz -C $GPDB_PREFIX
    tar -xzf test_utilities/test_utilities_${GPDB_MAJOR_VERSION}_${TARGET_OS}.tar.gz -C $GPDB_PREFIX/bin

    cp $GPDB_PREFIX/bin/gpsscli $HOME_DIR/gpss_src/
    cp $GPDB_PREFIX/bin/gpss $HOME_DIR/gpss_src/
    cp $GPDB_PREFIX/bin/gpss.test $HOME_DIR/gpss_src/
    cp $GPDB_PREFIX/bin/gpkafka $HOME_DIR/gpss_src/
}

function _main() {
    install_golang
    install_git
    install_dependencies
    install_java8
    setup_kerberos
    setup_gpdb_cluster
    install_components
    install_startup_kafka
    run_test
}

_main "$@"
