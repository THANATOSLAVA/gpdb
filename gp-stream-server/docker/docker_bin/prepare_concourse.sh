#!/bin/bash
# Prepare the evironment if the script is running on concourse.
# The major difference is that concourse will have a random working
# directory than /home/gpadmin. We link everything we need there.

set -e

# Running from concourse
# We may need a better way to do this check
if [ ${PWD} == "/tmp/build/"* ]; then
    # For some reasons, ping cannot be executed on concourse by gpadmin
    sudo chmod 4755 /bin/ping

    # Link gpss_src to /home/gpadmin
    sudo chown -R gpadmin gpss_src
    if [ -d ${GPSS_SRC_PATH} ]; then
        mv ${GPSS_SRC_PATH} ${GPSS_SRC_PATH}.org
    fi
    ln -s ${PWD}/gpss_src ${GPSS_SRC_PATH}

    # Link gpdb_bin to /home/gpadmin
    if [ -d ${PWD}/gpdb_bin ]; then
        ln -s ${PWD}/gpdb_bin ${HOME}/gpdb_bin
    fi

    if [ -d ${PWD}/gppkg_v2_bin ]; then
        ln -s ${PWD}/gppkg_v2_bin ${HOME}/gppkg_v2_bin
    fi
else
    echo "Warning: Cannot detect if it is running from concourse."
fi
