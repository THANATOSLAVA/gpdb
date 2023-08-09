#!/bin/bash
declare -A data

while read line; do
  key=$(echo $line | cut -f1 -d:)
  value=$(echo $line | cut -f2 -d:)

  data[$key]=$value
done < $HOME_DIR/gpss_src/.bench_timecost


while read line; do
  key=$(echo $line | cut -f1 -d:)
  value=$(echo $line | cut -f2 -d:)

  if [ $(echo "$value > ${data[$key]}" | bc -l) -eq 1 ];
  then
    echo "Error: time duration for task '$key' is $value, larger than ${data[$key]}.";
    exit 1
  fi
  echo "task: $key, time duration: $value"
done < $HOME_DIR/result/benchmark1/time_cost.dat