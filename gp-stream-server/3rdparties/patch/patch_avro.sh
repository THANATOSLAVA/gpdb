#!/bin/sh

# Apply the avro path.
# This script detects if the patch has been applied before and aplly only if
# the git repo is clean.
# If the repo is not clean, returns true only if the reverse patch can be
# applied.

# set -e doesn't work well with if conditions

AVRO_SRC_DIR=$1
PATCH_PATH=$2

if [ ! -e ${PATCH_PATH} ]; then
    >&2 echo "'${PATCH_PATH}' doesn't exist."
    exit -1
fi

CLEAN_REPO=$(git status --untracked-files=no --porcelain)

if [ -z "${CLEAN_REPO}" ]
then
    patch -N -d ${AVRO_SRC_DIR} -p1 -i ${PATCH_PATH} || exit 1
else
    echo ${AVRO_SRC_DIR} ${PATCH_PATH}
    patch --dry-run -R -f -d ${AVRO_SRC_DIR} -p1 -i ${PATCH_PATH}
    PATCH_APPLIED=$?
    if [ ${PATCH_APPLIED} == 0 ]
    then
        echo "${PATCH_PATH} has been applied before."
    else
        >&2 echo "'${AVRO_SRC_DIR}' is not clean, '${PATCH_PATH}' cannot be applied."
        exit -1
    fi
fi
