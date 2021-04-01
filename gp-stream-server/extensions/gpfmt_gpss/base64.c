/*-------------------------------------------------------------------------
 * Functions are copied from PostgreSQL src/backend/utils/adt/encode.c
 *
 * Copyright (c) 2001-2016, PostgreSQL Global Development Group
 *-------------------------------------------------------------------------
 */
#include "base64.h"
#include "avro.h"

static int
get_bytes_as_base64(const avro_value_iface_t *iface, const void *vself,
        const void **buf, size_t *size);

static const char _base64[] =
"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";

static get_bytes_fun_p old_get_bytes_ptr = NULL;

unsigned
base64_enc_len(const char *src, unsigned srclen)
{
	/* 3 bytes will be converted to 4, linefeed after 76 chars */
	return (srclen + 2) * 4 / 3 + srclen / (76 * 3 / 4);
}


unsigned
base64_encode(const char *src, unsigned len, char *dst)
{
	char	   *p,
			   *lend = dst + 76;
	const char *s,
			   *end = src + len;
	int			pos = 2;
	uint32		buf = 0;

	s = src;
	p = dst;

	while (s < end)
	{
		buf |= (unsigned char) *s << (pos << 3);
		pos--;
		s++;

		/* write it out */
		if (pos < 0)
		{
			*p++ = _base64[(buf >> 18) & 0x3f];
			*p++ = _base64[(buf >> 12) & 0x3f];
			*p++ = _base64[(buf >> 6) & 0x3f];
			*p++ = _base64[buf & 0x3f];

			pos = 2;
			buf = 0;
		}
		if (p >= lend)
		{
			*p++ = '\n';
			lend = p + 76;
		}
	}
	if (pos != 2)
	{
		*p++ = _base64[(buf >> 18) & 0x3f];
		*p++ = _base64[(buf >> 12) & 0x3f];
		*p++ = (pos == 0) ? _base64[(buf >> 6) & 0x3f] : '=';
		*p++ = '=';
	}

	return p - dst;
}

bool
get_arg_bytes_to_base64(formatter_context* context)
{
    bool ret = false;
    char *expected_key = "bytes_to_base64";
    for (int i = 0; i < context->parameter_count; i++)
    {
        const char* key = context->parameters[i].key;
        if (strcmp(key, expected_key) == 0)
        {
            const char *val = context->parameters[i].value;
            if (strcmp(val, "1") == 0)
            {
                ret = true;
            }
            break;
        }
    }
    return ret;
}

/* Replace the default avro get_bytes function pointer if the bytes_to_base64 is true.
 * The return value is the old get_bytes function pointer. Returns NULL if the pointer
 * is not replaced. */
void
set_avro_get_bytes_hook_base64()
{
    avro_value_iface_t*  bytes_iface = avro_generic_bytes_class();
    old_get_bytes_ptr = bytes_iface->get_bytes;
    bytes_iface->get_bytes = get_bytes_as_base64;
}

/* Reset the get_bytes function pointer to the given argument if it is not NULL. */
void
reset_avro_get_bytes_hook_base64()
{
    if (old_get_bytes_ptr)
    {
        avro_value_iface_t*  bytes_iface = avro_generic_bytes_class();
        bytes_iface->get_bytes = old_get_bytes_ptr;
        old_get_bytes_ptr = NULL;
    }
}

static int
get_bytes_as_base64(const avro_value_iface_t *iface, const void *vself,
        const void **buf, size_t *size)
{
    const avro_raw_string_t  *self = (const avro_raw_string_t *) vself;
    const char* src = avro_raw_string_get(self);
    size_t src_len = avro_raw_string_length(self);
    size_t len = base64_enc_len(src, src_len);
    if (buf != NULL)
    {
        /* We don't have a suitable place to do pfree. So let the
         * MemoryContext handle the dealloc. */
        char* dst = palloc(len);
        base64_encode(src, src_len, dst);
        *buf = dst;
    }
    if (size != NULL)
    {
        *size = len;
    }
    return 0;
}
