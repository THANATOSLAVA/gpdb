#!/bin/bash

apt-get update
apt-get install -y \
  bison \
  ccache \
  cmake \
  curl \
  flex \
  git-core \
  gcc \
  g++ \
  inetutils-ping \
  krb5-kdc \
  krb5-admin-server \
  libapr1-dev \
  libbz2-dev \
  libcurl4-gnutls-dev \
  libevent-dev \
  libkrb5-dev \
  libpam-dev \
  libperl-dev \
  libreadline-dev \
  libssl-dev \
  libxml2-dev \
  libyaml-dev \
  libzstd-dev \
  locales \
  net-tools \
  ninja-build \
  openssh-client \
  openssh-server \
  openssl \
  python-dev \
  python-pip \
  python-psutil \
  python-yaml \
  zlib1g-dev \
  jq \
  libical-dev

  curl -LO get.golang.org/$(uname)/go_installer && chmod +x go_installer && ./go_installer --version $(curl https://go.dev/dl/?mode=json | jq -r '.[0].version') && rm go_installer


pip install conan

