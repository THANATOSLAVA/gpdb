#!/bin/bash -l

set -eox pipefail
export HOME_DIR=$PWD
CWDIR=$HOME_DIR/gpdb_src/concourse/scripts/
source "${CWDIR}/common.bash"

function compile_formatter() {
	source /opt/gcc_env.sh

	# Extract dependecy libraries, they must be same as the prefix in pkgconfig
	mkdir -p /home/gpadmin/libprotobuf
	tar -xf $HOME_DIR/bin_protobuf_centos6/bin_protobuf_centos6.tar.gz -C /home/gpadmin/libprotobuf

	mkdir -p /home/gpadmin/avro
	tar -xf $HOME_DIR/bin_avro_centos6/bin_avro_centos6.tar.gz -C /home/gpadmin/avro

	export PKG_CONFIG_PATH=/home/gpadmin/libprotobuf/lib/pkgconfig:/home/gpadmin/avro/lib/pkgconfig

	# compile and install protobuf formatter
	source /usr/local/greenplum-db-devel/greenplum_path.sh
	cd $HOME_DIR/gpss_src/protobuf_fmt
	make
	make install
	# compile and install delimiter formatter
	cd $HOME_DIR/gpss_src/delimiter_fmt
	make
	make install
	# compile and install avro formatter
	cd $HOME_DIR/gpss_src/avro_fmt
	make
	make avro_datagen
	make install
	cp avro_datagen* /usr/local/greenplum-db-devel/bin/
	# compile and install json formatter
	cd $HOME_DIR/gpss_src/json_fmt
	make
	make install
	# compile and install confluent avro formatter
	cd $HOME_DIR/gpss_src/confluent_avro_fmt
	make
	make install
}

function compile_gpss_and_generator() {
	cd $HOME_DIR
	mkdir gopath
	export GOPATH=`pwd`/gopath
	export PATH=$GOPATH/bin:$PATH
	unset LD_LIBRARY_PATH
	go get -u github.com/golang/dep/cmd/dep
	go get github.com/onsi/ginkgo/ginkgo

	SRC_PATH=$GOPATH/src/github.com/greenplum-db
	mkdir -p $SRC_PATH
	ln -s `pwd`/gpss_src $SRC_PATH/gpss
	cd $SRC_PATH/gpss
	dep ensure
	make gpss
	cp gpss /usr/local/greenplum-db-devel/bin/

	cd protobuf_fmt/generator
	go build
	cp generator /usr/local/greenplum-db-devel/bin/
}

function compile_gpss_client() {
	cd $SRC_PATH/gpss/test/regress/client
	go build
	cp client /usr/local/greenplum-db-devel/bin/
}

function pack_gpss_and_formatter {
	cd /usr/local/greenplum-db-devel/
	echo 'cp -r bin lib $GPHOME || exit 1'> install_gpdb_component
	chmod a+x install_gpdb_component
	tar -czf $HOME_DIR/gpss_artifacts/component_gpss.tar.gz \
	    bin/gpss \
		lib/postgresql/gpfmt_protobuf.so \
		lib/postgresql/gpfmt_delimiter.so \
		lib/postgresql/gpfmt_json.so \
		lib/postgresql/gpfmt_avro.so \
		lib/postgresql/gpfmt_confluent_avro.so \
		bin/avro_datagen* \
		install_gpdb_component
}

function _main() {
	install_gpdb
	compile_formatter
	compile_gpss_and_generator
	compile_gpss_client
	pack_gpss_and_formatter
}

_main "$@"
