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

CLIENT_CONFIG_FILE=config/$CLIENT_CONFIG_CASE.json

[ -z "$PGHOST" ] && echo "PGHOST env required" && exit 1
[ -z "$PGPORT" ] && echo "PGPORT env required" && exit 1
[ -z "$PGUSER" ] && echo "PGUSER env required" && exit 1
[ -z "$PGDATABASE" ] && echo "PGDATABASE env required" && exit 1

sed -i -e "s/\$PGHOST/$PGHOST/g" $CLIENT_CONFIG_FILE
sed -i -e "s/\$PGPORT/$PGPORT/g" $CLIENT_CONFIG_FILE
sed -i -e "s/\$PGUSER/$PGUSER/g" $CLIENT_CONFIG_FILE
sed -i -e "s/\$PGDATABASE/$PGDATABASE/g" $CLIENT_CONFIG_FILE

../gpss :5000 10.34.50.246:5001 >gpss.log 2>gpss.err &
GPSS_PID=$!

function finish() {
    kill $GPSS_PID
}

trap finish EXIT SIGINT SIGTERM

./client $CLIENT_CONFIG_FILE
