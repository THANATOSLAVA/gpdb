#ifndef GPFMT_CONFLUENT_AVRO_H
#define GPFMT_CONFLUENT_AVRO_H

#include "libserdes/serdes.h"
#include "libserdes/serdes-avro.h"

typedef struct {
    TupleDesc desc;
    Datum     *values;
    bool      *nulls;
    char      *schema_url;
    bool      bytes_to_base64;
    serdes_t  *serdes;
    bool      ignore_deserialize_error;
} confluent_avro_state;

extern void
unpack_confluent_avro(char *msgbuf, int msglen, confluent_avro_state *state);
extern serdes_t*
new_serdes(char *schema_registry_url);
#endif

