#!/bin/bash
set -exo

containers="etl kafka gpdb control"
unique_ordered_tags=$1

for role in $containers
do
docker rm -f $role || true
done

docker network rm testnet || true
docker network create --subnet=172.16.0.0/16 testnet
num=20

if [ ! -f docker_mount/id_rsa ]; then
ssh-keygen -t rsa -N "" -f docker_mount/id_rsa
fi

for role in $containers
do
num=`expr $num + 1`
docker run --net testnet -h $role --ip 172.16.0.$num --add-host=etl:172.16.0.21 --add-host=kafka:172.16.0.22 --add-host=gpdb:172.16.0.23 --add-host=control:172.16.0.24 -it -d --name $role centos:7 /bin/bash
docker cp /home/gpadmin/docker_mount $role:/tmp/build
docker exec $role /tmp/build/gpss_src/concourse/scripts/setup_cross_load_env.sh centos7 $role "$unique_ordered_tags" > $role.log 2>&1 &
done

wait

for role in $containers
do
docker exec $role /tmp/build/gpss_src/end2end/multi_host/setup_ssh.sh gpadmin
done

docker exec --user gpadmin control /tmp/build/gpss_src/concourse/scripts/crossload_test.sh $unique_ordered_tags