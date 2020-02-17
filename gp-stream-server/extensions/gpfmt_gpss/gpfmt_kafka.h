#ifndef GPFMT_KAFKA_H
#define GPFMT_KAFKA_H

#include "postgres.h"

#include "fmgr.h"
#include "funcapi.h"

#include "access/formatter.h"
#include "catalog/pg_proc.h"
#include "utils/builtins.h"
#include "utils/memutils.h"
#include "utils/typcache.h"
#include "utils/syscache.h"

/*
 * Magic headers
 */
#define KAFKA_MESSAGE_HEADER_MAGIC 0x4b464b56 //'KFKV'
#define DELIMITER_MESSAGE_HEADER_MAGIC 0x44454C49 //'DELI'
#define AVRO_MESSAGE_HEADER_MAGIC 0x4156524f //'AVRO'
#define CONFLUENT_AVRO_MESSAGE_HEADER_MAGIC 0x41565352 //'AVSR'
#define JSON_MESSAGE_HEADER_MAGIC 0x4A534F4E  //'JSON'
#define BINARY_MESSAGE_HEADER_MAGIC 0x42494e41  //'BINA'
typedef struct formatter_parameter {
    char* key;
    char* value;
} formatter_parameter;

typedef struct formatter_context {
    TupleDesc desc;
    Datum* values;
    bool* nulls;
    FmgrInfo* conv_functions;
    Oid* typioparams;
    formatter_parameter* parameters;
    int parameter_count;

    MemoryContext formatter_context;
    void* user_data;

} formatter_context;

void init_formatter_context(formatter_context* context);
void consume_json(char* buf, int len, formatter_context* data);
void consume_confluent_avro(char* buf, int len, formatter_context* data);
void consume_delimited(char* buf, int len, formatter_context* data);
void consume_binary(char* buf, int len, formatter_context* data);
#endif
