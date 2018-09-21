#ifndef GPFMT_BINARY_H
#define GPFMT_BINARY_H
typedef struct {
    TupleDesc       desc;
    Datum           *values;
    bool            *nulls;
    FmgrInfo        conv_function;
    Oid             *typioparams;
} format_binary_state;

extern void
unpack_binary(void* data, int len, format_binary_state* myData);
#endif

