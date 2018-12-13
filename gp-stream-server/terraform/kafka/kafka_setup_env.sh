apt-get update
apt-get -y install openjdk-8-jdk

mkdir -p /data
chown gpadmin:gpadmin /data
#mkfs.ext4 /dev/nvme0n1
#mkdir /data
#mount /dev/nvme0n1 /data
