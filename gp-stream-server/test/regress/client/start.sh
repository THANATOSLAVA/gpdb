# !/bin/bash
# GPSS uses golang lib/pq library to communicate with GPDB
# lib/pq library doesn't support all postgres environment variables.
# "PGHOSTADDR", "PGSERVICE", "PGSERVICEFILE", "PGREALM", 
# "PGREQUIRESSL", "PGSSLCRL", "PGREQUIREPEER", "PGKRBSRVNAME", 
# "PGGSSLIB", "PGSYSCONFDIR", "PGLOCALEDIR"
# We need to unset all these environment variables.
unset PGHOSTADDR
unset PGSERVICE
unset PGSERVICEFILE
unset PGREALM
unset PGREQUIRESSL
unset PGSSLCRL
unset PGREQUIREPEER
unset PGKRBSRVNAME
unset PGGSSLIB
unset PGSYSCONFDIR
unset PGLOCALEDIR

# pg_regress will set PGDATESTYLE to "Postgres, MDY", which is also 
# nost supported by lib/pq
unset PGDATESTYLE

CLIENT_CONFIG_CASE=$1
mkdir -p config
cp -f data/$CLIENT_CONFIG_CASE.json config/$CLIENT_CONFIG_CASE.json
cp -R gpss_config $GPHOME/

CLIENT_CONFIG_FILE=config/$CLIENT_CONFIG_CASE.json

PGHOST=localhost
PGUSER=gpadmin
PGDATABASE=contrib_regression
[ -z "$PGHOST" ] && echo "PGHOST env required" && exit 1
[ -z "$PGPORT" ] && echo "PGPORT env required" && exit 1
[ -z "$PGUSER" ] && echo "PGUSER env required" && exit 1
[ -z "$PGDATABASE" ] && echo "PGDATABASE env required" && exit 1

sed -i -e "s/\$PGHOST/$PGHOST/g" $CLIENT_CONFIG_FILE
sed -i -e "s/\$PGPORT/$PGPORT/g" $CLIENT_CONFIG_FILE
sed -i -e "s/\$PGUSER/$PGUSER/g" $CLIENT_CONFIG_FILE
sed -i -e "s/\$PGDATABASE/$PGDATABASE/g" $CLIENT_CONFIG_FILE

export GPSS_HOME=`pwd`/../../..

if [[ $CLIENT_CONFIG_CASE == encrypt* ]]
then
	echo "encrypt case"
	sed -i -e "s:\$GPSS_HOME:$GPSS_HOME:g" $CLIENT_CONFIG_FILE
	if [[ $CLIENT_CONFIG_CASE == encryptWrongCrt ]]
	then
		sed -i -e "s:\$GPSS_HOME:$GPSS_HOME:g" $GPHOME/gpss_config/incorrect_s_config.json
		$GPSS_HOME/gpss $GPHOME/gpss_config/incorrect_s_config.json  >gpss.log 2>gpss.err &
	elif [[ $CLIENT_CONFIG_CASE == encryptSelfSigned ]]
	then
		sed -i -e "s:\$GPSS_HOME:$GPSS_HOME:g" $GPHOME/gpss_config/selfSigned_config.json
		$GPSS_HOME/gpss $GPHOME/gpss_config/selfSigned_config.json  >gpss.log 2>gpss.err &
	else
		cp -rf $MASTER_DATA_DIRECTORY/gpfdists $GPSS_HOME/cert/
		cp $GPSS_HOME/cert/multiCA/serverca.crt $GPSS_HOME/cert/multiCA/ca.crt
		sed -i -e "s:\$GPSS_HOME:$GPSS_HOME:g" $GPHOME/gpss_config/config.json
		$GPSS_HOME/gpss $GPHOME/gpss_config/config.json  >gpss.log 2>gpss.err &
	fi
elif [ $CLIENT_CONFIG_CASE == "parallelInsertTable" ]
then
	$GPSS_HOME/gpss $GPHOME/gpss_config/noreuse.json >gpss.log 2>gpss.err &
else
	$GPSS_HOME/gpss $GPHOME/gpss_config/unencrypted_config.json >gpss.log 2>gpss.err &
fi
GPSS_PID=$!
sleep 3

function finish() {
    kill $GPSS_PID >/dev/null 2>&1
}

trap finish EXIT SIGINT SIGTERM

if [ $CLIENT_CONFIG_CASE == "listSchema" ]
then
    ./client $CLIENT_CONFIG_FILE|grep -v -E '"gp_|"pg_|information_schema'
elif [ $CLIENT_CONFIG_CASE == "insertTableNoClose" ]
then
    ./client $CLIENT_CONFIG_FILE
    sleep 3
    psql -d $PGDATABASE -c "SELECT COUNT(*) FROM pg_stat_activity"
else
    ./client $CLIENT_CONFIG_FILE
fi
