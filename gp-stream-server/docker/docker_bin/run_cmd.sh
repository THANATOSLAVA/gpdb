#!/bin/bash
# Helper script to run startup command for run.sh & run_task.sh

# Don't use -e here since we would like to stay in the docker if
# anything fails.
#set -e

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

# ubuntu doesn't set the correct PATH with su. To work around that, always
# call bash to run commands. For the ubuntu image, the PATH needs to be
# exported in .bashrc
# call bash '-i' will load '.bashrc' automatically, but that creates problems
# on centos. It gives error:
# "bash: cannot set terminal process group (-1): Inappropriate ioctl for device"
# So we just source it manually.
cat <<EOT >> /tmp/cmd.sh
PATH=$PATH
$@
EOT

su -c "bash /tmp/cmd.sh" gpadmin
su gpadmin
