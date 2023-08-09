#!/bin/bash
set -exo

gpss gpss_config.json --debug-port 6060 >/dev/null 2>&1 &
sleep 3

jobID=`gpsscli submit json_test.yml --id-only`
START=$(date +%s.%N)
gpsscli start $jobID --quit-at-eof
nohup curl http://127.0.0.1:6060/debug/pprof/profile > ~/json_profile &
gpsscli wait $jobID
END=$(date +%s.%N)
ELAPSED=$(echo "$END - $START" | bc)
echo "json_test:$ELAPSED" >> time_cost.dat

echo "gpkafka loaded 16G json data"

# jobID=`gpsscli submit merge_test.yml --id-only`
# START=$(date +%s.%N)
# gpsscli start $jobID --quit-at-eof
# nohup curl http://127.0.0.1:6060/debug/pprof/profile > ~/merge_profile &
# gpsscli wait $jobID
# END=$(date +%s.%N)
# ELAPSED=$(echo "$END - $START" | bc)
# echo "merge_test:$ELAPSED" >> time_cost.dat

# echo "gpkafka updates 2.3GB json data"

jobID=`gpsscli submit bigcsv_test.yml --id-only`
START=$(date +%s.%N)
gpsscli start $jobID --quit-at-eof
nohup curl http://127.0.0.1:6060/debug/pprof/profile > ~/bigcsv_profile &
gpsscli wait $jobID
END=$(date +%s.%N)
ELAPSED=$(echo "$END - $START" | bc)
echo "bigcsv_test:$ELAPSED" >> time_cost.dat

echo "gpkafka loaded 28G csv data"