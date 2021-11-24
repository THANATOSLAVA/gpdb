FROM asia.gcr.io/data-gpdb-clients/gpss-rhel8-base:latest

RUN echo '[baseos]' > /etc/yum.repos.d/CentOS-Linux-BaseOS.repo && \
    echo 'name=CentOS Linux $releasever - BaseOS' >> /etc/yum.repos.d/CentOS-Linux-BaseOS.repo && \
    echo 'mirrorlist=http://mirrorlist.centos.org/?release=$releasever&arch=$basearch&repo=BaseOS&infra=$infra' >> /etc/yum.repos.d/CentOS-Linux-BaseOS.repo && \
    echo 'gpgcheck=0' >> /etc/yum.repos.d/CentOS-Linux-BaseOS.repo && \
    echo 'enabled=1' >> /etc/yum.repos.d/CentOS-Linux-BaseOS.repo

RUN yum -y install cyrus-sasl-gssapi patch iputils sudo \
      rpm-build openssh-clients openssh-server xz-devel net-tools iproute procps-ng krb5-server \
      krb5-workstation hostname glibc-langpack-en && \
      find /lib64/ -maxdepth 1 -type f  -printf '%f\n' > /sys_so_list && \
      yum clean all && \
      rm -rf /var/cache/yum && \
      rpm -ivh http://mirror.centos.org/centos/8-stream/PowerTools/x86_64/os/Packages/libstdc++-static-8.4.1-1.el8.x86_64.rpm

# Add gpadmin
RUN useradd -rm -d /home/gpadmin -s /bin/bash -g root -G wheel -p "" -u 1000 gpadmin

# Install cmake
COPY --from=gpss-build /opt/cmake-3.17.2 /opt/cmake-3.17.2
ENV PATH="/opt/cmake-3.17.2/bin:${PATH}"

# Install go
RUN rm -rf /usr/local/go
COPY --from=gpss-build /usr/local/go /usr/local/go
ENV PATH="/usr/local/go/bin:/home/gpadmin/go/bin:${PATH}"

# Install confluent
COPY --from=gpss-build /opt/confluent-5.0.3 /opt/confluent-5.0.3
ENV CONFLUENT_HOME=/opt/confluent-5.0.3
ENV PATH="/opt/confluent-5.0.3/bin:/home/gpadmin/go/bin:${PATH}"

# Ship a default gpdb tarball
COPY tmp/gpdb6-rhel8.tar.gz /home/gpadmin/gpdb6.tar.gz

# Setup ssh
RUN test -e /etc/ssh/ssh_host_rsa_key || ssh-keygen -f /etc/ssh/ssh_host_rsa_key -N '' -t rsa &&\
    # Disable password authentication so builds never hang given bad keys \
    sed -ri 's/PasswordAuthentication yes/PasswordAuthentication no/g' /etc/ssh/sshd_config

COPY tmp/install_rabbitmq.sh /
RUN /install_rabbitmq.sh && rm /install_rabbitmq.sh

RUN \
        mkdir -p /home/gpadmin/gpss_src && \
        mkdir -p /home/gpadmin/go && \
        chown -R gpadmin /home/gpadmin
VOLUME ["/home/gpadmin/gpss_src", "/home/gpadmin/go"]

# Environment Variables
ENV \
        GPDB_PREFIX=/usr/local/greenplum-db-devel \
        PGPORT=15432 \
        MASTER_BASE_DIR=/home/gpadmin/data/master \
        MASTER_DATA_DIRECTORY=/home/gpadmin/data/master/gpseg-1 \
        SEGMENT_BASE_DIR=/home/gpadmin/data/primary \
        CC=gcc \
        GPSS_SRC_PATH=/home/gpadmin/gpss_src \
        LD_LIBRARY_PATH=

USER gpadmin
WORKDIR /home/gpadmin
ENTRYPOINT /bin/bash


