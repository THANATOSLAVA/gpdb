name=$1
cp input/kafka_key_json.source input/$name.source
sed -i -e "s/kafka_key_json/$name/g" input/$name.source
cp output/kafka_key_json.source output/$name.source
sed -i -e "s/kafka_key_json/$name/g" output/$name.source
cp data/kafka_key_json.tbl data/$name.tbl
echo "test: $name" >> regress_schedule
