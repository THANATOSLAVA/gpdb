#!/bin/bash
set -exo

gpss gpss_config.json --debug-port 6060 >/dev/null 2>&1 &
sleep 3

jobID=`gpsscli submit config.yml --id-only`
gpsscli start $jobID --quit-at-eof
nohup curl http://127.0.0.1:6060/debug/pprof/profile > ~/profile &
time gpsscli wait $jobID

echo "gpkafka loaded 20,000,000 messeages"