#!/bin/bash

set -ex

source ${GPSS_SRC_PATH}/docker/docker_bin/common.sh
OS=$(platform)

export endpoints=localhost

function start_confluent() {

    pushd $GPSS_SRC_PATH/build
    cmake --build . --target kafka-ldap-authenticator
    popd

    cd $CONFLUENT_HOME
    sed -i 's/#listeners=PLAINTEXT:\/\/:9092/listeners=PLAINTEXT:\/\/:9192,SASL_PLAINTEXT:\/\/localhost:9194/g' etc/kafka/server.openldap.properties
    echo >> etc/kafka/server.openldap.properties
    echo 'auto.create.topics.enable=false' >> etc/kafka/server.openldap.properties
    echo 'delete.topic.enable=true' >> etc/kafka/server.openldap.properties

    sed -i 's/log.dirs=\/tmp\/kafka-logs/log.dirs=\/tmp\/kafka-logs.openldap/g' etc/kafka/server.openldap.properties
    sed -i 's/zookeeper.connect=localhost:2181/zookeeper.connect=localhost:2181\/openldap/g' etc/kafka/server.openldap.properties
    sed -i 's/broker.id=0/broker.id=1/g' etc/kafka/server.openldap.properties

    echo "log.dir=/tmp/kafka-logs.openldap" >>  etc/kafka/server.openldap.properties
    echo "security.inter.broker.protocol=SASL_PLAINTEXT" >>  etc/kafka/server.openldap.properties
    echo "sasl.mechanism.inter.broker.protocol=PLAIN" >>  etc/kafka/server.openldap.properties
    echo "sasl.enabled.mechanisms=PLAIN" >>  etc/kafka/server.openldap.properties
    echo "sasl.kerberos.service.name=kafka" >>  etc/kafka/server.openldap.properties

    echo "listener.name.sasl_plaintext.sasl.enabled.mechanisms=PLAIN" >>  etc/kafka/server.openldap.properties
    echo "listener.name.sasl_plaintext.plain.sasl.jaas.config=org.apache.kafka.common.security.plain.PlainLoginModule required username=\"df\" password=\"123456\" user_df=\"123456\";" >>  etc/kafka/server.openldap.properties
    echo "listener.name.sasl_plaintext.plain.sasl.server.callback.handler.class=no.shhsoft.kafka.auth.LdapAuthenticateCallbackHandler" >>  etc/kafka/server.openldap.properties

    # LdapAuthenticateCallbackHandler will use these environment variables
    export KAFKA_AUTHN_LDAP_HOST="127.0.0.1"
    export KAFKA_AUTHN_LDAP_PORT="389"
    export KAFKA_AUTHN_LDAP_BASE_DN="dc=greenplum,dc=com"
    export KAFKA_AUTHN_LDAP_USERNAME_TO_DN_FORMAT="uid=%s,ou=people,dc=greenplum,dc=com"

    # Copy the jar to the confluent directory
    cp ${GPSS_SRC_PATH}/3rdparties/simplest-possible-kafka-sasl-plaintext-ldap-authenticator/target/*.jar ${CONFLUENT_HOME}/share/java/kafka

    bin/kafka-server-start -daemon etc/kafka/server.openldap.properties
}

main() {
	case ${OS} in
	oel7|oel8|Rocky8|CentOS7|CentOS6)
        start_confluent
		echo "deploy kafka server with ldap successfully"
		;;
	*)
		echo "The system does not support openldap. Skip"
		;;
	esac
}

main
