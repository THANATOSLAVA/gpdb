#!/bin/bash -l

set -x
export HOME_DIR=$PWD

cd gpss_src
version=`git describe --tag --abbrev=0`

cd $HOME_DIR
mkdir -p $HOME_DIR/gpss_ubuntu_package/usr/local/bin
mkdir -p $HOME_DIR/gpss_ubuntu_package/usr/lib
cd component_gpss_untested
tar -xf ubuntu_component_gpss.tar.gz
cp -r bin/* $HOME_DIR/gpss_ubuntu_package/usr/local/bin
cp -r lib/librdkafka* $HOME_DIR/gpss_ubuntu_package/usr/lib

cd $HOME_DIR
mkdir $HOME_DIR/gpss_ubuntu_package/DEBIAN
echo "Package: gpdb-stream-server
Section: Pivotal
Version: ${version}
Priority: optional
Depends:
Suggests:
Architecture: amd64
Installed-Size: 80960
Maintainer: gpclient
Provides: Pivotal
Description: Greenplum stream server and CLI
"> $HOME_DIR/gpss_ubuntu_package/DEBIAN/control
dpkg-deb -b $HOME_DIR/gpss_ubuntu_package $HOME_DIR/component_gpss_tested/gpss-ubuntu-${version}.deb
