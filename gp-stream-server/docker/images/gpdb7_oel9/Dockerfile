FROM tds-greenplum-docker-prod-local.usw1.packages.broadcom.com/greenplum/data-gpdb-public-images/gpdb7-oel9-test:latest

RUN dnf -y install epel-release && \
    dnf --enablerepo=ol9_codeready_builder -y install cyrus-sasl-gssapi patch iputils sudo hostname rpm-build gcc gcc-c++ libstdc++-static socat \
    openssh-clients openssh-server xz-devel net-tools iproute procps-ng glibc-langpack-en perl-Env openldap openldap-clients openldap-servers maven gmp-devel sudo unzip && \
    find /lib64/ -maxdepth 1 -type f  -printf '%f\n' > /sys_so_list && \
    dnf clean all && \
    rm -rf /var/cache/dnf

# Add gpadmin
RUN useradd -rm -d /home/gpadmin -s /bin/bash -g root -G wheel -p "" -u 1000 gpadmin

# Add python command
RUN sudo ln -s /usr/bin/python3 /usr/bin/python

# Install cmake
COPY --from=gpss-build /opt/cmake-3.17.2 /opt/cmake-3.17.2
ENV PATH="/opt/cmake-3.17.2/bin:${PATH}"

# Copy MUSL Library .so files
COPY --from=gpss-build /lib/libc.musl-x86_64.so.1 /lib/libc.musl-x86_64.so.1
COPY --from=gpss-build /lib/ld-musl-x86_64.so.1 /lib/ld-musl-x86_64.so.1

# Install go
RUN rm -rf /usr/local/go
COPY --from=gpss-build /usr/local/go /usr/local/go
ENV PATH="/usr/local/go/bin:/home/gpadmin/go/bin:${PATH}"

# Install confluent
COPY --from=gpss-build /opt/confluent-5.0.3 /opt/confluent-5.0.3
ENV CONFLUENT_HOME=/opt/confluent-5.0.3
ENV PATH="/opt/confluent-5.0.3/bin:/home/gpadmin/go/bin:${PATH}"

# For kafka server deployment, changing default java version to java 8 as confluent 5.0.3 only supports java 8
RUN update-alternatives --set java java-1.8.0-openjdk.x86_64

# Ship a default gpdb tarball
COPY tmp/gpdb7-oel9.tar.gz /home/gpadmin/gpdb7.tar.gz

# Setup ssh
RUN test -e /etc/ssh/ssh_host_rsa_key || ssh-keygen -f /etc/ssh/ssh_host_rsa_key -N '' -t rsa &&\
    # Disable password authentication so builds never hang given bad keys \
    sed -ri 's/PasswordAuthentication yes/PasswordAuthentication no/g' /etc/ssh/sshd_config

# Ping needs to be executable by gpadmin
RUN chmod u+s /bin/ping

COPY tmp/install_rabbitmq.sh /
RUN /install_rabbitmq.sh && rm /install_rabbitmq.sh

# Install etcd
COPY --from=gpss-build /usr/local/etcd/ /usr/local/etcd/
ENV PATH="/usr/local/etcd/bin:${PATH}"

RUN \
        mkdir -p /home/gpadmin/gpss_src && \
        mkdir -p /home/gpadmin/go && \
        chown -R gpadmin /home/gpadmin

RUN curl -k "https://awscli.amazonaws.com/awscli-exe-linux-x86_64.zip" -o /tmp/awscliv2.zip && \
    unzip -q /tmp/awscliv2.zip -d /tmp && \
    rm /tmp/awscliv2.zip && \
    /tmp/aws/install --update && \
    rm -rf "/tmp/aws/"

VOLUME ["/home/gpadmin/gpss_src", "/home/gpadmin/go"]

# Environment Variables
ENV \
        GPDB_PREFIX=/usr/local/greenplum-db-devel \
        PGPORT=15432 \
        MASTER_BASE_DIR=/home/gpadmin/data/coordinator \
        MASTER_DATA_DIRECTORY=/home/gpadmin/data/coordinator/gpseg-1 \
        COORDINATOR_BASE_DIR=/home/gpadmin/data/coordinator \
        COORDINATOR_DATA_DIRECTORY=/home/gpadmin/data/coordinator/gpseg-1 \
        SEGMENT_BASE_DIR=/home/gpadmin/data/primary \
        CC=gcc \
        GPSS_SRC_PATH=/home/gpadmin/gpss_src \
        LD_LIBRARY_PATH=

USER gpadmin
WORKDIR /home/gpadmin
ENTRYPOINT /bin/bash