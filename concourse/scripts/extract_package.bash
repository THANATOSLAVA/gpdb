#!/usr/bin/env bash

extract_rpm_to_tar () {
    rpm2cpio gpdb_package/greenplum-db-*.rpm | cpio -idvm

    timestamp=$(date +"%Y%m%d%H%M")
    local tarball="${PWD}/gpdb_artifacts/bin_gpdb_"${timestamp}".tar.gz"
    pushd usr/local/greenplum-db-*
        tar czf "${tarball}" ./*
    popd
}
extract_deb_to_tar () {
  ar -x gpdb_package/greenplum-db-*.deb
  tar -xf data.tar.xz
  timestamp=$(date +"%Y%m%d%H%M")
  local tarball="${PWD}/gpdb_artifacts/bin_gpdb_"${timestamp}".tar.gz"
  pushd usr/local/greenplum-db-*
      tar czf "${tarball}" ./*
  popd
}

if test -n "$(find gpdb_package -maxdepth 1 -name '*.rpm' -print -quit)"
then
    extract_rpm_to_tar "${@}"
else
    extract_deb_to_tar "${@}"
fi
