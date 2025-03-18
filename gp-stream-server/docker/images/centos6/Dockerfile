# Use gpdb6-centos6-test for both gpdb6.
FROM tds-greenplum-docker-prod-local.usw1.packages.broadcom.com/greenplum/data-gpdb-public-images/gpdb6-centos6-test:latest

# Install necessary packags and export a so file list
# The sys_so_list is useful for checking non-existing so in user's env is not accidentally
# linked in our release.
# Notice that the build time dependencies should be installed after sys_so_list creation.
# The system gcc4 has be removed to avoid libstdc++ confusion. When running avro_format_tester,
# the avro_datagen was linked with gcc6 libstdc++.so, but the system lib64 is at the first of
# LD_LIBRARY_PATH.
# libevent and libevent2 are both installed to support different pgbouncer versions.
RUN rm -rf /etc/yum.repos.d/*
COPY images/centos6/*.repo /etc/yum.repos.d/
RUN yum -y update && yum -y install cyrus-sasl-gssapi xz-devel socat openldap openldap-clients openldap-servers gmp-devel gettext && \
        yum -y remove gcc git && \
        find /lib64/ -maxdepth 1 -type f  -printf '%f\n' > /sys_so_list && \
        yum -y install sudo patch rpm-build unzip && \
        yum clean all && \
        rm -rf /var/cache/yum

# Add gpadmin
RUN useradd -rm -d /home/gpadmin -s /bin/bash -g root -G wheel -p "" -u 1000 gpadmin && \
    echo '%wheel        ALL=(ALL)       NOPASSWD: ALL' >> /etc/sudoers && \
    # Needed for centos6, otherwise cannot use 'su' to switch user \
    sed -ri 's/1024/4096/' /etc/security/limits.d/90-nproc.conf

# Install cmake
COPY --from=gpss-build /opt/cmake-3.17.2 /opt/cmake-3.17.2
ENV PATH="/opt/cmake-3.17.2/bin:${PATH}"

# Copy MUSL Library .so files
COPY --from=gpss-build /lib/libc.musl-x86_64.so.1 /lib/libc.musl-x86_64.so.1
COPY --from=gpss-build /lib/ld-musl-x86_64.so.1 /lib/ld-musl-x86_64.so.1

# update OpenSSH for centos6
COPY --from=gpss-build /opt/git-2.36.0 /home/gpadmin/git
COPY --from=gpss-build /opt/openssh-8.9p1 /home/gpadmin/openssh
RUN cd /home/gpadmin/openssh && \ 
    ./configure && \
    make && \
    make install

RUN cd /home/gpadmin/git && \
    make configure && \
    ./configure --prefix=/usr/local --without-tcltk --without-python && \
    make all && \
    make install
ENV PATH="/usr/local/bin:/usr/local/sbin:${PATH}"

# Install go
RUN rm -rf /usr/local/go
COPY --from=gpss-build /usr/local/go /usr/local/go
ENV PATH="/usr/local/go/bin:/home/gpadmin/go/bin:${PATH}"

# Install confluent
COPY --from=gpss-build /opt/confluent-5.0.3 /opt/confluent-5.0.3
ENV CONFLUENT_HOME=/opt/confluent-5.0.3
ENV PATH="/opt/confluent-5.0.3/bin:/home/gpadmin/go/bin:${PATH}"

# Ship a default gpdb tarball
COPY tmp/gpdb6-centos6.tar.gz /home/gpadmin/gpdb6.tar.gz

# Setup ssh
RUN test -e /etc/ssh/ssh_host_rsa_key || ssh-keygen -f /etc/ssh/ssh_host_rsa_key -N '' -t rsa &&\
    # Disable password authentication so builds never hang given bad keys \
    sed -ri 's/PasswordAuthentication yes/PasswordAuthentication no/g' /etc/ssh/sshd_config

RUN \
        mkdir -p /home/gpadmin/gpss_src && \
        mkdir -p /home/gpadmin/go && \
        chown -R gpadmin /home/gpadmin
VOLUME ["/home/gpadmin/gpss_src", "/home/gpadmin/go"]

# libsasl2 for centos6 doesn't have pkgconfig, just create one.
RUN echo $'libdir = /usr/lib64\n\
Name: Cyrus SASL\n\
Description: Cyrus SASL implementation\n\
URL: http://www.cyrussasl.org/\n\
Version: 2.0.23\n\
Cflags: -I${libdir}/include\n\
Libs: -L${libdir} -lsasl2 -lrt\n\
Libs.private:  -ldl -lresolv -lcrypt\n'\
>> /usr/lib64/pkgconfig/libsasl2.pc

# Dirty hack for the issue described in gssapi@v0.0.0-20190813095309-58507edf9144/name.go
# The krb5-devel is too old on the centos6 which fails the go build.
# It's a pointer, at the ABI level the typing doesn't matter,
RUN sed -ri 's/gss_name_struct gss_const_name_t/gss_name_struct *gss_const_name_t/g' /usr/include/gssapi/gssapi.h

# Work around the LD_LIBRARY_PATH and kerberos utilities
COPY tmp/fix_ld_kerberos.sh /
RUN /fix_ld_kerberos.sh && rm /fix_ld_kerberos.sh

COPY tmp/install_rabbitmq.sh /
RUN /install_rabbitmq.sh && rm /install_rabbitmq.sh

# Install etcd
COPY --from=gpss-build /usr/local/etcd/ /usr/local/etcd/
ENV PATH="/usr/local/etcd/bin:${PATH}"

RUN echo $'wget https://archive.apache.org/dist/maven/maven-3/3.9.4/binaries/apache-maven-3.9.4-bin.tar.gz -O /tmp/apache-maven-3.9.4-bin.tar.gz --no-check-certificate\n\
sudo tar xzf /tmp/apache-maven-3.9.4-bin.tar.gz -C /usr/local\n\
sudo ln -s /usr/local/apache-maven-3.9.4/bin/mvn /bin/\n'\
>> /install_maven_cnetos6.sh
RUN chmod +x /install_maven_cnetos6.sh
RUN /install_maven_cnetos6.sh && rm /install_maven_cnetos6.sh

#update ld version to protect 
COPY tmp/update_ld_version.sh /
RUN /update_ld_version.sh && rm /update_ld_version.sh

RUN yum install -y  nss curl && \
    yum install -y --enablerepo=ius python36u python36u-libs python36u-pip && \
    ln -s /usr/bin/python3.6 /usr/bin/python3 && \
    ln -s /usr/bin/pip3.6 /usr/bin/pip3 && \
    pip3 install --trusted-host pypi.org --trusted-host pypi.python.org --trusted-host files.pythonhosted.org awscli && \
    echo "# PATH for AWS CLI" >> ~/.bashrc && \
    echo "export PATH=~/.local/bin:$PATH" >> ~/.bashrc && \
    source ~/.bashrc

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
        LD_LIBRARY_PATH= \
        PATH=/opt/binutils-2.27/build/bin:$PATH

USER gpadmin
WORKDIR /home/gpadmin
ENTRYPOINT /bin/bash

