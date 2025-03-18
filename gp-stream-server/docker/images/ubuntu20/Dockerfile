FROM ubuntu:20.04


RUN apt-get update && \
        DEBIAN_FRONTEND=noninteractive apt-get install -y \
        bison \
        file \
        flex \
        git \
        libyaml-0-2 \
        inetutils-ping \
        iproute2 \
        krb5-admin-server \
        krb5-kdc \
        krb5-user \
        locales \
        less \
        libaprutil1-dev \
        libbz2-dev \
        libc6-dev \
        libcurl4-openssl-dev \
        libipc-run-perl \
        libkrb5-dev \
        libssl-dev \
        make \
        net-tools \
        openjdk-8-jdk-headless \
        openssh-client \
        openssh-server \
        openssl \
        libreadline-dev \
        rsync \
        unzip \
        curl \
        vim-tiny \
        wget \
        zip \
        zlib1g-dev \
        sudo \
        g++ \
        liblzma-dev \
        pkg-config \
        python2.7-dev \
        libsasl2-dev \
        socat \
        slapd \
        ldap-utils \
        maven \
        libgmp-dev \
        libsasl2-modules-gssapi-mit && \
        locale-gen en_US.utf8 && \
        apt-get clean && \
        rm -rf /var/lib/apt/lists/*

RUN find /usr/lib/x86_64-linux-gnu -maxdepth 1 -type f  -printf '%f\n' > /sys_so_list

# Set the default /usr/bin/python to python2.7
RUN update-alternatives --install /usr/bin/python python /usr/bin/python2.7 1

# The default 'dash' always has troubles with our sripts.
RUN rm /bin/sh && ln -s /bin/bash /bin/sh

# Add gpadmin
RUN useradd -rm -d /home/gpadmin -s /bin/bash -g root -G sudo -p "" -u 1000 gpadmin && \
    echo "gpadmin ALL=(ALL) NOPASSWD: ALL" >> /etc/sudoers

# Copy MUSL Library .so files
COPY --from=gpss-build /lib/libc.musl-x86_64.so.1 /lib/libc.musl-x86_64.so.1
COPY --from=gpss-build /lib/ld-musl-x86_64.so.1 /lib/ld-musl-x86_64.so.1

# Install go
RUN rm -rf /usr/local/go
COPY --from=gpss-build /usr/local/go /usr/local/go
ENV PATH="/usr/local/go/bin:/home/gpadmin/go/bin:${PATH}"

# Install cmake
COPY --from=gpss-build /opt/cmake-3.17.2 /opt/cmake-3.17.2
ENV PATH="/opt/cmake-3.17.2/bin:${PATH}"

# Install confluent
COPY --from=gpss-build /opt/confluent-5.0.3 /opt/confluent-5.0.3
ENV CONFLUENT_HOME=/opt/confluent-5.0.3
ENV PATH="/opt/confluent-5.0.3/bin:/home/gpadmin/go/bin:${PATH}"

# Ship a default gpdb tarball
COPY tmp/gpdb6-ubuntu20.tar.gz /home/gpadmin/gpdb6.tar.gz

# Setup ssh
RUN test -e /etc/ssh/ssh_host_rsa_key || ssh-keygen -f /etc/ssh/ssh_host_rsa_key -N '' -t rsa && \
    # Disable password authentication so builds never hang given bad keys \
    echo PasswordAuthentication no >> /etc/ssh/sshd_config && \
    mkdir -p /run/sshd

RUN curl -k "https://awscli.amazonaws.com/awscli-exe-linux-x86_64.zip" -o /tmp/awscliv2.zip && \
    unzip -q /tmp/awscliv2.zip -d /tmp && \
    rm /tmp/awscliv2.zip && \
    /tmp/aws/install --update && \
    rm -rf "/tmp/aws/"

COPY tmp/install_rabbitmq.sh /
RUN /install_rabbitmq.sh && rm /install_rabbitmq.sh

# Install etcd
COPY --from=gpss-build /usr/local/etcd/ /usr/local/etcd/
ENV PATH="/usr/local/etcd/bin:${PATH}"

RUN \
        mkdir -p /home/gpadmin/gpss_src && \
        mkdir -p /home/gpadmin/go && \
        chown -R gpadmin /home/gpadmin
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

# For some reasons, ubuntu doesn't retain the PATH when running su
RUN echo "export PATH=${PATH}:\$PATH" >> /home/gpadmin/.bashrc

USER gpadmin
WORKDIR /home/gpadmin
ENTRYPOINT /bin/bash
