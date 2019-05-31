#!/bin/bash

set -eox pipefail

INSTALL_PREFIX=/usr/local/gpfmt
PARALLEL_OPTION=-j8
HOME_DIR=`pwd`
RENAME_PREFIX=gpfmt

source $HOME_DIR/gpss_src/concourse/scripts/common.bash

function setup_cmake() {
    cd $HOME_DIR
    tar -xf cmake_binary/cmake-3.12.0-Linux-x86_64.tar.gz
    export PATH=$HOME_DIR/cmake-3.12.0-Linux-x86_64/bin:$PATH
}

function build_snappy() {
    cd $HOME_DIR/snappy_src
    echo 'set_property(TARGET snappy PROPERTY POSITION_INDEPENDENT_CODE ON)' >> CMakeLists.txt
    mkdir -p build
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
    mkdir -p build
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
    sed -i -e "s/JANSSON_INCLUDE_DIR/JANSSON_INCLUDE_DIRS/g" CMakeLists.txt
    sed -i '/endif (JANSSON_FOUND)/a set(CODEC_PKG "${CODEC_PKG} jansson")' CMakeLists.txt
    mkdir -p build
    cd build
    PKG_CONFIG_PATH=$INSTALL_PREFIX/lib/pkgconfig CC=gcc \
      cmake .. -DCMAKE_INSTALL_PREFIX=$INSTALL_PREFIX -DSNAPPY_ROOT_DIR=$INSTALL_PREFIX
    make $PARALLEL_OPTION install
}

function build_protobuf() {
    if [ ${TARGET_OS} == ubuntu18 ]; then
        apt-get install -y curl
    fi
    cd $HOME_DIR/protobuf_src
    ./autogen.sh
    ./configure --prefix=$INSTALL_PREFIX --with-pic --enable-shared=no --without-protoc
    make $PARALLEL_OPTION install

    # protoc library is not needed
    rm -f $INSTALL_PREFIX/lib/libprotoc*
}

function check_rdkafka() {
    case "${GPDB_MAJOR_VERSION}" in
      gpdb5)
        case "${TARGET_OS}" in
            centos*)
                if [ ${TARGET_OS} == centos6 ]; then
                    SUBDIR=rhel6_x86_64
                elif  [ ${TARGET_OS} == centos7 ]; then
                    SUBDIR=rhel7_x86_64
                fi
                LD_LIBRARY_PATH=$HOME_DIR/gpAux_ext/ext/${SUBDIR}/lib \
                ldd $INSTALL_PREFIX/lib/librdkafka.so | grep libssl.so.1.0.0 | grep -v "not found"
                ;;
            ubuntu16)
                ldd $INSTALL_PREFIX/lib/librdkafka.so | grep libssl.so.1.0.0 | grep -v "not found"
                ;;
        esac
        ;;

      gpdb6)
        case "${TARGET_OS}" in
            centos*)
               ldd $INSTALL_PREFIX/lib/librdkafka.so | grep libssl.so.10 | grep -v "not found"
               ;;
           ubuntu16)
               ldd $INSTALL_PREFIX/lib/librdkafka.so | grep libssl.so.1.0.0 | grep -v "not found"
               ;;
           ubuntu18)
               ldd $INSTALL_PREFIX/lib/librdkafka.so | grep libssl.so.1.1 | grep -v "not found"
               ;;
       esac
       ;;
      *)
      echo "GPDB_MAJOR_VERSION not set"
      exit 1
      ;;
    esac
}

function build_rdkafka() {
    cd $HOME_DIR/rdkafka_src
    # disable sasl(kerberos) here, krb version used by kafka is different to sync_tools.
    case "${GPDB_MAJOR_VERSION}" in
      gpdb5)
        case "${TARGET_OS}" in
            centos*)
                if [ ${TARGET_OS} == centos6 ]; then
                    SUBDIR=rhel6_x86_64
                elif  [ ${TARGET_OS} == centos7 ]; then
                    SUBDIR=rhel7_x86_64
                fi
                if [ -d $HOME_DIR/gpAux_ext/ext/${SUBDIR}/lib ]; then
                LDFLAGS=-L$HOME_DIR/gpAux_ext/ext/${SUBDIR}/lib \
                ./configure --prefix=$INSTALL_PREFIX --disable-sasl
                else
                echo "$HOME_DIR/gpAux_ext/ext/${SUBDIR}/lib not found"
                exit 1
                fi
                ;;
            ubuntu16)
                ./configure --prefix=$INSTALL_PREFIX --disable-sasl
                ;;
        esac
        ;;

      gpdb6)
        ./configure --prefix=$INSTALL_PREFIX --disable-sasl
        ;;
      *)
      echo "GPDB_MAJOR_VERSION not set"
      exit 1
      ;;
    esac
    make $PARALLEL_OPTION
    make install
    check_rdkafka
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
    PKGNAME=bin_gpss_dependencies_$TARGET_OS
    tar -czf $HOME_DIR/bin_gpss_dependencies/${PKGNAME}.tar.gz *
}

setup_cmake
build_snappy
build_jansson
install_lzma
build_avro
build_protobuf
build_rdkafka
build_libserdes
make_package
