# Use the custom formatter example with kafka

## Build & Install

```
source /path-to-gpdb/greenplum.sh
make
make install
```

## Load data with GPSS and custom formatter example

### Create test database Load the custom formatter

```
createdb testdb
psql -d testdb -U gpadmin -f $GPHOME/share/postgresql/customfmt_example.sql
```

### Create kafka topic `test`
### Start the GPSS

```bash
# start gpss
$> gpss
# submit job
$> gpsscli submit kafka_custom_formatter.yml
# start job
$> gpsscli start kafka_custom_formatter
```

### Produce text data

A test data record has been saved into `data_example.bin`. To load it into kafka:

```
cat data_example.bin | kafka-console-producer --broker-list localhost:9092 --topic test
```

The text data should have a four bytes header to indicate the length of the text. This is required by the custom formatter example implementation. The `data_example.bin` looks like below:

```
| 4 bytes header      | content |
| 0x03 0x00 0x00 0x00 | ABC     |
```

# Tips

## Bad row data handling

- If there is an unrecoverable error, use `ereport` with error code `ERRCODE_INTERNAL_ERROR` (or its siblings) to indicate that the process should be terminated. The bad row data won't be written to the error log in this case.
- If the error can be ignored and the loading data shall be continued, use `ereport` with error code `ERRCODE_DATA_EXCEPTION` (or its siblings). The bad row data will be written to the error log by GPSS extension automatically.
- `FORMATTER_SET_BAD_ROW_DATA()` has no effect since GPSS extension will do that.

Known Issue:

There is a bug at GPDB side that the bad row data written to the error log is truncated at the first 0x00 byte. So the `gp_read_error_log()`/`gp_read_persitent_error_log` may return an incomplete `rawbytes`. This will be fixed at the GPDB side soon.


## Data boundary

The data boundary has been handled by GPSS extension. The data which custom formatter receives is supposed to be completed kafka message. Thus, some calls are expected to behave differently than GPDB's formatter:

- `FORMATTER_SET_DATACURSOR();` has no effect.
- `FORMATTER_GET_DATALEN()` always returns the full size of the message. The message is guaranteed to be completed.
- `FORMATTER_GET_DATACURSOR()` always returns `0`.
- `FMT_NEED_MORE_DATA` should not returned. GPSS extension throws error when the custom formatter returns it.
