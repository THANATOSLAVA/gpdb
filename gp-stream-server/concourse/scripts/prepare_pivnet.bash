#!/bin/bash
set -x
mv gpss_gppkg/gpss-*.gppkg gpss_release/
pattern="gpss-${GPDB_MAJOR_VERSION}-(.*)-${PLATFORM}-${GPSS_BUILDARCH}.gppkg"
[[ `ls gpss_release/*.gppkg` =~ $pattern ]]
GPSS_VERSION=${BASH_REMATCH[1]}
cat gpss_src/gppkg/metadata.yml.in | sed "s/#arch#/${GPSS_BUILDARCH}/g" | sed "s/#os#/${PLATFORM}/g" | sed "s/#gpver#/${GPDB_MAJOR_VERSION}/g" | sed "s/#gpssver#/${GPSS_VERSION}/g" > metadata/metadata.yml
mv gpss_license/gpss_osl_license.txt gpss_release/