#!/bin/bash
HOME_DIR=$(dirname ${BASH_SOURCE[0]})
GEN_COMMAND="$HOME_DIR/../gen/gen"
if [ ! -f ${GEN_COMMAND} ]; then
    pushd $HOME_DIR/../gen/
    go build
    popd
fi
${GEN_COMMAND} ${HOME_DIR}/pr.json ${HOME_DIR}/pr.tpl.yml > ${HOME_DIR}/pr.yml
${GEN_COMMAND} ${HOME_DIR}/commit.json ${HOME_DIR}/commit.tpl.yml > ${HOME_DIR}/commit.yml
${GEN_COMMAND} ${HOME_DIR}/release.json ${HOME_DIR}/release.tpl.yml > ${HOME_DIR}/release.yml
${GEN_COMMAND} ${HOME_DIR}/dev.json ${HOME_DIR}/dev.tpl.yml > ${HOME_DIR}/dev.yml
${GEN_COMMAND} ${HOME_DIR}/abi_gpss_130.json ${HOME_DIR}/abi_gpss_130.tpl.yml > ${HOME_DIR}/abi_gpss_130.yml
