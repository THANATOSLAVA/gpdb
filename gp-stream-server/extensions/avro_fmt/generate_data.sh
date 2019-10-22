#!/bin/bash
set -x
mkdir -p data
cd data
# two_records
avro_datagen avro_two_records.tbl 2
avro_datagen_deflate avro_two_records_deflate.tbl 2
avro_datagen_lzma avro_two_records_lzma.tbl 2
avro_datagen_snappy avro_two_records_snappy.tbl 2

# two_batches
cat avro_two_records.tbl > avro_two_batches.tbl
cat avro_two_records.tbl >> avro_two_batches.tbl

# invalid_magic
## Write wrong magic byte
echo -n "a" > avro_invalid_magic.tbl
## Skipping first byte, append from byte 2
tail -c +2 avro_two_records.tbl >> avro_invalid_magic.tbl

# early_eof
head -c +100 avro_two_records.tbl > avro_early_eof.tbl

# invalid_data
## Take first 8 bytes
head -c +8 avro_two_records.tbl > avro_invalid_data.tbl
## Write wrong avro header byte
echo -n "a" >> avro_invalid_data.tbl
## Skipping byte 9, append from byte 10
tail -c +10 avro_two_records.tbl >> avro_invalid_data.tbl

# error_limit, avro header
cat avro_invalid_data.tbl > avro_error_limit.tbl
cat avro_invalid_data.tbl >> avro_error_limit.tbl
cat avro_two_records.tbl >> avro_error_limit.tbl

# error_limit, avro data
avro_datagen /tmp/temp.tbl 20
size=$(stat --printf="%s" /tmp/temp.tbl)
half=$((size/2))
## Fill first half with normal data
head -c +$((half+1)) /tmp/temp.tbl > avro_error_limit_data.tbl
## Fill the rest half with 'a' 
head -c +$half /dev/zero | tr '\0' 'a' >> avro_error_limit_data.tbl

# error_limit, bad rows
head -c +4 avro_invalid_magic.tbl > avro_bad_rows.tbl
head -c +4 avro_two_records.tbl >> avro_bad_rows.tbl
head -c +4 /dev/zero >> avro_bad_rows.tbl
cat avro_invalid_data.tbl >> avro_bad_rows.tbl
cat avro_two_records.tbl >> avro_bad_rows.tbl

# huge_data
avro_datagen avro_huge_data.tbl 1000000
