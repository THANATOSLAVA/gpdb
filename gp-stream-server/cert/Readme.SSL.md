There are 2 directories in the project for SSL keys and Cert

- $GPSS_SRC_PATH/cert
- $GPSS_SRC_PATH/kafkaload/end2end/ssl_test/cert

```
[gpadmin@localhost cert]$ pwd
/home/gpadmin/workspace/gp-stream-server/cert
[gpadmin@localhost cert]$ ls -l
total 64
-rw-r--r--. 1 gpadmin gpadmin 1086 Feb 21  2022 ca.crt
-rw-r--r--. 1 gpadmin gpadmin 1679 Feb 21  2022 ca.key
-rw-r--r--. 1 gpadmin gpadmin   17 Feb 21  2022 ca.srl
-rw-r--r--. 1 gpadmin gpadmin  969 Feb 21  2022 client.crt
-rw-r--r--. 1 gpadmin gpadmin  887 Feb 21  2022 client.csr
-rw-r--r--. 1 gpadmin gpadmin 1679 Feb 21  2022 client.key
drwxr-xr-x. 2 gpadmin gpadmin 4096 Mar 17  2022 incorrect_c
drwxr-xr-x. 2 gpadmin gpadmin 4096 Mar 17  2022 incorrect_s
-rw-r--r--. 1 gpadmin gpadmin 1675 Feb 21  2022 rootCA.key
-rw-r--r--. 1 gpadmin gpadmin 1086 Feb 21  2022 rootCA.pem
-rw-r--r--. 1 gpadmin gpadmin   17 Feb 21  2022 rootCA.srl
drwxr-xr-x. 2 gpadmin gpadmin 4096 Jan  9 13:25 schema-registry
drwxr-xr-x. 2 gpadmin gpadmin 4096 Mar 17  2022 selfSigned
-rw-r--r--. 1 gpadmin gpadmin  969 Feb 21  2022 server.crt
-rw-r--r--. 1 gpadmin gpadmin  887 Feb 21  2022 server.csr
-rw-r--r--. 1 gpadmin gpadmin 1679 Feb 21  2022 server.key

[gpadmin@localhost cert]$ pwd
/home/gpadmin/workspace/gp-stream-server/kafkaload/end2end/ssl_test/cert
[gpadmin@localhost cert]$ ls -l
total 40
-rw-rw-r--. 1 gpadmin gpadmin  969 Jan 10 19:04 client.crt
-rw-rw-r--. 1 gpadmin gpadmin  887 Jan 10 19:04 client.csr
-rw-rw-r--. 1 gpadmin gpadmin 1679 Jan 10 19:04 client.key
-rw-rw-r--. 1 gpadmin gpadmin  824 Jan 10 19:04 client.truststore.jks
-rw-rw-r--. 1 gpadmin gpadmin 1086 Jan 10 19:04 gpss-ca.crt
-rw-rw-r--. 1 gpadmin gpadmin 1679 Jan 10 18:21 gpss-ca.key
-rw-rw-r--. 1 gpadmin gpadmin   17 Jan 11 11:23 gpss-ca.srl
drwxrwxr-x. 2 gpadmin gpadmin 4096 Jan 10 18:21 grpc
-rw-rw-r--. 1 gpadmin gpadmin 2420 Jan 10 18:21 kafkaAndGpdb-ca.crt
drwxrwxr-x. 2 gpadmin gpadmin 4096 Jan 11 12:28 kafka-broker
```

We remove all the key and cert files and generate them automatically by scripts.
Under folder $GPSS_SRC_PATH/cert, there are 5 scripts to generate the cert:
```
// generate correct key and cert
bash $GPSS_SRC_PATH/cert/gen_ssl_cert.bash
// generate multiCA key and cert
bash $GPSS_SRC_PATH/cmd/e2e/dataapi/gen_multiCA_certs.bash $GPSS_SRC_PATH/cert/multiCA/
// generate selfSigned key and cert
bash $GPSS_SRC_PATH/cmd/e2e/dataapi/gen_selfSigned_certs.bash $GPSS_SRC_PATH/cert/selfSigned/
// generate incorrect key and cert
bash $GPSS_SRC_PATH/cmd/e2e/dataapi/gen_incorrect_certs.bash $GPSS_SRC_PATH/cert
// generate schema-registry key and cert
bash $GPSS_SRC_PATH/cert/schema-registry/gen_certs.bash
```

$GPSS_SRC_PATH/kafkaload/end2end/ssl_test/cert/client* is the same as $GPSS_SRC_PATH/cert/server* 。
because the server of gpss is just the client of kafka.

Under folder $GPSS_SRC_PATH/kafkaload/end2end/ssl_test/cert, there are 2 scripts to generate the cert, gen_ssl_certs.sh is applied three times, for ca, server, client, respectively:
```
bash $GPSS_SRC_PATH/kafkaload/end2end/ssl_test/gen_grpc_cert.bash $GPSS_SRC_PATH/kafkaload/end2end/ssl_test/cert/grpc
bash $GPSS_SRC_PATH/kafkaload/end2end/ssl_test/cert/kafka-broker/gen-ssl-certs.sh ca ca-cert gpss
bash $GPSS_SRC_PATH/kafkaload/end2end/ssl_test/cert/kafka-broker/gen-ssl-certs.sh -k server ca-cert broker server
bash $GPSS_SRC_PATH/kafkaload/end2end/ssl_test/cert/kafka-broker/gen-ssl-certs.sh -k client client x gpss_s
```

There is also a kafkaAndGpdb-ca.crt with two certs inside,
- $GPSS_SRC_PATH/kafkaload/end2end/ssl_test/cert/kafka-broker/ca-cert
- $GPSS_SRC_PATH/cert/rootCA.pem

The help of gen-ssl-certs.sh can be found in https://github.com/confluentinc/librdkafka/wiki/Using-SSL-with-librdkafka 