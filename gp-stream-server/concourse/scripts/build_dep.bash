#!/bin/bash

set -eox pipefail

INSTALL_PREFIX=/usr/local/gpfmt
PARALLEL_OPTION=-j8
HOME_DIR=`pwd`
RENAME_PREFIX=gpfmt

source $HOME_DIR/gpss_src/concourse/scripts/common.bash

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
                LD_LIBRARY_PATH=${GPDB_PREFIX}/lib \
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
    cd $HOME_DIR/gpss_src/3rdparties/librdkafka
    # disable sasl(kerberos) here, krb version used by kafka is different to sync_tools.
    case "${GPDB_MAJOR_VERSION}" in
      gpdb5)
        case "${TARGET_OS}" in
            centos*)
                if  [ ${TARGET_OS} == centos7 ]; then
                    # Make sure libzstd will not be linked
                    find /usr/ -name libzstd* | xargs -n 1 rm -rf
                fi
                if [ -d ${GPDB_PREFIX}/lib ]; then
                LDFLAGS=-L$GPDB_PREFIX/lib \
                ./configure --prefix=$INSTALL_PREFIX
                else
                echo "$GPDB_PREFIX/lib not found"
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
    CC=gcc CXX=g++ cmake ../3rdparties -DGPSS_DEP_BASE_DIR=${INSTALL_PREFIX}
    cmake --build . -j
}

function make_package() {
    cd $INSTALL_PREFIX

    # remove unnecessary files
    # protoc library is not needed
    rm -f bin/protoc
    rm -f lib/libprotoc*

    PKGNAME=bin_gpss_dependencies_$TARGET_OS
    tar -czf $HOME_DIR/bin_gpss_dependencies/${PKGNAME}.tar.gz *
}

check_3rdparties_sha1
# We need openssl from gpdb5 on cent to build librdkafka
if  [[ ${TARGET_OS} == *"centos"* ]] && [[ ${GPDB_MAJOR_VERSION} = gpdb5 ]]; then
    install_gpdb
fi
install_cmake
install_lzma
install_kerberos
build_3rdparties
# TODO: Ideally the rdkafka should be built with cmake. But there is some
# complexities (libssl dependencies) to handle for now. Just use the old
# way to build it. But the source is from submodule.
build_rdkafka
make_package
