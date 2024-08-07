#!/bin/bash

set -ex

export endpoints=localhost
export storepass=123456
pushd $GPSS_SRC_PATH/cert/schema-registry/
bash gen_certs.bash
popd

bash $GPSS_SRC_PATH/kafkaload/end2end/ssl_test/gen_grpc_cert.bash $GPSS_SRC_PATH/kafkaload/end2end/ssl_test/cert/grpc

pushd $GPSS_SRC_PATH/cert
bash gen_ssl_cert.bash
# Copy server cert of gpss to kafka.
# In fact, the server of gpss is just a client of kafka. 
cp server.crt $GPSS_SRC_PATH/kafkaload/end2end/ssl_test/cert/client.crt
cp server.key $GPSS_SRC_PATH/kafkaload/end2end/ssl_test/cert/client.key
cp server.csr $GPSS_SRC_PATH/kafkaload/end2end/ssl_test/cert/client.csr
# Copy root ca of gpss to kafka
cp rootCA.pem $GPSS_SRC_PATH/kafkaload/end2end/ssl_test/cert/
popd

pushd $GPSS_SRC_PATH/kafkaload/end2end/ssl_test/cert/kafka-broker
bash gen-ssl-certs.sh ca ca-cert gpss
bash gen-ssl-certs.sh -k server ca-cert broker server
cp gen-ssl-certs.sh ../
popd

pushd $GPSS_SRC_PATH/kafkaload/end2end/ssl_test/cert/
cp client.crt client
bash gen-ssl-certs.sh -k client client dummy gpss_s
mv dummyclient.truststore.jks client.truststore.jks
# kafkaAndGpdb-ca.crt contains two certs inside, root ca of kafka and root ca of gpss.
cat $GPSS_SRC_PATH/kafkaload/end2end/ssl_test/cert/kafka-broker/ca-cert >> kafkaAndGpdb-ca.crt
cat rootCA.pem >> kafkaAndGpdb-ca.crt
popd

function _prepare_kerberos() {
    sudo mkdir -p /etc/kafka
    sudo chown gpadmin /etc/kafka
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

function _start_confluent() {
    cd $CONFLUENT_HOME
    cp etc/kafka/server.properties etc/kafka/server.openldap.properties
    _prepare_kerberos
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
    echo 'ssl.keystore.location='${GPSS_SRC_PATH}'/kafkaload/end2end/ssl_test/cert/kafka-broker/brokerserver.keystore.jks' >> etc/kafka/server.properties
    echo 'ssl.truststore.type=JKS' >>  etc/kafka/server.properties
    echo 'ssl.truststore.location='${GPSS_SRC_PATH}'/kafkaload/end2end/ssl_test/cert/client.truststore.jks' >> etc/kafka/server.properties
    echo 'ssl.truststore.password=abcdefgh' >>  etc/kafka/server.properties
    echo 'ssl.client.auth=required' >>  etc/kafka/server.properties
    echo "security.inter.broker.protocol=PLAINTEXT" >>  etc/kafka/server.properties
    echo "sasl.mechanism.inter.broker.protocol=GSSAPI" >>  etc/kafka/server.properties
    echo "sasl.enabled.mechanisms=GSSAPI" >>  etc/kafka/server.properties
    echo "sasl.kerberos.service.name=kafka" >>  etc/kafka/server.properties
    export KAFKA_OPTS='-Djava.security.krb5.conf=/etc/krb5.conf -Djava.security.auth.login.config=/etc/kafka/kafka_server_jaas.conf'

    # Connect kafka HTTP using username and password
    echo "gpadmin:changeme,admin,developer,user,sr-user" >> /tmp/schema-registry-password-file
    echo "longpasswd:changeme1234567890abcdefghijklmn,admin,developer,user,sr-user" >> /tmp/schema-registry-password-file
    echo "shadowOrNot:shadowOrNot,admin,developer,user,sr-user" >> /tmp/schema-registry-password-file

    echo "SchemaRegistry-Props {
    org.eclipse.jetty.jaas.spi.PropertyFileLoginModule required
    file=\"/tmp/schema-registry-password-file\"
    debug="false";
    };" >> /tmp/schema-registry-jaas-config.conf

    export SCHEMA_REGISTRY_OPTS=-Djava.security.auth.login.config=/tmp/schema-registry-jaas-config.conf

    # uncomment the following 3 lines if you need to address kafka broker problems
    # sed -i "s@log4j.logger.kafka.request.logger=WARN, requestAppender@log4j.logger.kafka.request.logger=TRACE, requestAppender@g" etc/kafka/log4j.properties
    # sed -i "s@log4j.logger.kafka=INFO@log4j.logger.kafka=TRACE@g" etc/kafka/log4j.properties
    # sed -i "s@log4j.logger.org.apache.kafka=INFO@log4j.logger.org.apache.kafka=TRACE@g" etc/kafka/log4j.properties
    bin/kafka-server-start -daemon etc/kafka/server.properties

    # wait kafka start success
    while ! bin/kafka-broker-api-versions  --bootstrap-server 127.0.0.1:9092 ; do
    		echo "kafka server is not ready."
    		sleep 1
    done

    export KAFKA_OPTS=''

    # Start registry service
    sed "s@GPSS_SRC_PATH@${GPSS_SRC_PATH}@g" ${GPSS_SRC_PATH}/docker/cfg/schema-registry-https.properties > /tmp/schema-registry-https.properties
    sed "s@GPSS_SRC_PATH@${GPSS_SRC_PATH}@g" ${GPSS_SRC_PATH}/docker/cfg/schema-registry-https-client-auth.properties > /tmp/schema-registry-https-client-auth.properties

    sleep 8
    # on 8081
    bin/schema-registry-start -daemon ${GPSS_SRC_PATH}/docker/cfg/schema-registry-http.properties
    # Sleep is necessary. Otherwise the registry fails to start
    sleep 16
    # on 8082
    bin/schema-registry-start -daemon /tmp/schema-registry-https.properties
    sleep 8
    # on 8083
    bin/schema-registry-start -daemon /tmp/schema-registry-https-client-auth.properties
}

tmp=$(jps | grep SchemaRegistryMain || true)
if [ "${tmp}" != "" ]; then
    echo "Confluent has been started before."
    exit 0
fi

sudo chown -R gpadmin ${CONFLUENT_HOME}
pushd ${CONFLUENT_HOME}
if [ -f /var/kerberos/krb5kdc/zookeeper.keytab ]; then
    _start_confluent
else
    confluent start kafka
    confluent start schema-registry
fi
popd
