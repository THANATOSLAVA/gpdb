FROM tds-greenplum-docker-prod-local.usw1.packages.broadcom.com/greenplum/data-gpdb-public-images/gpdb6-centos7-test:latest

# necessary packages for running gpdb
RUN sed -i 's/mirror.centos.org/vault.centos.org/g' /etc/yum.repos.d/*.repo &&  \
    sed -i 's/^#.*baseurl=http/baseurl=http/g' /etc/yum.repos.d/*.repo && \
    sed -i '/mirrorlist=http:\/\/mirrorlist.centos.org/d' /etc/yum.repos.d/*.repo && \
    yum -y install \
        openssh-server \
        openssh-clients \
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
        libcom_err-devel \
        libevent \
        libkadm5 \
        libselinux-devel \
        libsepol-devel \
        libyaml \
        xz-compat-libs \
        zip  \
        unzip \
        sudo \
        socat \
        openldap \
        openldap-clients \
        openldap-servers && \
        yum clean all

RUN chmod u+s /bin/ping

# Install cmake
ADD https://github.com/Kitware/CMake/releases/download/v3.17.2/cmake-3.17.2-Linux-x86_64.sh /
RUN mkdir -p /opt/cmake-3.17.2 && \
        sh cmake-3.17.2-Linux-x86_64.sh --prefix=/opt/cmake-3.17.2 --skip-license

RUN curl -k "https://awscli.amazonaws.com/awscli-exe-linux-x86_64.zip" -o /tmp/awscliv2.zip && \
    unzip -q /tmp/awscliv2.zip -d /tmp && \
    rm /tmp/awscliv2.zip && \
    /tmp/aws/install --update && \
    rm -rf "/tmp/aws/"

ENV PATH="/opt/cmake-3.17.2/bin:${PATH}"
