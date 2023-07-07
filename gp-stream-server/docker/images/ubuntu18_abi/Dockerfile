FROM ubuntu:18.04

# Install necessary packages for gpdb
RUN apt-get update && \
    DEBIAN_FRONTEND=noninteractive apt-get install -y \
        openssh-server \
        openssh-client \
        perl \
        make \
        git \
        libyaml-0-2 \
        libapr1 \
        libaprutil1 \
        krb5-multidev \
        iproute2 \
        libatm1 \
        libcurl4 \
        libelf1 \
        libevent-2.1-6 \
        libmnl0 \
        libpopt0 \
        libxtables12 \
        net-tools \
        rsync \
        unzip \
        zip \
        inetutils-ping \
        locales \
        fakeroot \
        socat \
        slapd \
        ldap-utils \
        curl && \
    apt-get clean && \
    rm -rf /var/lib/apt/lists/* /tmp/* /var/tmp/*

# Install cmake
ADD https://github.com/Kitware/CMake/releases/download/v3.17.2/cmake-3.17.2-Linux-x86_64.sh /
RUN mkdir -p /opt/cmake-3.17.2 && \
        sh cmake-3.17.2-Linux-x86_64.sh --prefix=/opt/cmake-3.17.2 --skip-license
ENV PATH="/opt/cmake-3.17.2/bin:${PATH}"
