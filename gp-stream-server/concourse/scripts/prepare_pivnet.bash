#!/bin/bash
set -ex

pushd gpss_src
version=`git describe --tags`
popd
export GPSS_VERSION=$version

# Files are uploaded to pivnet
mkdir -p gpss_release
find release_pkg_gpdb6_centos6/RHEL6/ -maxdepth 1 -type f -exec cp "{}" ./gpss_release/ ";"
find release_pkg_gpdb6_centos7/RHEL7/ -maxdepth 1 -type f -exec cp "{}" ./gpss_release/ ";"
find release_pkg_gpdb6_rhel8/RHEL8/ -maxdepth 1 -type f -exec cp "{}" ./gpss_release/ ";"
find release_pkg_gpdb6_ubuntu18/UBUNTU1804/ -maxdepth 1 -type f -exec cp "{}" ./gpss_release/ ";"
find release_pkg_gpdb6_rhel9/RHEl9/ -maxdepth 1 -type f -exec cp "{}" ./gpss_release/ ";"
find release_pkg_gpdb6_rocky9/ROCKY9/ -maxdepth 1 -type f -exec cp "{}" ./gpss_release/ ";"
find release_pkg_gpdb6_oel9/OEL9/ -maxdepth 1 -type f -exec cp "{}" ./gpss_release/ ";"
find release_pkg_gpdb7_rhel8/RHEL8/ -maxdepth 1 -type f -exec cp "{}" ./gpss_release/ ";"
find release_pkg_gpdb7_rocky8/ROCKY8/ -maxdepth 1 -type f -exec cp "{}" ./gpss_release/ ";"
find release_pkg_gpdb7_oel8/OEL8/ -maxdepth 1 -type f -exec cp "{}" ./gpss_release/ ";"
find release_pkg_gpdb7_rhel9/RHEl9/ -maxdepth 1 -type f -exec cp "{}" ./gpss_release/ ";"
find release_pkg_gpdb7_rocky9/ROCKY9/ -maxdepth 1 -type f -exec cp "{}" ./gpss_release/ ";"
find release_pkg_gpdb7_oel9/OEL9/ -maxdepth 1 -type f -exec cp "{}" ./gpss_release/ ";"
cp gpss_src/gppkg/open_source_licenses.txt \
    gpss_release/open_source_license_VMware_Tanzu_Greenplum_Streaming_Server_${GPSS_VERSION}_GA.txt

# pivnet metadata
mkdir -p metadata
cat gpss_src/gppkg/metadata.yml.in | sed "s/#gpssver#/${GPSS_VERSION}/g" > metadata/metadata.yml

# Release copies on gcs
mkdir -p gpss_release_tarball
tar -czf gpss_release_${GPSS_VERSION}.tar.gz gpss_release metadata
mv gpss_release_${GPSS_VERSION}.tar.gz gpss_release_tarball
