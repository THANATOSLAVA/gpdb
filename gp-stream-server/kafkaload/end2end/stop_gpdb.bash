#!/bin/bash

source ${GPHOME}/greenplum_path.sh
export PATH=$PATH:${GPHOME}/bin
gpstop -M fast -a
