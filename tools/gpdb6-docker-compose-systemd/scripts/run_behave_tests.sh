#! /bin/bash

set -ex

cat >~/gpdb-env.sh <<'EOF'
  source /usr/local/greenplum-db/greenplum_path.sh
  export MASTER_DATA_DIRECTORY=/data/gpdata/coordinator/gpseg-1
  export COORDINATOR_DATA_DIRECTORY=/data/gpdata/coordinator/gpseg-1
  export PGPORT=5432
#  export PGDATABASE=gptest

  alias cdd='cd \$MASTER_DATA_DIRECTORY'
  # pip installs are done using --user, so are in ~/.local/bin which
  # is not in the default path over ssh
  export PATH=~/.local/bin:${PATH}
EOF
source ~/gpdb-env.sh

if gpstate >/dev/null 2>&1; then
	createdb gptest
	gpconfig --skipvalidation -c fsync -v off
	gpstop -u
fi

#create test script and run it as gpadmin user
cat <<SCRIPT >/tmp/run_tests.bash
#!/bin/bash

set -ex

# Output gp_segment_configuration
#TODO maybe add an assert to make sure mirrors are configured
whoami
source ~/env.sh
psql postgres -P pager=off -c "select * from gp_segment_configuration"

cd /gpdb_src/gpMgmt/
export PATH=/home/gpadmin/.local/bin:\$PATH
curl https://bootstrap.pypa.io/pip/2.7/get-pip.py -o get-pip.py
python2 get-pip.py
pip install -r requirements-dev.txt
behave ./test/behave/mgmt_utils/ -v --no-skipped $@

SCRIPT

chmod +x /tmp/run_tests.bash

su gpadmin -c "/tmp/run_tests.bash @$"
