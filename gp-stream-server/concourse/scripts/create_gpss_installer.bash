#!/bin/bash -l

set -eox pipefail

export HOME_DIR=$PWD

source $HOME_DIR/gpss_src/concourse/scripts/common.bash

die() {
  echo "$*" >/dev/stderr
  exit 1
}

function set_gpss_version() {
  pushd gpss_src
  version=`git describe --tags`
  popd
  export GPSS_VERSION=$version
}

function determine_rpm_build_dir() {
  local __rpm_build_dir
  local __platform

  __platform=$1

  case "${__platform}" in
      sles*) __rpm_build_dir=/usr/src/packages ;;
      rhel*) __rpm_build_dir=/root/rpmbuild ;;
      *)     die "Unsupported platform: '${__platform}'. sles* and rhel* are supported" ;;
  esac

  echo "${__rpm_build_dir}"
}

function prepare_installer_files() {
  mkdir -p gpss_installer/lib
  cp gpss_src/concourse/scripts/gpss_path.sh gpss_installer/
  mv gpss_license/*.txt gpss_installer/open_source_license_VMware_Tanzu_Greenplum_Streaming_Server_${GPSS_VERSION}_GA.txt

  if [[ ${TARGET_OS} == centos* && ${GPDB_MAJOR_VERSION} == "gpdb5" ]]; then
    cp ${GPDB_PREFIX}/lib/libssl.so* gpss_installer/lib
    cp ${GPDB_PREFIX}/lib/libcrypto.so* gpss_installer/lib
  fi

  tar -xf gpss_artifacts/component_gpss.tar.gz -C gpss_installer
  pushd gpss_installer
  tar -czf ../gpss_artifacts/component_gpss.tar.gz *
  popd
}

function setup_rpm_buildroot() {
  local __rpm_build_dir
  local __gpss_binary_tarbal

  __rpm_build_dir=$1
  __gpss_binary_tarbal=$2

  mkdir -p "${__rpm_build_dir}"/{SOURCES,SPECS}
  cp "${__gpss_binary_tarbal}" "${__rpm_build_dir}/SOURCES/gpss.tar.gz"
}

# Craft the arguments to pass to rpmbuild based on what is defined, or not
# defined in environment variables from the pipeline
function create_rpmbuild_flags() {
  local __gpss_version
  local __rpm_build_flags
  local __possible_flags

  __gpss_version=$1
  __rpm_gpss_version=$2

  # The following are the possible params (environment variables):
  # If variable is not defined, it wont be added to the array on instantiation
  __possible_flags=( GPSS_NAME GPSS_SUMMARY GPSS_LICENSE GPSS_URL GPSS_BUILDARCH GPSS_DESCRIPTION GPSS_PREFIX )

  # This most explicitly be unset in order to allow ${!var} to reflect a
  # variables value from it's name
  set +u

  # The gpss_version and rpm_gpss_version are always required
  __rpm_build_flags="--define=\"rpm_gpss_version ${__rpm_gpss_version}\""
  __rpm_build_flags="${__rpm_build_flags} --define=\"gpss_version ${__gpss_version}\""
  __rpm_build_flags="${__rpm_build_flags} --define=\"gpss_release 1\""

  # Only loops over flags that are defined (non zero size)
  for i in "${__possible_flags[@]}"
  do
      # The ${!var} returns the value of the variable named by the string
      # "var", which in this case is the element i of the above list
      if [ ! -z "${!i}" ] ; then
        # The SPEC file assumes all lowercase macro names
        i_lowercase=$(echo "${i}" | tr '[:upper:]' '[:lower:]')
        __rpm_build_flags="${__rpm_build_flags} --define=\"${i_lowercase} ${!i}\""
      fi
  done

  echo "${__rpm_build_flags}"
}

function create_gpss_rpm(){
  local __built_rpm
  local __rpm_build_dir
  local __gpss_version
  local __rpm_gpss_version
  local __final_rpm_name
  local __rpm_build_flags

  __gpss_version=$(echo ${GPSS_VERSION})
  echo "[INFO] Building rpm installer for GPSS version: ${__gpss_version}"

  echo "[INFO] Building for platform: ${PLATFORM}"

  # RPM Versions cannot have a '-'. The '-' is reserved by SPEC to denote %{version}-%{release}
  __rpm_gpss_version=$(echo "${__gpss_version}" | tr '-' '_' )
  echo "[INFO] GPSS version modified for rpm requirements: ${__rpm_gpss_version}"

  # Build the expected rpm name based on the gpdb version of the artifacts
  __final_rpm_name="gpss-${GPDB_MAJOR_VERSION}-${__gpss_version}-${PLATFORM}-x86_64.rpm"
  echo "[INFO] Final RPM name: ${__final_rpm_name}"

  # Conventional location to build RPMs is platform specific
  __rpm_build_dir=$(determine_rpm_build_dir "${PLATFORM}")
  echo "[INFO] RPM build dir: ${__rpm_build_dir}"

  # Setup a location to build RPMs
  setup_rpm_buildroot "${__rpm_build_dir}" "gpss_artifacts/component_gpss.tar.gz"

  # The spec file must be in the RPM building location
  case ${GPDB_MAJOR_VERSION} in
  gpdb5)
    cp gpss_src/concourse/scripts/gpss_server.spec ${__rpm_build_dir}/SPECS/gpss_server.spec
    ;;
  gpdb6)
    sed -e "s/#Requires:/Requires:/g" gpss_src/concourse/scripts/gpss_server.spec > ${__rpm_build_dir}/SPECS/gpss_server.spec
    ;;
  esac

  # Generate the flags for building the RPM based on pipeline values
  __rpm_build_flags=$(create_rpmbuild_flags "${__gpss_version}" "${__rpm_gpss_version}")

  echo "[INFO] RPM build flags: ${__rpm_build_flags}"

  # Build the RPM
  # TODO: Is the eval actually necessary?
  eval "rpmbuild -bb ${__rpm_build_dir}/SPECS/gpss_server.spec ${__rpm_build_flags}"

  # Export the built RPM and include a sha256 hash
  __built_rpm="gpss_installer/${__final_rpm_name}"
  cp "${__rpm_build_dir}"/RPMS/x86_64/gpss*.rpm "${__built_rpm}"

  echo "[INFO] Final RPM installer: ${__built_rpm}"
  echo "[INFO] Final RPM installer sha: $(openssl dgst -sha256 ${__built_rpm})"
}


function _main() {
  if [ -e bin_gpss ] && [ ! -e bin_gpss/bin_gpss.tar.gz ]; then
    mv bin_gpss/gpss-*.tar.gz bin_gpss/bin_gpss.tar.gz
  fi
  install_gpdb
  if [[ -z "${GPSS_VERSION}" ]]; then
    set_gpss_version
  fi
  mkdir -p gpss_installer
  prepare_installer_files
  case "${TARGET_OS}" in
      ubuntu*)
          touch gpss_installer/gpss-${GPDB_MAJOR_VERSION}-${GPSS_VERSION}-${PLATFORM}-amd64.deb
          ;;
      centos*)
          create_gpss_rpm
          ;;
  esac
}

_main "$@"
