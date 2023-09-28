#!/bin/bash

set -ex

source "$CI_REPO_DIR/common/entry_common.sh"

install_cmake() {
    # cmake_new to avoid name collision with the docker image.
    local cmake_home="/opt/cmake_new"
    if [ -e "${cmake_home}" ]; then
        echo "cmake might have been installed in ${cmake_home}"
        return
    fi
    echo "Installing cmake to ${cmake_home}..."
    pushd bin_cmake
    mkdir -p "${cmake_home}"
    sh cmake-*-linux-x86_64.sh --skip-license --prefix="${cmake_home}"
    popd
    echo "export PATH=${cmake_home}/bin:\$PATH" >> /home/gpadmin/.bashrc
}

install_cmake
# Create GPDB cluster
start_gpdb
