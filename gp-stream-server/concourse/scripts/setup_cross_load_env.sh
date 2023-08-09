#!/bin/bash
set -eox pipefail

export TARGET_OS=$1
export SERVER_ROLE=$2
shift 2
export UNIQUE_ORDERED_TAGS=$@
cd /tmp/build

source $(dirname "${BASH_SOURCE[0]}")/common_functions.bash
export HOME_DIR=/tmp/build

install_gpdb() {
    yum -y install ${HOME_DIR}/gpdb_installer/*.rpm
    chown -R gpadmin:gpadmin $(readlink -f /usr/local/greenplum-db)
    echo 'source /usr/local/greenplum-db/greenplum_path.sh' >> /home/gpadmin/.bashrc
    echo "export MASTER_DATA_DIRECTORY=/home/gpadmin/data/coordinator/gpseg-1/" >> /home/gpadmin/.bashrc
    echo "export COORDINATOR_DATA_DIRECTORY=/home/gpadmin/data/coordinator/gpseg-1/" >> /home/gpadmin/.bashrc
    echo "export PGUSER=gpadmin" >> /home/gpadmin/.bashrc
    echo "export PGHOST=127.0.0.1" >> /home/gpadmin/.bashrc
    echo "export PGPORT=15432" >> /home/gpadmin/.bashrc
    export COORDINATOR_DATA_DIRECTORY=/home/gpadmin/data/coordinator/gpseg-1/
    export PGUSER=gpadmin
    export PGHOST=127.0.0.1
    export PGPORT=15432

    su gpadmin -c ${HOME_DIR}/gpss_src/concourse/scripts/setup_gpdb_cluster.bash

    echo "host all gpadmin 172.16.0.0/24 trust" >> ${COORDINATOR_DATA_DIRECTORY}/pg_hba.conf
    su gpadmin -c "source ~/.bashrc; gpstop -u"
    #generate install_formatter.sh for gpdb host
    cat > install_formatter.sh <<EOF
#!/bin/bash
cd /tmp/build/gpss-\$1 && ./install_gpdb_component
EOF
    chmod +x /tmp/build/install_formatter.sh
    chown -R gpadmin:gpadmin /tmp/build/install_formatter.sh
}

function init_environment() {
    case "$TARGET_OS" in
        centos*)
            yum -y install openssh-server openssh-clients perl perl-Env perl-Data-Dumper make net-tools iproute less which
            export GPDB_PREFIX=/usr/local/greenplum-db
            export TEST_OS=centos
            ;;
        ubuntu*)
            apt update
            apt install -y openssh-server openssh-client perl make
            export TEST_OS=ubuntu
            export GPDB_PREFIX=/usr/local/gpdb
            ;;
        *) echo "Unknown OS: $TEST_OS"; exit 1 ;;
    esac
    setup_gpadmin_user
    setup_sshd
    workaround_before_concourse_stops_stripping_suid_bits
}


function install_startup_kafka() {
    tar xf $HOME_DIR/bin_confluent/confluent-oss-5.0.0-2.11.tar.gz
    cd confluent-5.0.0
    bin/zookeeper-server-start -daemon etc/kafka/zookeeper.properties

    echo >> etc/kafka/server.properties
    echo 'auto.create.topics.enable=false' >> etc/kafka/server.properties
    echo 'delete.topic.enable=true' >> etc/kafka/server.properties
    echo "listeners=PLAINTEXT://$(hostname):9092" >> etc/kafka/server.properties

    bin/kafka-server-start -daemon etc/kafka/server.properties

    sleep 1
    bin/schema-registry-start -daemon etc/schema-registry/schema-registry.properties
    export PATH=`pwd`/bin:$PATH
}

function install_gpss() {
    cd /tmp/build
    for TAG in $UNIQUE_ORDERED_TAGS
    do
      mkdir gpss-$TAG
      tar xf bin_gpss_$TAG/gpss-$TAG.tar.gz -C gpss-$TAG
    done
    chown -R gpadmin:gpadmin /tmp/build
}

function prepare_gpss_running_env() {
    yum -y install ${HOME_DIR}/gpdb_installer/*.rpm
    chown -R gpadmin:gpadmin $(readlink -f /usr/local/greenplum-db)
    #prepare gpss runtime dependency, actually it is librdkafka's runtime dependency
    cat > start_gpss.sh <<EOF
#!/bin/bash
/tmp/build/gpss-\$1/bin/gpss > gpss.log 2>&1 &
EOF
    chmod +x /tmp/build/start_gpss.sh
    chown -R gpadmin:gpadmin /tmp/build/start_gpss.sh
    echo 'source /usr/local/greenplum-db/greenplum_path.sh' >> /home/gpadmin/.bashrc
}

function prepare_test_env() {
    tar xf $HOME_DIR/bin_confluent/confluent-oss-5.0.0-2.11.tar.gz
    mkdir -p /usr/local/gpfmt
    tar xf gpss_dependency/bin_gpss_dependencies_gpdb5_centos7.tar.gz -C /usr/local/gpfmt

    yum install -y centos-release-scl-rh centos-release-scl
    yum install -y devtoolset-6-gcc  devtoolset-6-gcc-c++
    source /opt/rh/devtoolset-6/enable

    yum install -y krb5-devel
    rpm -ivh gpdb_installer/greenplum-db-5.23.0-rhel7-x86_64.rpm
    cd /tmp/build
    mkdir gopath
    export GOPATH=`pwd`/gopath
    export PATH=$GOPATH/bin:$PATH
    export GO111MODULE=on
    export GOPROXY=https://proxy.golang.org/
    go install github.com/onsi/ginkgo/ginkgo@latest
    go install github.com/golang/mock/gomock@latest
    go install github.com/golang/mock/mockgen@latest

    SRC_PATH=$GOPATH/src/github.com/pivotal
    mkdir -p $SRC_PATH
    cp -r `pwd`/gpss_src $SRC_PATH/gp-stream-server
    cd $SRC_PATH/gp-stream-server
    #LD_LIBRARY_PATH= go mod vendor

    echo 'source /usr/local/greenplum-db/greenplum_path.sh' >> /home/gpadmin/.bashrc
    echo 'source /opt/rh/devtoolset-6/enable' >> /home/gpadmin/.bashrc

    chown -R gpadmin:gpadmin /tmp/build/gopath
}

function _main() {

    # Skip ubuntu for now
    [[ ${TARGET_OS} =~ ubuntu.* ]] && exit 0

    init_environment
    case "${SERVER_ROLE}" in
        etl)
            install_gpss
            #librdkafka depend on gpdb library
            prepare_gpss_running_env
            ;;
        gpdb)
            install_gpdb
            install_gpss
            ;;
        kafka)
            install_java8
            install_startup_kafka
            ;;
        control)
            install_golang
            install_java8
            prepare_test_env
            ;;
        *) echo "Unknown OS: ${SERVER_ROLE}"; exit 1 ;;
    esac
}


_main
