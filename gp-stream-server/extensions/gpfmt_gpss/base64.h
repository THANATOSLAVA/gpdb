#ifndef GPFMT_BASE64_H
#define GPFMT_BASE64_H

#include "postgres.h"
#include "fmgr.h"
#include "funcapi.h"
#include "access/formatter.h"

#include "avro/value.h"
#include "gpfmt_multi_container.h"

typedef int (*get_bytes_fun_p)(const avro_value_iface_t *iface,
        const void *self, const void **buf, size_t *size);

/* Parse the argument bytes_to_base64. */
bool get_arg_bytes_to_base64(formatter_context* context);

unsigned base64_enc_len(const char *src, unsigned srclen);
unsigned base64_encode(const char *src, unsigned len, char *dst);

void set_avro_get_bytes_hook_base64();
void reset_avro_get_bytes_hook_base64();


#endif
