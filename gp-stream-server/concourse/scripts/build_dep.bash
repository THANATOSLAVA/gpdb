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
    make -j8 $PARALLEL_OPTION install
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
    make -j8 $PARALLEL_OPTION

    # jansson's json functions may conflict with postgres internal functions,
    # add prefix to conflicting functions here.
    # when building avro, define a macro at preprocess step to rename the
    # functions in source.

    objcopy --redefine-sym json_object=${RENAME_PREFIX}_json_object lib/libjansson.a
    make -j8 install
}

function build_lzma() {
    cd $HOME_DIR
    tar -xf lzma_src/xz-5.2.4.tar.gz
    cd xz-5.2.4
    ./configure --prefix=$INSTALL_PREFIX --with-pic --enable-shared=no
    make -j8 $PARALLEL_OPTION install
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
    make -j8 $PARALLEL_OPTION install
}

function build_protobuf() {
    if [ ${TARGET_OS} == ubuntu18 ]; then
        apt-get install -y curl
    fi
    cd $HOME_DIR/protobuf_src
    ./autogen.sh
    ./configure --prefix=$INSTALL_PREFIX --with-pic --enable-shared=no --without-protoc
    make -j8 $PARALLEL_OPTION install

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
           ubuntu*)
               ldd $INSTALL_PREFIX/lib/librdkafka.so | grep libssl.so.1.0.0 | grep -v "not found"
               ;;
       esac
       ;;
      *)
      echo "GPDB_MAJOR_VERSION not set"
      exit 1
      ;;
    esac

    # should not link libzstd
    ! ldd $INSTALL_PREFIX/lib/librdkafka.so | grep libzstd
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
                    # Make sure libzstd will not be linked
                    find /usr/ -name libzstd* | xargs -n 1 rm -rf
                fi
                if [ -d $HOME_DIR/gpAux_ext/ext/${SUBDIR}/lib ]; then
                LDFLAGS=-L$HOME_DIR/gpAux_ext/ext/${SUBDIR}/lib \
                ./configure --prefix=$INSTALL_PREFIX
                else
                echo "$HOME_DIR/gpAux_ext/ext/${SUBDIR}/lib not found"
                exit 1
                fi
                ;;
            ubuntu16)
                apt-get install -y libsasl2-dev
                ./configure --prefix=$INSTALL_PREFIX
                ;;
        esac
        ;;

      gpdb6)
        if [[ ${TARGET_OS} == ubuntu* ]]; then
            apt-get install -y libsasl2-dev
        fi
        # rdkafka has no option to disable zstd in v1.1.0
        # so we have to remove the lib for compatibility
        find /usr/ -name libzstd* | xargs -n 1 rm -rf
        ./configure --prefix=$INSTALL_PREFIX
        ;;
      *)
      echo "GPDB_MAJOR_VERSION not set"
      exit 1
      ;;
    esac
    make -j8 $PARALLEL_OPTION
    make -j8 install
    check_rdkafka
}

function build_libserdes() {
    cd $HOME_DIR/libserdes_src
    PKG_CONFIG_PATH=$INSTALL_PREFIX/lib/pkgconfig: \
      CPPFLAGS=-Djson_object=${RENAME_PREFIX}_json_object \
      ./configure --prefix=$INSTALL_PREFIX
    make -j8 $PARALLEL_OPTION
    make -j8 install
}

function install_kerberos_from_src(){
    pushd $HOME_DIR
    local version="1.14"
    local build_directory
    build_directory="kerberos_src"
    mkdir "$build_directory"
    pushd "$build_directory"
    wget "http://web.mit.edu/kerberos/dist/krb5/${version}/krb5-${version}.tar.gz"
    tar -xzf "krb5-${version}.tar.gz"
    pushd "krb5-${version}/src"
    ./configure --prefix=$INSTALL_PREFIX
    make -j8 $PARALLEL_OPTION
    make -j8 install
    popd
    popd
    rm -rf "${build_directory}"
    popd
}

function install_kerberos(){
    case "${TARGET_OS}" in
        centos*)
            # on centos6 gssapi.h is too old to build gpss.
            # The casue is described in vendor/github.com/apcera/gssapi/name.go
            if [ ${TARGET_OS} == centos6 ]; then
                install_kerberos_from_src
            fi
            ;;
    esac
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
build_libserdes
install_kerberos
build_rdkafka
make_package
