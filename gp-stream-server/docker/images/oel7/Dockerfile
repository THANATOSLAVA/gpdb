FROM tds-greenplum-docker-prod-local.usw1.packages.broadcom.com/greenplum/data-gpdb-public-images/gpdb6-oel7-test:latest

# Install necessary packags and export a so file list
# The sys_so_list is useful for checking non-existing so in user's env is not accidentally
# linked in our release.
# Notice that the build time dependencies should be installed after sys_so_list creation.
# The system gcc4 has be removed to avoid libstdc++ confusion. When running avro_format_tester,
# the avro_datagen was linked with gcc6 libstdc++.so, but the system lib64 is at the first of
# LD_LIBRARY_PATH.
RUN yum -y update && yum -y install cyrus-sasl-gssapi socat perl-Env openldap openldap-clients openldap-servers maven gmp-devel && \
        yum -y remove gcc && \
        find /lib64/ -maxdepth 1 -type f  -printf '%f\n' > /sys_so_list && \
        yum -y install sudo patch unzip && \
        yum clean all && \
        rm -rf /var/cache/yum

# Add gpadmin
RUN useradd -rm -d /home/gpadmin -s /bin/bash -g root -G wheel -p "" -u 1000 gpadmin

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

# Ship a default gpdb tarball
COPY tmp/gpdb6-centos7.tar.gz /home/gpadmin/gpdb6.tar.gz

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


