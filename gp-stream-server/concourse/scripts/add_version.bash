#!/bin/bash

set -eox pipefail

function create_install_script() {
    echo '#!/bin/bash

  if [[ $1 == "--help" ]]; then
    echo "Make sure GPHOME environment variable is set, then run this file to install GPSS"
    exit 0
  fi
  if [[ -z "${GPHOME}" ]]; then
    echo "Error: Environment Variable GPHOME not set!!"
    exit 1
  fi

  cp -av bin lib share $GPHOME
  if [ $? -eq 0 ]; then
    echo "Install Done"
  fi
' > install_gpdb_component
 chmod a+x install_gpdb_component
}

pushd gpss_src
VERSION=`git describe --tags`
popd

#TODO: Ubuntu arch should be amd64
ARCH="x86_64"

tarball_dir=gpss-${GPDB_MAJOR_VERSION}-${VERSION}-${TARGET_OS}-${PLATFORM}-${ARCH}

mkdir -p ${tarball_dir}
pushd ${tarball_dir}
tar -xf ../component_gpss_untested/component_gpss_${GPDB_MAJOR_VERSION}_${TARGET_OS}.tar.gz
tar -xf ../component_formatter/component_formatter_${GPDB_MAJOR_VERSION}_${TARGET_OS}.tar.gz
create_install_script
# Create tarball for GPDB server package
if [ ${GPDB_MAJOR_VERSION} != gpdb5 ]; then
  tar -czf ../component_gpss_tested/gpss-${VERSION}-${PLATFORM}_${ARCH}.tar.gz *
else
  tar -czf ../component_gpss_tested/gpss-${VERSION}.tar.gz *
fi
popd

# Create tarball for pivnet
tar -czf gpss_tarball/gpss-${GPDB_MAJOR_VERSION}-${VERSION}-${PLATFORM}-${ARCH}.tar.gz ${tarball_dir}
