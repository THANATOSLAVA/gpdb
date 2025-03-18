FROM tds-greenplum-docker-prod-local.usw1.packages.broadcom.com/greenplum/data-gpdb-public-images/gpdb6-ubuntu18.04-test:latest

# Install cmake
ADD https://github.com/Kitware/CMake/releases/download/v3.17.2/cmake-3.17.2-Linux-x86_64.sh /

RUN apt-get update && \
        DEBIAN_FRONTEND=noninteractive apt-get install -y \
        unzip \
        sudo && \
        locale-gen en_US.utf8 && \
        apt-get clean && \
        rm -rf /var/lib/apt/lists/*

RUN mkdir -p /opt/cmake-3.17.2 && \
        sh cmake-3.17.2-Linux-x86_64.sh --prefix=/opt/cmake-3.17.2 --skip-license

RUN curl -k "https://awscli.amazonaws.com/awscli-exe-linux-x86_64.zip" -o /tmp/awscliv2.zip && \
    unzip -q /tmp/awscliv2.zip -d /tmp && \
    rm /tmp/awscliv2.zip && \
    /tmp/aws/install --update && \
    rm -rf "/tmp/aws/"

ENV PATH="/opt/cmake-3.17.2/bin:${PATH}"
