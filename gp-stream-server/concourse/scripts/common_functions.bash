#!/bin/bash

function install_golang() {
    GOLANG_RELEASE=go1.13.1.linux-amd64.tar.gz
    curl https://dl.google.com/go/${GOLANG_RELEASE} -o ${GOLANG_RELEASE}
    tar xf ${GOLANG_RELEASE}
    cp -rf go/* /usr/local
    export PATH=/usr/local/bin:$PATH
}

setup_ssh_for_user() {
    local user="${1}"
    local home_dir
    home_dir=$(eval echo "~${user}")

    mkdir -p "${home_dir}/.ssh"
    touch "${home_dir}/.ssh/authorized_keys" "${home_dir}/.ssh/known_hosts" "${home_dir}/.ssh/config"
    if [ ! -f "${home_dir}/.ssh/id_rsa" ]; then
      ssh-keygen -t rsa -N "" -f "${home_dir}/.ssh/id_rsa"
    fi
    cat "${home_dir}/.ssh/id_rsa.pub" >> "${home_dir}/.ssh/authorized_keys"
    chmod 0600 "${home_dir}/.ssh/authorized_keys"
    cat << 'NOROAMING' >> "${home_dir}/.ssh/config"
Host *
  UseRoaming no
NOROAMING
    chown -R "${user}" "${home_dir}/.ssh"
}

ssh_keyscan_for_user() {
    local user="${1}"
    local home_dir
    home_dir=$(eval echo "~${user}")

    {
      ssh-keyscan localhost
      ssh-keyscan 0.0.0.0
      ssh-keyscan `hostname`
    } >> "${home_dir}/.ssh/known_hosts"
}

set_limits() {
    # Currently same as what's recommended in install guide
    if [ -d /etc/security/limits.d ]; then
      cat > /etc/security/limits.d/gpadmin-limits.conf <<-EOF
		gpadmin soft core unlimited
		gpadmin soft nproc 131072
		gpadmin soft nofile 65536
EOF
    fi
    # Print now effective limits for gpadmin
    su gpadmin -c 'ulimit -a'
}

create_gpadmin_if_not_existing() {
    gpadmin_exists=`id gpadmin > /dev/null 2>&1;echo $?`
    if [ "0" -eq "$gpadmin_exists" ]; then
        echo "gpadmin user already exists, skipping creating again."
    else
        eval "$*"
        if [ ! -d /home/gpadmin ]; then
          mkdir -p /home/gpadmin
        fi
        chown -R gpadmin:supergroup /home/gpadmin
    fi
}

setup_gpadmin_user() {
    groupadd supergroup
    case "$TEST_OS" in
        centos|photon)
            user_add_cmd="/usr/sbin/useradd -G supergroup,tty gpadmin"
            create_gpadmin_if_not_existing ${user_add_cmd}
            ;;
        ubuntu)
            # -k '' with an empty arg is needed to tell useradd not create default bashrc.
            user_add_cmd="/usr/sbin/useradd  -m -k '' -G supergroup,tty gpadmin -s /bin/bash"
            create_gpadmin_if_not_existing ${user_add_cmd}
            ;;
        *) echo "Unknown OS: $TEST_OS"; exit 1 ;;
    esac
    echo -e "password\npassword" | passwd gpadmin
    setup_ssh_for_user gpadmin
    set_limits
}

setup_sshd() {
    if [ ! "$TEST_OS" = 'ubuntu' ] && [ ! "$TEST_OS" = 'photon' ] && [ ! "$TARGET_OS" = 'rhel8' ]; then
      test -e /etc/ssh/ssh_host_key || ssh-keygen -f /etc/ssh/ssh_host_key -N '' -t rsa1
    fi
    test -e /etc/ssh/ssh_host_rsa_key || ssh-keygen -f /etc/ssh/ssh_host_rsa_key -N '' -t rsa
    test -e /etc/ssh/ssh_host_dsa_key || ssh-keygen -f /etc/ssh/ssh_host_dsa_key -N '' -t dsa

    # For Centos 7, disable looking for host key types that older Centos versions don't support.
    sed -ri 's@^HostKey /etc/ssh/ssh_host_ecdsa_key$@#&@' /etc/ssh/sshd_config
    sed -ri 's@^HostKey /etc/ssh/ssh_host_ed25519_key$@#&@' /etc/ssh/sshd_config

    # See https://gist.github.com/gasi/5691565
    sed -ri 's/UsePAM yes/UsePAM no/g' /etc/ssh/sshd_config
    # Disable password authentication so builds never hang given bad keys
    sed -ri 's/PasswordAuthentication yes/PasswordAuthentication no/g' /etc/ssh/sshd_config

    setup_ssh_for_user root

    if [ "$TEST_OS" = 'ubuntu' ]; then
      mkdir -p /var/run/sshd
      chmod 0755 /var/run/sshd
    fi

    /usr/sbin/sshd

    ssh_keyscan_for_user root
    ssh_keyscan_for_user gpadmin
}

# This might no longer be necessary, as the centos7 base image has been updated
# with ping's setcap set properly, although it would need to be verified to work
# for other OSs used by Concourse.
# https://github.com/Pivotal-DataFabric/toolsmiths-images/pull/27
workaround_before_concourse_stops_stripping_suid_bits() {
    if [[ ${TARGET_OS} =~ centos.* ]]; then
        chmod u+s /bin/ping
    fi
}




# git 1.9.x+ required for git-lfs
install_git_from_source() {
  local version="2.16.1"
  local hash="sha512/09e30ada7bcf41f78f15784908062c10162d58d2fd7a68ad27e42fd49dc37eb0e82c19ad21db31034a189a8cdd009013a29f943e1ae5d5ab5688c913d2a4d42a"
  local build_directory
  build_directory=$(mktemp -d)
  pushd "$build_directory" || return 1
    # Use a mirror that doesn't require TLSv1.2: CentOS 5's openssl doesn't support it.
    # Without that restriction, we would rather use the canonical https URL:
    #curl_file "https://www.kernel.org/pub/software/scm/git/git-${version}.tar.gz" "git-${version}.tar.gz"
    #wget command is more clear
    wget "https://src.fedoraproject.org/repo/pkgs/git/git-${version}.tar.xz/${hash}/git-${version}.tar.xz" -O "git-${version}.tar.xz" || return 1
    xz -d "git-${version}.tar.xz" # Centos 5's tar can't handle xz
    _build_from_tar "git-${version}.tar" "git-${version}" || return 1
  popd || return 1
  rm -rf "${build_directory}" || return 1
}

_build_from_tar() {
  local tarball
  local extract_and_build_directory
  tarball="${1}"
  extract_and_build_directory="${2}"
  NUMBER_OF_CORES=$(grep -c 'core id' /proc/cpuinfo)
  tar -xf "${tarball}" || return 1
  pushd "${extract_and_build_directory}" || return 1
    ./configure --prefix=/usr || return 1
    make -j"$NUMBER_OF_CORES" || return 1
    make install || return 1
  popd || return 1
}

install_git() {
    ## ubuntu git version is the 2.x, no need to update
    if [[ ${TARGET_OS} == centos* ]]; then
        yum install -y gettext-devel
        install_git_from_source
    fi
}

# Retries a command on failure.
# $1 - the max number of attempts
# $2... - the command to run
retry() {
    local -r -i max_attempts="$1"; shift
    local -r cmd="$@"
    local -i attempt_num=1

    until $cmd
    do
        if (( attempt_num == max_attempts ))
        then
            echo "Attempt $attempt_num failed and there are no more attempts left!"
            # return more meaningful value?
            return 1
        else
            echo "Attempt $attempt_num failed! Trying again in $attempt_num seconds..."
            sleep $(( attempt_num++ ))
        fi
    done
}

function install_java8() {
    if [[ $TARGET_OS == centos* ]]; then
        yum -y install java-1.8.0-openjdk
        if [ $TARGET_OS == "centos6" ]; then
            export JAVA_HOME=/usr/lib/jvm/jre-1.8.0-openjdk.x86_64
            export PATH=/usr/lib/jvm/jre-1.8.0-openjdk.x86_64/bin:$PATH
        elif [ $TARGET_OS == "centos7" ]; then
            export JAVA_HOME=/usr/lib/jvm/jre-1.8.0-openjdk
            export PATH=/usr/lib/jvm/jre-1.8.0-openjdk/bin:$PATH
        fi
    elif [[ $TARGET_OS == ubuntu18 ]]; then
        apt install -y openjdk-8-jdk
    fi
}

function install_cmake() {
    cd $HOME_DIR
    tar -xf cmake_binary/cmake-3.17.1-Linux-x86_64.tar.gz
    export PATH=$HOME_DIR/cmake-3.17.1-Linux-x86_64/bin:$PATH
}
