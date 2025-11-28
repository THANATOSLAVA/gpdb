#!/bin/bash

set -euo pipefail

# setup-user.bash creates an operating system user with sudo privileges if
# specified. Example usage `./setup-user.bash gpadmin true`
USERNAME="${1}"    # the name of the user to create
ENABLE_SUDO="${2}" # "true" or "false" to enable sudo privileges for the user

log_info() {
  echo -e "\e[34m[INFO]\e[0m $1"
}

log_warn() {
  echo -e "\e[33m[WARNING]\e[0m $1"
}

log_success() {
  echo -e "\e[32m[SUCCESS]\e[0m $1"
}

log_error() {
  echo -e "\e[31m[ERROR]\e[0m $1" >&2
}

determine_os() {
  local name version
  if [ -f /etc/redhat-release ]; then
    name="centos"
    version=$(sed </etc/redhat-release 's/.*release *//' | cut -f1 -d.)
  elif [ -f /etc/SuSE-release ]; then
    name="sles"
    version=$(awk -F " *= *" '$1 == "VERSION" { print $2 }' /etc/SuSE-release)
  elif grep -q ubuntu /etc/os-release; then
    name="ubuntu"
    version=$(awk -F " *= *" '$1 == "VERSION_ID" { print $2 }' /etc/os-release | tr -d \")
  else
    log_error "Could not determine operating system type"
    exit 1
  fi
  echo "${name}${version}"
}

setup_sshd() {

  # 1. FIX: Resolve PAM/sudo failures related to permissions errors on /etc/shadow.
  # it is related  'containerd' docker environment issue
  chmod 600 /etc/shadow

  test -e /etc/ssh/ssh_host_rsa_key || ssh-keygen -f /etc/ssh/ssh_host_rsa_key -N '' -t rsa
  test -e /etc/ssh/ssh_host_dsa_key || ssh-keygen -f /etc/ssh/ssh_host_dsa_key -N '' -t dsa

  # See https://gist.github.com/gasi/5691565
  sed -ri 's/UsePAM yes/UsePAM no/g' /etc/ssh/sshd_config
  # Disable password authentication so builds never hang given bad keys
  sed -ri 's/PasswordAuthentication yes/PasswordAuthentication no/g' /etc/ssh/sshd_config
  echo "AcceptEnv SUSPEND_PG_REWIND" | tee -a /etc/ssh/sshd_config

  local os="$1"
  case "$os" in
    centos7)
      test -e /etc/ssh/ssh_host_key || ssh-keygen -f /etc/ssh/ssh_host_key -N '' -t rsa1
      # Disable unsupported host key types for older centos versions
      sed -ri 's@^HostKey /etc/ssh/ssh_host_ecdsa_key$@#&@' /etc/ssh/sshd_config
      sed -ri 's@^HostKey /etc/ssh/ssh_host_ed25519_key$@#&@' /etc/ssh/sshd_config
      ;;
  esac

  if [[ "$os" == *"ubuntu"* ]]; then
    mkdir -p /var/run/sshd
    chmod 0755 /var/run/sshd
  fi

  /usr/sbin/sshd

  setup_ssh "root"
  add_ssh_keys_to_known_hosts "root"
}

create_user() {
  if id "$USERNAME" &>/dev/null; then
    log_warn "Skip creating ${USERNAME}. User already exists..."
    return 0
  fi

  /usr/sbin/useradd -G supergroup,tty "$USERNAME" -s /bin/bash

  echo -e "password\npassword" | passwd "$USERNAME"

  if [[ "$ENABLE_SUDO" == "true" ]]; then
    echo "$USERNAME ALL = NOPASSWD : ALL" >> /etc/sudoers
  fi
}

setup_ssh() {
  # Pass in user as a parameter rather than using $USERNAME since setup_sshd
  # calls this function with root user.
  local user="$1"
  local home_dir
  home_dir=$(eval echo "~${user}")

  mkdir -p "${home_dir}/.ssh"
  touch "${home_dir}/.ssh/authorized_keys" "${home_dir}/.ssh/known_hosts" "${home_dir}/.ssh/config"

  if [ ! -f "${home_dir}/.ssh/id_rsa" ]; then
    ssh-keygen -t rsa -N "" -f "${home_dir}/.ssh/id_rsa"
  fi

  cat "${home_dir}/.ssh/id_rsa.pub" >> "${home_dir}/.ssh/authorized_keys"
  chmod 0600 "${home_dir}/.ssh/authorized_keys"

  echo "SendEnv SUSPEND_PG_REWIND" | tee -a "${home_dir}/.ssh/config"
  cat << 'NOROAMING' >> "${home_dir}/.ssh/config"
Host *
  UseRoaming no
  StrictHostKeyChecking no
NOROAMING

  chown -R "${user}" "${home_dir}/.ssh"
}

add_ssh_keys_to_known_hosts() {
  # Pass in user as a parameter rather than using $USERNAME since setup_sshd
  # calls this function with root user.
  local user="$1"
  local home_dir
  home_dir=$(eval echo "~${user}")

  {
    ssh-keyscan localhost
    ssh-keyscan 0.0.0.0
    ssh-keyscan "$(hostname)"
  } >> "${home_dir}/.ssh/known_hosts"
}

setup_bashrc() {
  local home_dir
  home_dir=$(eval echo "~${USERNAME}")

  echo "export GOPATH=\$HOME/go" >> "${home_dir}/.bashrc"
  echo "export PATH=/usr/local/go/bin:\$PATH" >> "${home_dir}/.bashrc"
}

set_system_limits() {
  if [ -d /etc/security/limits.d ]; then
    cat > "/etc/security/limits.d/${USERNAME}-limits.conf" <<-EOF
		${USERNAME} soft core unlimited
		${USERNAME} soft nproc 131072
		${USERNAME} soft nofile 65536
	EOF
  fi
}

main() {
  log_info "Creating ${USERNAME} user with sudo permissions set to ${ENABLE_SUDO}"

  local os
  os=$(determine_os)
  log_info "Detected '$os' OS"

  # One time global setup
  if ! pgrep -x "sshd" >/dev/null; then
    log_info "setting up sshd..."
    setup_sshd "$os"
  fi

  if [[ "$os" == "centos7" || "$os" == "sles12"* ]]; then
    # Set the "Set-User-ID" bit of ping, or else gpinitsystem will error by following message:
    # [FATAL]:-Unknown host d6f9f630-65a3-4c98-4c03-401fbe5dd60b: ping: socket: Operation not permitted
    # This is needed in centos7, sles12sp5, but not for ubuntu18.04
    log_info "fixing ping permissions..."
    chmod u+s "$(which ping)"
  fi

  # Create supergroup if it doesn't exist
  getent group supergroup >/dev/null || groupadd supergroup

  # User specific setup
  log_info "creating user..."
  create_user

  log_info "setting up ssh..."
  setup_ssh "$USERNAME"

  log_info "adding ssh keys to /home/${USERNAME}/.ssh/known_hosts..."
  add_ssh_keys_to_known_hosts "$USERNAME"

  log_info "setting up /home/${USERNAME}/.bashrc..."
  setup_bashrc

  log_info "setting system limits..."
  set_system_limits

  log_success "Successfully created ${USERNAME} user"
}

main
