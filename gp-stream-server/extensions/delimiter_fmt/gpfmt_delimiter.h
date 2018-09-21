#ifndef GPFMT_DELIMITER_H
#define GPFMT_DELIMITER_H
typedef struct {
    TupleDesc desc;
    Datum     *values;
    bool      *nulls;
    FmgrInfo   *conv_functions;
    Oid        *typioparams;
    char*      delimiter;
    int        length;
    int        nColumns;
} format_delimiter_state;

extern void
unpack_delimited(char *data, int len, format_delimiter_state *myData);
#endif
