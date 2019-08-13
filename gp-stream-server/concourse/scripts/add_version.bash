#!/bin/bash

set -eox pipefail

pushd gpss_src
version=`git describe --tags`
popd
mkdir package
cd package
tar -xf ../component_gpss_untested/component_gpss_${GPDB_MAJOR_VERSION}_${TARGET_OS}.tar.gz
tar -xf ../component_formatter/component_formatter_${GPDB_MAJOR_VERSION}_${TARGET_OS}.tar.gz
echo 'cp -a bin lib share $GPHOME || exit 1'> install_gpdb_component
chmod a+x install_gpdb_component
unset platform
if [ ${GPDB_MAJOR_VERSION} != gpdb5 ]; then
    case "${TARGET_OS}" in
      centos6)
        platform="-rhel6_x86_64"
        ;;
      centos7)
        platform="-rhel7_x86_64"
        ;;
      ubuntu18)
        platform="-ubuntu18.04_x86_64"
        ;;
      *)
      echo "TARGET_OS is not set"
      exit 1
      ;;
    esac
fi
tar -czf ../component_gpss_tested/gpss-${version}${platform}.tar.gz *