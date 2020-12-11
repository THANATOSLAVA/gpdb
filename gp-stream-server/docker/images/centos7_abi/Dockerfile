FROM centos:7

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
