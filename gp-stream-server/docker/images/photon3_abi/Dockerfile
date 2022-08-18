FROM photon:3.0

RUN yum -y install \
        shadow-tools \
        apr \
        bash \
        build-essential \
        bzip2-libs \
        coreutils \
        curl-libs \
        cyrus-sasl \
        e2fsprogs-libs \
        findutils \
        gawk \
        gdbm \
        glibc-iconv \
        grep \
        gzip \
        iproute2 \
        iputils \
        krb5 \
        less \
        libevent \
        libgcc \
        libssh2 \
        libstdc++ \
        libxml2 \
        libyaml \
        ncurses-libs \
        net-tools \
        openldap \
        openssh-clients \
        openssh-server \
        openssl \
        perl \
        procps-ng \
        readline  \
        rpm-build \
        rsync \
        sed \
        sqlite-libs \
        tar \
        util-linux \
        util-linux-libs \
        which \
        zip \
        zlib \
        socat && \
        yum clean all

RUN chmod u+s /bin/ping

# Install cmake
ADD https://github.com/Kitware/CMake/releases/download/v3.17.2/cmake-3.17.2-Linux-x86_64.sh /
RUN mkdir -p /opt/cmake-3.17.2 && \
        sh cmake-3.17.2-Linux-x86_64.sh --prefix=/opt/cmake-3.17.2 --skip-license
ENV PATH="/opt/cmake-3.17.2/bin:${PATH}"
