#ifndef GPFMT_GPSS_H
#define GPFMT_GPSS_H

#include "postgres.h"

#include "fmgr.h"
#include "funcapi.h"

#include "access/formatter.h"
#include "catalog/pg_proc.h"
#include "utils/builtins.h"
#include "utils/memutils.h"
#include "utils/typcache.h"
#include "utils/syscache.h"
#include "utils/datetime.h"

#include "lib/stringinfo.h"

/*
 * Magic headers
 */
#define MULTI_CONTAINER_MESSAGE_HEADER_MAGIC 0x4b46 //'KF'
#define DELIMITER_MESSAGE_HEADER_MAGIC 0x4445 //'DE'
#define AVRO_MESSAGE_HEADER_MAGIC 0x4156 //'AV'
#define AVRO_STANDALONE_SCHEMA_MESSAGE_HEADER_MAGIC 0x4153 //'AS'
#define CONFLUENT_AVRO_MESSAGE_HEADER_MAGIC 0x4341 //'CA'
#define JSON_MESSAGE_HEADER_MAGIC 0x4A53  //'JS'
#define BINARY_MESSAGE_HEADER_MAGIC 0x4249  //'BI'
#define CUSTOM_MESSAGE_HEADER_MAGIC 0x4355 //'CU'

#if GP_VERSION_NUM < 60000
#define TupleDescAttr(tupdesc, i) ((tupdesc)->attrs[(i)])
#endif

#endif
