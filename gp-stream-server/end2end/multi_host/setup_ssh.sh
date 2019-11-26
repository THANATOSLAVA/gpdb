#!/bin/bash

# copy ssh kesy without change owner
cat /tmp/build/id_rsa > /home/$1/.ssh/id_rsa
cat /tmp/build/id_rsa.pub > /home/$1/.ssh/id_rsa.pub
cat /tmp/build/id_rsa.pub >> /home/$1/.ssh/authorized_keys

for h in $(cat /etc/hosts | grep 172 | awk '{print $2}')
do
ssh-keyscan $h >> /home/$1/.ssh/known_hosts
done