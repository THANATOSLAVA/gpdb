#!/bin/bash
# Helper script to run startup command for run.sh & run_task.sh

set -e

EXPECTED_UID=$1
shift

if [ "${EXPECTED_UID}" == "0" ]; then
    echo "Please do not run this script with root permission."
    exit 1
fi

# Inside the docker, the gpadmin's uid is 1000. That could be different
# from the default user. (For mac, the default user's uid is 500).
# Work around this by changing gpadmin's uid to the current users. So
# the gpss_src can be accessed inside the docker.
if [ "${EXPECTED_UID}" != 1000 ]; then
    usermod -u ${EXPECTED_UID} gpadmin && \
    chown gpadmin /home/gpadmin
fi

su --session-command "$@" gpadmin
