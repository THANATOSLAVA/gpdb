#!/bin/bash
set -x
mkdir -p data
cd data
# two_records
avro_datagen avro_two_records.tbl 2 --container-normal
avro_datagen avro_two_records_deflate.tbl 2 --container-deflate
avro_datagen avro_two_records_lzma.tbl 2 --container-lzma
avro_datagen avro_two_records_snappy.tbl 2 --container-snappy
avro_datagen avro_two_records_ss.tbl 2 --standalone-schema

# two_batches
cat avro_two_records.tbl > avro_two_batches.tbl
cat avro_two_records.tbl >> avro_two_batches.tbl
cat avro_two_records_ss.tbl > avro_two_batches_ss.tbl
cat avro_two_records_ss.tbl >> avro_two_batches_ss.tbl

# invalid_magic
## Write wrong magic byte
echo -n "a" > avro_invalid_magic.tbl
echo -n "a" > avro_invalid_magic_ss.tbl
## Skipping first byte, append from byte 2
tail -c +2 avro_two_records.tbl >> avro_invalid_magic.tbl
tail -c +2 avro_two_records.tbl >> avro_invalid_magic_ss.tbl

# early_eof
head -c +100 avro_two_records.tbl > avro_early_eof.tbl
head -c +50 avro_two_records_ss.tbl > avro_early_eof_ss.tbl

# invalid_data
## Take first 8 bytes
head -c +8 avro_two_records.tbl > avro_invalid_data.tbl
head -c +8 avro_two_records_ss.tbl > avro_invalid_data_ss.tbl
## Write wrong avro header byte
echo -n "a" >> avro_invalid_data.tbl
echo -n "a" >> avro_invalid_data_ss.tbl
## Skipping byte 9, append from byte 10
tail -c +10 avro_two_records.tbl >> avro_invalid_data.tbl
tail -c +10 avro_two_records_ss.tbl >> avro_invalid_data_ss.tbl

# error_limit, avro header
cat avro_invalid_data.tbl > avro_error_limit.tbl
cat avro_invalid_data.tbl >> avro_error_limit.tbl
cat avro_two_records.tbl >> avro_error_limit.tbl
cat avro_invalid_data_ss.tbl > avro_error_limit_ss.tbl
cat avro_invalid_data_ss.tbl >> avro_error_limit_ss.tbl
cat avro_two_records_ss.tbl >> avro_error_limit_ss.tbl

# error_limit, avro data
avro_datagen /tmp/temp.tbl 20 --container-normal
avro_datagen /tmp/temp_ss.tbl 20 --standalone-schema
size=$(stat --printf="%s" /tmp/temp.tbl)
size_ss=$(stat --printf="%s" /tmp/temp_ss.tbl)
half=$((size/2))
half_ss=$((size_ss/2))
## Fill first half with normal data
head -c +$((half+1)) /tmp/temp.tbl > avro_error_limit_data.tbl
head -c +$((half_ss+1)) /tmp/temp_ss.tbl > avro_error_limit_data_ss.tbl
## Fill the rest half with 'a' 
head -c +$half /dev/zero | tr '\0' 'a' >> avro_error_limit_data.tbl
head -c +$half_ss /dev/zero | tr '\0' 'a' >> avro_error_limit_data_ss.tbl

# error_limit, bad rows
head -c +4 avro_invalid_magic.tbl > avro_bad_rows.tbl
# Correct header but zero data length
head -c +4 avro_two_records.tbl >> avro_bad_rows.tbl
head -c +4 /dev/zero >> avro_bad_rows.tbl
# Invalid avro data
cat avro_invalid_data.tbl >> avro_bad_rows.tbl
# Correct two records
cat avro_two_records.tbl >> avro_bad_rows.tbl
# bad rows for standalone schema
head -c +4 avro_invalid_magic_ss.tbl > avro_bad_rows_ss.tbl
head -c +4 avro_two_records_ss.tbl >> avro_bad_rows_ss.tbl
head -c +4 /dev/zero >> avro_bad_rows_ss.tbl
cat avro_invalid_data_ss.tbl >> avro_bad_rows_ss.tbl
cat avro_two_records_ss.tbl >> avro_bad_rows_ss.tbl

# huge_data
avro_datagen avro_huge_data.tbl 1000000 --container-normal
avro_datagen avro_huge_data_ss.tbl 1000000 --standalone-schema

# invalid standalone schema
avro_datagen avro_invalid_standalone_schema.tbl 2 --standalone-schema
head -c 5 avro_invalid_standalone_schema.tbl.avsc > avro_invalid_standalone_schema_early_eof.tbl.avsc
touch avro_invalid_standalone_schema_empty.tbl.avsc
echo -n "a" > avro_invalid_standalone_schema_corrupted.tbl.avsc
## Skipping first byte, append from byte 2
tail -c +2 avro_invalid_standalone_schema.tbl.avsc >> avro_invalid_standalone_schema_corrupted.tbl.avsc
