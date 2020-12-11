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
  # RPM Versions cannot have a '-'. The '-' is reserved by SPEC to denote %{version}-%{release}
  export RPM_GPSS_VERSION=$(echo "${version}" | tr '-' '_' )
  export GPSS_RELEASE=1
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
  __rpm_build_flags="${__rpm_build_flags} --define=\"gpss_release ${GPSS_RELEASE}\""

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

function create_gpss_gppkg() {
  ARCH=`uname -m`
  mkdir -p gpss_gppkg/deps
  cat gpss_src/gppkg/gppkg_spec.yml.in | sed "s/@GPPKG_ARCH@/${GPSS_BUILDARCH}/g" | sed "s/@GPPKG_OS@/${PLATFORM}/g" | sed "s/@GPPKG_GPVER@/${GPDB_MAJOR_VERSION}/g" | sed "s/@GPPPKG_GPSSVER@/${RPM_GPSS_VERSION}/g" > gpss_gppkg/gppkg_spec.yml
  source $GPDB_PREFIX/greenplum_path.sh && gppkg --build gpss_gppkg
  mv gpss-*.gppkg gpss_gppkg/gpss-${GPDB_MAJOR_VERSION}-${GPSS_VERSION}-${PLATFORM}-${GPSS_BUILDARCH}.gppkg
}

function create_gpss_rpm(){
  local __built_rpm
  local __rpm_build_dir
  local __gpss_version
  local __rpm_gpss_version
  local __gppkg_rpm_name
  local __rpm_build_flags

  __gpss_version=$(echo ${GPSS_VERSION})
  echo "[INFO] Building rpm installer for GPSS version: ${__gpss_version}"

  echo "[INFO] Building for platform: ${PLATFORM}"

  __rpm_gpss_version=$(echo ${RPM_GPSS_VERSION})
  echo "[INFO] GPSS version modified for rpm requirements: ${__rpm_gpss_version}"

  # rpm file name MUST be %{name}-%{version}-%{release}.%{arch}.rpm
  __gppkg_rpm_name="gpss-${__rpm_gpss_version}-${GPSS_RELEASE}.x86_64.rpm"
  echo "[INFO] gppkg RPM name: ${__gppkg_rpm_name}"

  # Conventional location to build RPMs is platform specific
  __rpm_build_dir=$(determine_rpm_build_dir "${PLATFORM}")
  echo "[INFO] RPM build dir: ${__rpm_build_dir}"

  # Setup a location to build RPMs
  setup_rpm_buildroot "${__rpm_build_dir}" "bin_gpss/bin_gpss.tar.gz"

  # The spec file must be in the RPM building location
  cp gpss_src/concourse/scripts/gpss.spec ${__rpm_build_dir}/SPECS/gpss.spec

  # Generate the flags for building the RPM based on pipeline values
  __rpm_build_flags=$(create_rpmbuild_flags "${__gpss_version}" "${__rpm_gpss_version}")

  echo "[INFO] RPM build flags: ${__rpm_build_flags}"

  # Build the RPM
  # TODO: Is the eval actually necessary?
  eval "rpmbuild -bb ${__rpm_build_dir}/SPECS/gpss.spec ${__rpm_build_flags}"

  # Export the built RPM and include a sha256 hash
  __built_rpm="gpss_gppkg/${__gppkg_rpm_name}"
  cp "${__rpm_build_dir}"/RPMS/x86_64/gpss*.rpm "${__built_rpm}"
  openssl dgst -sha256 "${__built_rpm}" > "${__built_rpm}".sha256
  echo "[INFO] Final RPM installer: ${__built_rpm}"
  echo "[INFO] Final RPM installer sha: $(cat ${__built_rpm}.sha256)"
}

function build_gpss_tarball() {
  tarball_dir=gpss-${GPDB_MAJOR_VERSION}-${GPSS_VERSION}-${PLATFORM}-${GPSS_BUILDARCH}

  mkdir -p bin_gpss
  mkdir -p ${tarball_dir}
  pushd ${tarball_dir}
  tar -xf ../component_gpss_untested/component_gpss_${GPDB_MAJOR_VERSION}_${TARGET_OS}.tar.gz
  tar -xf ../component_formatter/component_formatter_${GPDB_MAJOR_VERSION}_${TARGET_OS}.tar.gz
  cp -av ../gpss_src/concourse/scripts/install_gpdb_component ./
  if [ -d ../gpss_license ]; then
    mv ../gpss_license/*.txt ./open_source_license_VMware_Tanzu_Greenplum_Streaming_Server_${GPSS_VERSION}_GA.txt
  else
    echo "gpss dummy license for develop pipeline" > open_source_license_VMware_Tanzu_Greenplum_Streaming_Server_${GPSS_VERSION}_GA.txt
  fi
  # create tarball for gppkg
  tar -czf ../bin_gpss/bin_gpss.tar.gz *
  popd

  # Create tarball for pivnet
  tar -czf gpss_tarball/gpss-${GPDB_MAJOR_VERSION}-${GPSS_VERSION}-${PLATFORM}-${GPSS_BUILDARCH}.tar.gz ${tarball_dir}
}

function _main() {
  time install_gpdb
  if [[ -z "${GPSS_VERSION}" ]]; then
    set_gpss_version
  fi

  build_gpss_tarball

  mkdir -p gpss_gppkg
  case "${TARGET_OS}" in
      ubuntu*)
          touch gpss_gppkg/gpss-${GPDB_MAJOR_VERSION}-${GPSS_VERSION}-${PLATFORM}-amd64.gppkg
          ;;
      centos*)
          create_gpss_rpm
          create_gpss_gppkg
          ;;
  esac
}

_main "$@"
