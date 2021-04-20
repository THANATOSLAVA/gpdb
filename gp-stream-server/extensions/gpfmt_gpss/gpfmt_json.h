#ifndef GPFMT_JSON_H
#define GPFMT_JSON_H

typedef struct {
    Datum     *values;
    bool      *nulls;
    StringInfo buf;
    FmgrInfo   *conv_functions;
    Oid        *typioparams;
    TupleDesc desc;
} format_json_state;

typedef struct {
    uint16_t magic;
    uint16_t flag;
    uint32_t length;
} json_header;

typedef enum {
    SUCCESS,
    PARSE_FAIL,
    UNKNOWN_TYPE
} JsonUnpackStatus;

extern JsonUnpackStatus unpack_json(void* ctx, void* data, int len);
#endif
