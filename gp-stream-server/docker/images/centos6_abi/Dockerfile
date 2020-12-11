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
        zip && \
        yum clean all

RUN chmod u+s /bin/ping
