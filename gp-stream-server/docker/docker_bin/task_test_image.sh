#!/bin/bash

set -ex

DOCKER_BIN_DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" >/dev/null 2>&1 && pwd )"
${DOCKER_BIN_DIR}/prepare_concourse.sh
cd ${HOME}

function fail() {
    local msg="$1"
    >&2 echo "${msg}"
    >&2 echo "Docker tests failed."
    exit 1
}

function pass() {
    echo "All docker tests passed."
}

function check_minimal_version() {
    echo "----"
    local exe="$1"
    local ver_arg="$2"
    local re="$3"
    local min_ver="$4"
    echo "Checking required version for '${exe}', minimal version is ${min_ver}..."

    local exe_path=$(command -v ${exe})
    if [ -f "${exe_path}" ]; then
        echo "The executable path is '${exe_path}'."
    else
        fail "Cannot find executable for '${exe}'."
    fi

    # Some program (e.g.: java -version) print the version info in stderr
    local ver_output=$(${exe} ${ver_arg} 2>&1)
    local ver_str=$(echo ${ver_output} | grep -Eo "${re}" | head -n1)
    local semver=( ${ver_str//./ } )
    major="${semver[0]}"
    minor="${semver[1]}"
    patch="${semver[2]}"
    if [ "$patch" = "" ];then
        patch='0'
    fi
    local semver=( ${min_ver//./ } )
    min_major="${semver[0]}"
    min_minor="${semver[1]}"
    min_patch="${semver[2]}"
    if [ "$min_patch" = "" ];then
        min_patch='0'
    fi

    echo "$ver_output"

    local err_msg="Need minimal version '${min_ver}' for program '${exe}'."
    if [ "${min_major}" -gt "${major}" ]; then
        fail "${err_msg}"
    elif [ "${min_major}" -lt "${major}" ]; then
        return
    fi

    if [ "${min_minor}" -gt "${minor}" ]; then
        fail "${err_msg}"
    elif [ "${min_minor}" -lt "${minor}" ]; then
        return
    fi

    if [ "${patch}" -ge "${min_patch}" ]; then
        return
    else
        fail "${err_msg}"
    fi
}

function check_bash() {
    echo "----"
    local var_name=$1
    echo "Checking '/bin/sh' is bash  ..."
    local out="$(readlink -f /bin/sh)"

    if [[ ${out} =~ .*bash.* ]]; then
        echo "'${var_name}' has been set to '${val}'."
    else
        fail "'/bin/sh' links to '${out}'. We want 'bash'!!!"
    fi
}

function check_var() {
    echo "----"
    local var_name=$1
    echo "Checking environment variable '${var_name}'..."
    eval local val=\$$var_name
    if [ -z $val ]; then
        fail "'${var_name}' has not been set in the docker."
    else
        echo "'${var_name}' has been set to '${val}'."
    fi
}

function check_var_empty() {
    echo "----"
    local var_name=$1
    echo "Checking environment variable '${var_name}' which should be empty..."
    eval local val=\$$var_name
    if [ "$val" == "" ]; then
        echo "'${var_name}' is empty."
    else
        fail "'${var_name}' should not be set in the docker, but it has value '${val}'."
    fi
}

function check_so() {
    echo "----"
    local so_file_name=$1
    echo "Checking so file ${so_file_name}..."
    if [ -f /usr/lib/${so_file_name} ]; then
        echo "Found  /usr/lib/${so_file_name}..."
    elif [ -f /usr/lib64/${so_file_name} ]; then
        echo "Found  /usr/lib64/${so_file_name}..."
    elif [ -f /usr/lib//x86_64-linux-gnu/${so_file_name} ]; then
        echo "Found  /usr/lib//x86_64-linux-gnu/${so_file_name}..."
    else
        fail "'${so_file_name}' cannot be found."
    fi
}

function check_sys_so_list() {
    echo "----"
    echo "Checking so files list has been created in '/sys_so_list'"
    if [ ! -f "/sys_so_list" ]; then
        fail "'/sys_so_list' cannot be found."
    fi
}

function check_gpadmin() {
    echo "----"
    echo "Checking user 'gpadmin'..."
    local u=$(whoami)
    if [ "$u" != "gpadmin" ]; then
        fail "The current user '$USER' is not gpadmin."
    fi
    echo "Checking if gpadmin has sudo permission..."
    # Without setting the password empty for gpadmin, the test may get stuck here.
    sudo touch /gpadmin_test && sudo rm /gpadmin_test
}

function check_confluent() {
    echo "----"
    echo "Checking confluent services..."
    echo "Trying to start confluent..."
    # Try to deploy gpdb
    local script_dir="$( cd "$( dirname "${BASH_SOURCE[0]}" )" >/dev/null 2>&1 && pwd )"
    ${script_dir}/deploy_confluent.sh
    # Try to create a topic
    kafka-topics --zookeeper localhost:2181 --create --topic test --partitions 1 --replication-factor 1
}

function check_openssh() {
    echo "----"
    echo "Checking sshd..."
    if [ ! -f "/usr/sbin/sshd" ] && [ ! -f "/usr/local/sbin/sshd" ]; then
        fail "Cannot find '/usr/sbin/sshd' or '/usr/local/sbin/sshd'."
    fi

    if [ -f /etc/redhat-release ]; then
        if grep -q "CentOS release 6" /etc/redhat-release; then
            sudo /usr/local/sbin/sshd
        else
            sudo /usr/sbin/sshd
        fi
    else
        sudo /usr/sbin/sshd
    fi
        
    echo "Checking PasswordAuthentication is disabled..."
    sudo cat /etc/ssh/sshd_config  | grep "^PasswordAuthentication no" || \
        fail "PasswordAuthentication no is not set in '/etc/ssh/sshd_config."
}

function check_pkg() {
    echo "----"
    echo "Checking pkgconfig with '$1' ..."
    if ! pkg-config --modversion "$1"; then
        fail "Missing .pc file for '$1'"
    fi
}

function check_default_gpdb() {
    echo "----"
    if [ "${GPDB_BIN_PATH}" == "" ]; then
        fail "Please set 'GPDB_BIN_PATH' before testing."
    fi
    echo "Checking default ${GPDB_BIN_PATH} deployment..."

    # Check vars set in the Dockerfile
    check_var GPDB_PREFIX
    check_var PGPORT
    check_var MASTER_DATA_DIRECTORY
    check_var MASTER_BASE_DIR
    check_var SEGMENT_BASE_DIR

    # Try to deploy gpdb
    local script_dir="$( cd "$( dirname "${BASH_SOURCE[0]}" )" >/dev/null 2>&1 && pwd )"
    /home/gpadmin/gpss_src/docker/docker_bin/deploy_gpdb.sh

    # Test the deployment succeed
    if [ -f "$MASTER_DATA_DIRECTORY/pg_hba.conf" ]; then
        echo "'MASTER_DATA_DIRECTORY' has been set to '${MASTER_DATA_DIRECTORY}'."
    else
        fail "'MASTER_DATA_DIRECTORY' is not correct. (${MASTER_DATA_DIRECTORY})"
    fi
    # source is needed by gpdb5 only since it stupidly ship krb5 so files.
    source ${GPDB_PREFIX}/greenplum_path.sh
    echo "Checking login locally with gpadmin..."
    # Test normal login
    ${GPDB_PREFIX}/bin/psql -l -p $PGPORT
    echo "Checking login with a username and password..."
    PGPASSWORD=test123 psql -l -U testpass -h 127.0.0.1 postgres
    echo "Checking login with kerberos account..."
    # Test with kerberos authentication
    # See https://gp-docs-cn.github.io/docs/admin_guide/kerberos.html
    ${GPDB_PREFIX}/bin/psql postgres -c 'CREATE ROLE "gpss/localhost@GPDF.CI" SUPERUSER LOGIN;'
    ${GPDB_PREFIX}/bin/psql -U "gpss/localhost@GPDF.CI" -h localhost -l
    # Test pgbouncer
    echo "Checking login with pgbouncer..."
    # FIXME: The current GPDB7 doesn't ship pgbouncer
    if [ -f "${GPDB_PREFIX}/bin/pgbouncer" ]; then
        # Start pgbouncer daemon
        ${GPDB_PREFIX}/bin/pgbouncer /tmp/pgbouncer.ini -d
        ${GPDB_PREFIX}/bin/psql -l -p 15433
    else
        echo "pgbouncer is not included in the gpdb release. skip."
        return
    fi
    echo "Checking SSL is enabled on server"
    SSLON=$(psql -h 127.0.0.1 -c "show ssl" -t postgres)
    if [ ${SSLON} = 'on' ]; then
        echo "SSL is enabled"
    else
        fail "SSL is not enabled"
    fi
}

function check_kerberos() {
    echo "----"
    echo "Checking kerberos deployment..."
    local script_dir="$( cd "$( dirname "${BASH_SOURCE[0]}" )" >/dev/null 2>&1 && pwd )"
    sudo ${script_dir}/deploy_kerberos.sh
}

echo "\$PATH:"
echo $PATH
echo "----"
check_bash
# CC needs to be set to cmake use the right version of gcc
check_var CC
# LD_LIBRARY_PATH should not be set to make sure it doesn't pollute the so finding
# path which may cause a difference between the test and the end user's environment.
check_var_empty LD_LIBRARY_PATH
check_gpadmin
check_so libsasl2.so
check_so liblzma.so
check_sys_so_list
check_minimal_version "${CC}" "--version" "([0-9]+\.[0-9]+\.[0-9]+)" 6.4.0
check_minimal_version "cmake" "--version" "([0-9]+\.[0-9]+\.[0-9]+)" 3.17.0
check_minimal_version "patch" "--version" "([0-9]+\.[0-9]+)" 2.6.0
check_minimal_version "java" "-version" "([0-9]+\.[0-9]+\.[0-9]+)" 1.8.0
check_minimal_version "go" "version" "([0-9]+\.[0-9]+\.[0-9]+)" 1.19.1
check_minimal_version "ginkgo" "version" "([0-9]+\.[0-9]+\.[0-9]+)" 1.11.0
check_minimal_version "pkg-config" "--version" "([0-9]+\.[0-9]+\.[0-9]+)" 0.23.0
check_pkg libsasl2
check_openssh
check_kerberos
#check_confluent
check_default_gpdb
pass

