#!/bin/bash -l

set -eox pipefail
export HOME_DIR=$PWD
CWDIR=$HOME_DIR/gpdb_src/concourse/scripts/
source "${CWDIR}/common.bash"

function gen_env(){
  cat > /opt/run_test.sh <<-EOF
		trap look4diffs ERR

		function look4diffs() {

		    diff_files=\`find .. -name regression.diffs\`

		    for diff_file in \${diff_files}; do
			if [ -f "\${diff_file}" ]; then
			    cat <<-FEOF

						======================================================================
						DIFF FILE: \${diff_file}
						----------------------------------------------------------------------

						\$(cat "\${diff_file}")

					FEOF
			fi
		    done
		    exit 1
		}
		source /usr/local/greenplum-db-devel/greenplum_path.sh
		source /opt/gcc_env.sh
		cd "\${1}/gpdb_src"
		source gpAux/gpdemo/gpdemo-env.sh
		make ${MAKE_TEST_COMMAND}
	EOF

	chmod a+x /opt/run_test.sh
}

function setup_gpadmin_user() {
    ./gpdb_src/concourse/scripts/setup_gpadmin_user.bash "$TEST_OS"
}

function setup_cluster() {
    export TEST_OS=centos

    time configure
    time install_gpdb
    time setup_gpadmin_user
    time make_cluster
    #time gen_env
    #time run_test
}

function test_formatter() {
    gpss_src/concourse/compile_protobuf.bash
    su - gpadmin -c gpss_src/concourse/run_test.bash
    echo $PWD
}

function _main() {
    setup_cluster
    test_formatter
    
    exit 1
}

_main "$@"
