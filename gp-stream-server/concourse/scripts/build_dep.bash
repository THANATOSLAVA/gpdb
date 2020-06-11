#!/bin/bash

set -eox pipefail

INSTALL_PREFIX=/usr/local/gpfmt
PARALLEL_OPTION=-j8
HOME_DIR=`pwd`
RENAME_PREFIX=gpfmt

source $HOME_DIR/gpss_src/concourse/scripts/common.bash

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

#The bin_gpss_dependencie should be built at the same revision of 3rdparties sub dir.
function check_3rdparties_sha1(){
    pushd $HOME_DIR/gpss_src
    sha1_abbr=$(git log -n 1 --format="%h" -- 3rdparties)
    if [ "${sha1_abbr}" != ${GPSS_3RDPARTIES_SHA1} ]
    then
        echo "The 3rdparties source version is '${sha1_abbr}', which is different from expected '${GPSS_3RDPARTIES_SHA1}'."
        exit -1
    fi
    popd
}

function build_3rdparties(){
    cd $HOME_DIR/gpss_src
    mkdir -p build_dep
    cd build_dep
    if [[ ${GPDB_MAJOR_VERSION} = gpdb5 ]]; then
        CC=gcc CXX=g++ cmake ../3rdparties -DGPSS_DEP_BASE_DIR=${INSTALL_PREFIX} -DUSE_GPDB_SSL=on -DPG_LIB_DIR="${GPDB_PREFIX}/lib" -DGP_MAJOR_VERSION=5
    else
        CC=gcc CXX=g++ cmake ../3rdparties -DGPSS_DEP_BASE_DIR=${INSTALL_PREFIX} -DUSE_GPDB_SSL=on -DPG_LIB_DIR="${GPDB_PREFIX}/lib" -DGP_MAJOR_VERSION=6
    fi
    # Build all static libs
    cmake --build . -j
    # Build librdkafka.so
    cmake --build . --target librdkafka -j
    # Check linking
    cmake --build . --target link_check_3rdparties
}

function make_package() {
    cd $INSTALL_PREFIX

    # FIXME: centos6 doesn't supply pc file for libsasl2, which causes failures
    # of cgo build. A better way would be to create a system wide libsasl2.pc.
    # We will handle it in that way for our own centos6 docker.
    if [[ ${TARGET_OS} == centos6 ]]; then
        cat <<EOT > $INSTALL_PREFIX/lib/pkgconfig/rdkafka.pc
prefix=$INSTALL_PREFIX

Name: librdkafka
Description: The Apache Kafka C/C++ library
Version: 0.11.6
Cflags: -I$INSTALL_PREFIX/include
Libs: -L$INSTALL_PREFIX/lib -lrdkafka -lrt
Libs.private: -lsasl2 -lssl -lcrypto -lm -lcrypto -lz -ldl -lpthread -lrt
EOT
    fi

    # remove unnecessary files
    # protoc library is not needed
    rm -f bin/protoc
    rm -f lib/libprotoc*

    PKGNAME=bin_gpss_dependencies_$TARGET_OS
    tar -czf $HOME_DIR/bin_gpss_dependencies/${PKGNAME}.tar.gz *
}

check_3rdparties_sha1
# Needed to build librdkafka
if [[ ${TARGET_OS} == ubuntu* ]]; then
    apt-get install -y libsasl2-dev
fi
# We need openssl from gpdb5 on cent to build librdkafka
if  [[ ${TARGET_OS} == *"centos"* ]] && [[ ${GPDB_MAJOR_VERSION} = gpdb5 ]]; then
    install_gpdb
fi
install_cmake
install_lzma
install_kerberos
build_3rdparties
make_package
