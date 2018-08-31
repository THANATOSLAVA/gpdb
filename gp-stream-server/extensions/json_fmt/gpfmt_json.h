#ifndef GPFMT_JSON_H
#define GPFMT_JSON_H

typedef struct {
    Datum     *values;
    bool      *nulls;
    StringInfo buf;
} format_json_state;

typedef struct {
    uint32_t magic;
    uint32_t length;
} json_header;

typedef enum {
    SUCCESS,
    PARSE_FAIL,
    UNKNOWN_TYPE
} JsonUnpackStatus;

extern JsonUnpackStatus unpack_json(void* ctx, void* data, int len);
#endif
