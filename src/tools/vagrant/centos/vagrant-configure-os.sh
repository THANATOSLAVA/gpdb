#!/bin/bash

set -e

# Stop firewall
systemctl stop firewalld

# Disable SELinux
setenforce 0
sed -i 's/^SELINUX=.*$/SELINUX=disabled/' /etc/selinux/config

# GPDB Kernel Settings
rm -f /etc/sysctl.d/gpdb.conf
cat <<EOF >/etc/sysctl.d/gpdb.conf
# GPDB-Specific Settings

kernel.shmmni = 32768
kernel.sem = 32000 1048576000 1000 32768
kernel.sysrq = 1
kernel.core_uses_pid = 1
kernel.msgmnb = 65536
kernel.msgmax = 65536
kernel.msgmni = 32768
net.ipv4.tcp_syncookies = 1
net.ipv4.ip_forward = 1
net.ipv4.conf.default.accept_source_route = 0
net.ipv4.tcp_tw_recycle = 1
net.ipv4.tcp_max_syn_backlog = 4096
net.ipv4.conf.all.arp_filter = 1
net.ipv4.ip_local_port_range = 10000 65535
net.ipv6.conf.all.disable_ipv6 = 1
net.core.netdev_max_backlog = 10000
net.core.rmem_max = 16777216
net.core.wmem_max = 16777216
vm.overcommit_memory = 2
kernel.core_uses_pid = 1
kernel.core_pattern = /tmp/gpdb_cores/core-%e-%s-%u-%g-%p-%t
EOF

RAM_IN_KB=`cat /proc/meminfo | grep MemTotal | awk '{print $2}'`
RAM_IN_BYTES=$(($RAM_IN_KB*1024))
echo "vm.min_free_kbytes = $(($RAM_IN_BYTES*3/100/1024))" | sudo tee -a /etc/sysctl.d/gpdb.conf > /dev/null
echo "kernel.shmall = $(expr $(getconf _PHYS_PAGES) / 2)" | sudo tee -a /etc/sysctl.d/gpdb.conf > /dev/null
echo "kernel.shmmax = $(expr $(getconf PAGE_SIZE) \* $(getconf _PHYS_PAGES) / 2)" | sudo tee -a /etc/sysctl.d/gpdb.conf > /dev/null
if [ $RAM_IN_BYTES -le $((64*1024*1024*1024)) ]; then
    echo "vm.dirty_background_ratio = 3" | sudo tee -a /etc/sysctl.d/gpdb.conf > /dev/null
    echo "vm.dirty_background_bytes = 0" | sudo tee -a /etc/sysctl.d/gpdb.conf > /dev/null
    echo "vm.dirty_ratio = 10" | sudo tee -a /etc/sysctl.d/gpdb.conf > /dev/null
else
    echo "vm.dirty_background_ratio = 0" | sudo tee -a /etc/sysctl.d/gpdb.conf > /dev/null
    echo "vm.dirty_ratio = 0" | sudo tee -a /etc/sysctl.d/gpdb.conf > /dev/null
    echo "vm.dirty_background_bytes = 1610612736 # 1.5GB" | sudo tee -a /etc/sysctl.d/gpdb.conf > /dev/null
    echo "vm.dirty_bytes = 4294967296 # 4GB" | sudo tee -a /etc/sysctl.d/gpdb.conf > /dev/null
fi

sysctl -p /etc/sysctl.d/gpdb.conf

# Creating directory for core files
rm -rf /tmp/gpdb_cores
mkdir -p /tmp/gpdb_cores
chown vagrant:vagrant /tmp/gpdb_cores

# GPDB Kernel Limits
rm -f /etc/security/limits.d/gpdb.conf
cat <<EOF >/etc/security/limits.d/gpdb.conf
# GPDB-Specific Settings

* soft nofile 65536
* hard nofile 65536
* soft nproc 131072
* hard nproc 131072
* soft core unlimited
* hard core unlimited
EOF

# Do not destroy user context on logout
sed -i '/RemoveIPC=no/d' /etc/systemd/logind.conf
echo 'RemoveIPC=no' >> /etc/systemd/logind.conf
service systemd-logind restart
