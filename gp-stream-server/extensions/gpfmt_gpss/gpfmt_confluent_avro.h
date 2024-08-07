#ifndef GPFMT_CONFLUENT_AVRO_H
#define GPFMT_CONFLUENT_AVRO_H

#include "libserdes/serdes.h"
#include "libserdes/serdes-avro.h"
#include "gpfmt_avro_common.h"

typedef struct {
    bool bytes_to_base64;
    bool ignore_deserialize_error;
    char      *schema_ca_path;
    char      *schema_cert_path;
    char      *schema_key_path;
    char      *schema_min_tls_version;
    bool shadow_passwd;
} format_confluent_avro_params;

typedef struct {
    Datum     *values;
    bool      *nulls;
    format_confluent_avro_params params;
} confluent_avro_state;

extern void
unpack_confluent_avro(char *msgbuf, int msglen, confluent_avro_state *state);
#endif

