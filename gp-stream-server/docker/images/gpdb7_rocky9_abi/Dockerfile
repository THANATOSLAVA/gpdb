FROM tds-greenplum-docker-prod-local.usw1.packages.broadcom.com/greenplum/data-gpdb-public-images/gpdb6-rocky9-build:latest

# necessary packages for running gpdb
RUN dnf -y install epel-release && \
        dnf -y --enablerepo=crb install \
        openssh-server \
        openssh-clients \
        passwd \
        perl \
        perl-Env \
        perl-Data-Dumper \
        make \
        net-tools \
        iproute \
        less \
        which \
        git \
        apr \
        apr-util \
        keyutils-libs-devel \
        krb5-devel \
        krb5-workstation \
        hostname \
        diffutils \
        glibc-langpack-en \
        libcom_err-devel \
        libevent \
        libkadm5 \
        libselinux-devel \
        libsepol-devel \
        libyaml \
        python3-pip \
        libuv \
        zip  \
        unzip  \
        sudo \
        iputils \
        socat \
        openldap \
        openldap-clients \
        openldap-servers && \
        dnf clean all

RUN chmod u+s /bin/ping

# Install cmake
ADD https://github.com/Kitware/CMake/releases/download/v3.17.2/cmake-3.17.2-Linux-x86_64.sh /
RUN mkdir -p /opt/cmake-3.17.2 && \
        sh cmake-3.17.2-Linux-x86_64.sh --prefix=/opt/cmake-3.17.2 --skip-license
RUN pip install psycopg2-binary

RUN curl -k "https://awscli.amazonaws.com/awscli-exe-linux-x86_64.zip" -o /tmp/awscliv2.zip && \
    unzip -q /tmp/awscliv2.zip -d /tmp && \
    rm /tmp/awscliv2.zip && \
    /tmp/aws/install --update && \
    rm -rf "/tmp/aws/"

ENV PATH="/opt/cmake-3.17.2/bin:${PATH}"
