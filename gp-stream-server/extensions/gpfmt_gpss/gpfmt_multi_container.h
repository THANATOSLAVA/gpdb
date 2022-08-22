#ifndef GPFMT_KAFKA_H
#define GPFMT_KAFKA_H

#include "gpfmt_gpss.h"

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
    int columns;
    size_t forware_size;
} formatter_context;

void init_formatter_context(formatter_context* context);
void fcinfo_to_formatter_context(FunctionCallInfo fcinfo, formatter_context* context);
void consume_json(char* buf, int len, formatter_context* data);
void consume_confluent_avro(char* buf, int len, formatter_context* data);
void consume_delimited(char* buf, int len, formatter_context* data);
void consume_binary(char* buf, int len, formatter_context* data);
int consume_custom(char* buf, int len, formatter_context* data);
void consume_avro(char* buf, int len, const formatter_context* context, uint16 magic);
#endif
