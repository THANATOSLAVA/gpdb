FROM centos:6.10

# add repo configuration for vault.centos.org
ADD gpss_src/docker/images/centos6_abi/CentOS6.10-Vault.repo /etc/yum.repos.d/

# disable base repos
RUN sed -i -E -e 's/\[(base|updates|extras)\]/[\1]\nenabled=0/' /etc/yum.repos.d/CentOS-Base.repo

# necessary packages for running gpdb
RUN yum -y install \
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
        zip \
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
ENV PATH="/opt/cmake-3.17.2/bin:${PATH}"
