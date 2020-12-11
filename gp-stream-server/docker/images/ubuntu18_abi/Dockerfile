FROM ubuntu:18.04

# Install necessary packages for gpdb
RUN apt-get update && \
    apt-get install -y \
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
        curl && \
    apt-get clean && \
    rm -rf /var/lib/apt/lists/* /tmp/* /var/tmp/*
