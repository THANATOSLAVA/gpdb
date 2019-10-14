#!/bin/bash -l

set -eox pipefail

function install_golang() {
    rm -rf /usr/local/go
    wget https://dl.google.com/go/go1.13.1.linux-amd64.tar.gz
    tar -C /usr/local/ -xzf go1.13.1.linux-amd64.tar.gz
    export PATH=/usr/local/go/bin:$PATH
}

export BIN_GPDB_NAME=bin_gpdb
if [ -e bin_gpdb ] && [ ! -e bin_gpdb/${BIN_GPDB_NAME}.tar.gz ]; then
    mv bin_gpdb/*.tar.gz bin_gpdb/${BIN_GPDB_NAME}.tar.gz
fi

# Workaround for GPDB6 port change
if [ ${GPDB_MAJOR_VERSION} != gpdb5 ]; then
    export PORT_BASE=15432
fi

case "${TARGET_OS}" in

    ubuntu*)
        apt-get update
        apt-get install -y pkg-config
        apt-get install -y dh-autoreconf
        if [ ${TARGET_OS} == ubuntu18 ]; then
            export GPDB_PREFIX=/usr/local/greenplum-db-devel
            apt install -y libssl1.0-dev
            apt install -y libcurl4-gnutls-dev curl
        else
            export GPDB_PREFIX=/usr/local/gpdb
        fi
        export TEST_OS=ubuntu
        source gpss_src/concourse/scripts/ubuntu_gpdb_common.bash
        #redirect sh as bash
        rm -f /bin/sh
        ln -s /bin/bash /bin/sh
        ;;
    centos*);&
    *)
        export GPDB_PREFIX=/usr/local/greenplum-db-devel
        export TEST_OS=centos
        source /opt/gcc_env.sh
        CWDIR=$HOME_DIR/gpdb_src/concourse/scripts
        if [ -d ${CWDIR} ]; then
            source "${CWDIR}/common.bash"
        fi
        if [ ${TARGET_OS} == centos7 ]; then
            #install openssl devel
            yum -y install openssl-devel
        fi
        ;;
esac

function setup_gpadmin_user() {
    ./gpdb_src/concourse/scripts/setup_gpadmin_user.bash "$TEST_OS"
}

function install_gpdb() {
    [ ! -d $GPDB_PREFIX ] && mkdir -p $GPDB_PREFIX
    tar -xzf bin_gpdb/$BIN_GPDB_NAME.tar.gz -C $GPDB_PREFIX
}

function install_lzma() {
case "${TARGET_OS}" in
    ubuntu*)
        apt update
        apt install -y liblzma-dev
        ;;
    centos*)
        yum -y install xz-devel
        ;;
esac
}

function install_dependencies() {
    install_lzma
    export INSTALL_PREFIX=/usr/local/gpfmt
    # path must be same as the prefix in dependency pipeline
    PKGNAME=bin_gpss_dependencies_${GPDB_MAJOR_VERSION}_$TARGET_OS
    mkdir -p $INSTALL_PREFIX
    tar -xf $HOME_DIR/bin_gpss_dependencies/${PKGNAME}.tar.gz -C $INSTALL_PREFIX

    export PKG_CONFIG_PATH=$INSTALL_PREFIX/lib/pkgconfig:$PKG_CONFIG_PATH
    export LD_LIBRARY_PATH=$INSTALL_PREFIX/lib
    #FIXME gssapi.h can not be found after exporting PKG_CONFIG_PATH
    #I can not figure out the cause, just copy it to /usr/include/
    if [ -d "${INSTALL_PREFIX}/include/gssapi" ]; then
        mv /usr/include/gssapi /usr/include/gssapi_old
        mv -f ${INSTALL_PREFIX}/include/gssapi /usr/include/
    fi
}

NUMBER_OF_CORES=$(grep -c 'core id' /proc/cpuinfo)

# git 1.9.x+ required for git-lfs
install_git_from_source() {
  local version="2.16.1"
  local hash="sha512/09e30ada7bcf41f78f15784908062c10162d58d2fd7a68ad27e42fd49dc37eb0e82c19ad21db31034a189a8cdd009013a29f943e1ae5d5ab5688c913d2a4d42a"
  local build_directory
  build_directory=$(mktemp -d)
  pushd "$build_directory" || return 1
    # Use a mirror that doesn't require TLSv1.2: CentOS 5's openssl doesn't support it.
    # Without that restriction, we would rather use the canonical https URL:
    #curl_file "https://www.kernel.org/pub/software/scm/git/git-${version}.tar.gz" "git-${version}.tar.gz"
    #wget command is more clear
    wget "https://src.fedoraproject.org/repo/pkgs/git/git-${version}.tar.xz/${hash}/git-${version}.tar.xz" -O "git-${version}.tar.xz" || return 1
    xz -d "git-${version}.tar.xz" # Centos 5's tar can't handle xz
    _build_from_tar "git-${version}.tar" "git-${version}" || return 1
  popd || return 1
  rm -rf "${build_directory}" || return 1
}

_build_from_tar() {
  local tarball
  local extract_and_build_directory
  tarball="${1}"
  extract_and_build_directory="${2}"
  tar -xf "${tarball}" || return 1
  pushd "${extract_and_build_directory}" || return 1
    ./configure --prefix=/usr || return 1
    make -j"$NUMBER_OF_CORES" || return 1
    make install || return 1
  popd || return 1
}

install_git() {
    ## ubuntu git version is the 2.x, no need to update
    if [[ ${TARGET_OS} == centos* ]]; then
        yum install -y gettext-devel
        install_git_from_source
    fi
}

# Retries a command on failure.
# $1 - the max number of attempts
# $2... - the command to run
retry() {
    local -r -i max_attempts="$1"; shift
    local -r cmd="$@"
    local -i attempt_num=1

    until $cmd
    do
        if (( attempt_num == max_attempts ))
        then
            echo "Attempt $attempt_num failed and there are no more attempts left!"
            # return more meaningful value?
            return 1
        else
            echo "Attempt $attempt_num failed! Trying again in $attempt_num seconds..."
            sleep $(( attempt_num++ ))
        fi
    done
}


