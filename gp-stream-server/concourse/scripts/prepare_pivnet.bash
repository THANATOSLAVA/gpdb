#!/bin/bash
set -x
mv gpss_gppkg/gpss-*.gppkg gpss_release/
pattern="gpss-${GPDB_MAJOR_VERSION}-(.*)-${PLATFORM}-${GPSS_BUILDARCH}.gppkg"
[[ `ls gpss_release/*.gppkg` =~ $pattern ]]
GPSS_VERSION=${BASH_REMATCH[1]}

UPPER_PLATFORM=$(echo $PLATFORM | tr '[:lower:]' '[:upper:]')
case "${PLATFORM}" in
    ubuntu*)
        # TODO: get GPSS_BUILDARCH from env
        export GPSS_BUILDARCH=amd64
        pattern="gpss-${GPDB_MAJOR_VERSION}-(.*)-${PLATFORM}-${GPSS_BUILDARCH}.gppkg"
        [[ `ls gpss_release/*.gppkg` =~ $pattern ]]
        GPSS_VERSION=${BASH_REMATCH[1]}
        # TODO: prepare ubuntu installer to pivonet, no product file in metadata now
        head -13 gpss_src/gppkg/metadata.yml.in | sed "s/#gpssver#/${GPSS_VERSION}/g" > metadata/metadata.yml
        mv gpss_installer/*.deb gpss_release/
        ;;
    rhel*)
        mv gpss_installer/*.rpm gpss_release/gpss-${GPDB_MAJOR_VERSION}-${GPSS_VERSION}-${PLATFORM}-${GPSS_BUILDARCH}.rpm
        cat gpss_src/gppkg/metadata.yml.in | sed "s/#arch#/${GPSS_BUILDARCH}/g" | sed "s/#os#/${PLATFORM}/g" | sed "s/#upper_os#/${UPPER_PLATFORM}/g" | sed "s/#gpver#/${GPDB_MAJOR_VERSION}/g" | sed "s/#gpssver#/${GPSS_VERSION}/g" > metadata/metadata.yml
        ;;
esac

mv gpss_license/gpss_osl_license.txt gpss_release/gpss-${GPSS_VERSION}_osl_license.txt
cp gpss_tarball/gpss-*.tar.gz gpss_release/gpss-${GPDB_MAJOR_VERSION}-${GPSS_VERSION}-${PLATFORM}-${GPSS_BUILDARCH}.tar.gz