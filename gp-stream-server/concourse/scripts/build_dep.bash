#!/bin/bash

set -e
INSTALL_PREFIX=/usr/local/gpfmt
PARALLEL_OPTION=-j8
HOME_DIR=`pwd`
RENAME_PREFIX=gpfmt
source /opt/gcc_env.sh

function setup_cmake() {
    cd $HOME_DIR
    tar -xf cmake_binary/cmake-3.12.0-Linux-x86_64.tar.gz
    export PATH=$HOME_DIR/cmake-3.12.0-Linux-x86_64/bin:$PATH
}

function build_snappy() {
    cd $HOME_DIR/snappy_src
    echo 'set_property(TARGET snappy PROPERTY POSITION_INDEPENDENT_CODE ON)' >> CMakeLists.txt
    mkdir build
    cd build
    CC=gcc cmake .. -DCMAKE_INSTALL_PREFIX=$INSTALL_PREFIX
    make $PARALLEL_OPTION install
    mkdir -p $INSTALL_PREFIX/lib/pkgconfig
    sed -e "s/INSTALL_PREFIX/${INSTALL_PREFIX//\//\\/}/g" \
      $HOME_DIR/gpss_src/concourse/libsnappy.pc > \
      $INSTALL_PREFIX/lib/pkgconfig/libsnappy.pc

}

function build_jansson() {
    cd $HOME_DIR/jansson_src
    mkdir build
    cd build
    CC=gcc cmake .. -DCMAKE_INSTALL_PREFIX=$INSTALL_PREFIX -DJANSSON_BUILD_DOCS=OFF -DJANSSON_WITHOUT_TESTS=ON
    make $PARALLEL_OPTION

    # jansson's json functions may conflict with postgres internal functions,
    # add prefix to conflicting functions here.
    # when building avro, define a macro at preprocess step to rename the
    # functions in source.

    objcopy --redefine-sym json_object=${RENAME_PREFIX}_json_object lib/libjansson.a
    make install
}

function build_lzma() {
    cd $HOME_DIR
    tar -xf lzma_src/xz-5.2.4.tar.gz
    cd xz-5.2.4
    ./configure --prefix=$INSTALL_PREFIX --with-pic --enable-shared=no
    make $PARALLEL_OPTION install
}

function build_avro() {
    cd $HOME_DIR/avro_src/lang/c/

    # define macro to rename the conflict function
    echo "add_compile_definitions(json_object=${RENAME_PREFIX}_json_object)" >> src/CMakeLists.txt
    mkdir build
    cd build
    PKG_CONFIG_PATH=$INSTALL_PREFIX/lib/pkgconfig CC=gcc \
      cmake .. -DCMAKE_INSTALL_PREFIX=$INSTALL_PREFIX
    make $PARALLEL_OPTION install
    sed -i -e "s/liblzma/jansson liblzma/g" $INSTALL_PREFIX/lib/pkgconfig/avro-c.pc
}

function build_protobuf() {
    cd $HOME_DIR/protobuf_src
    ./autogen.sh
    ./configure --prefix=$INSTALL_PREFIX --with-pic --enable-shared=no --without-protoc
    make $PARALLEL_OPTION install

    # protoc library is not needed
    rm -f $INSTALL_PREFIX/lib/libprotoc*
}

function build_rdkafka() {
    cd $HOME_DIR/rdkafka_src
    # disable sasl(kerberos) here, krb version used by kafka is different to sync_tools.
    LDFLAGS=-L$HOME_DIR/gpAux_ext/ext/rhel6_x86_64/lib \
    ./configure --prefix=$INSTALL_PREFIX --disable-sasl
    make $PARALLEL_OPTION
    make install
}

function build_libserdes() {
    cd $HOME_DIR/libserdes_src
    PKG_CONFIG_PATH=$INSTALL_PREFIX/lib/pkgconfig: \
      CPPFLAGS=-Djson_object=${RENAME_PREFIX}_json_object \
      ./configure --prefix=$INSTALL_PREFIX
    make $PARALLEL_OPTION
    make install
}

function make_package() {
    cd $INSTALL_PREFIX
    cp $HOME_DIR/gpAux_ext/ext/rhel6_x86_64/lib/libssl.so* $INSTALL_PREFIX/lib
    cp $HOME_DIR/gpAux_ext/ext/rhel6_x86_64/lib/libcrypto.so* $INSTALL_PREFIX/lib
    tar -czf $HOME_DIR/bin_gpss_dependencies_centos6/bin_gpss_dependencies_centos6.tar.gz *
}

setup_cmake
build_snappy
build_jansson
build_lzma
build_avro
build_protobuf
build_rdkafka
build_libserdes
make_package