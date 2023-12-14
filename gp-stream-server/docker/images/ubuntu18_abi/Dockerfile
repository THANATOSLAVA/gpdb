FROM gcr.io/data-gpdb-public-images/gpdb6-ubuntu18.04-test:latest

# Install cmake
ADD https://github.com/Kitware/CMake/releases/download/v3.17.2/cmake-3.17.2-Linux-x86_64.sh /
RUN mkdir -p /opt/cmake-3.17.2 && \
        sh cmake-3.17.2-Linux-x86_64.sh --prefix=/opt/cmake-3.17.2 --skip-license
ENV PATH="/opt/cmake-3.17.2/bin:${PATH}"
