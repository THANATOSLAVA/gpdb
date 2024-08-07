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

static const char b64lookup[128] = {
    -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
    -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
    -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, 62, -1, -1, -1, 63,
    52, 53, 54, 55, 56, 57, 58, 59, 60, 61, -1, -1, -1, -1, -1, -1,
    -1, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14,
    15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, -1, -1, -1, -1, -1,
    -1, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36, 37, 38, 39, 40,
    41, 42, 43, 44, 45, 46, 47, 48, 49, 50, 51, -1, -1, -1, -1, -1,
};

static get_bytes_fun_p old_get_bytes_ptr = NULL;

unsigned
base64_enc_len(unsigned srclen)
{
	/* 3 bytes will be converted to 4 */
	return (srclen + 2) / 3 * 4;
}

/* func pg_b64_dec_len() is copied form gpdb/src/common/base64.c */
int
pg_b64_dec_len(int srclen)
{
    return (srclen * 3) >> 2;
}

unsigned
base64_encode(const char *src, unsigned len, char *dst)
{
	char	   *p;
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
    size_t len = base64_enc_len(src_len);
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

/* func pg_b64_decode() is copied form gpdb/src/common/base64.c */
int
pg_b64_decode(const char *src, int len, char *dst)
{
    const char *srcend = src + len,
               *s = src;
    char       *p = dst;
    char        c;
    int         b = 0;
    unsigned int        buf = 0;
    int         pos = 0,
                end = 0;
 
    while (s < srcend)
    {
        c = *s++;
 
        /* Leave if a whitespace is found */
        if (c == ' ' || c == '\t' || c == '\n' || c == '\r') {
            continue;
        }
 
        if (c == '=')
        {
            /* end sequence */
            if (!end)
            {
                if (pos == 2)
                    end = 1;
                else if (pos == 3)
                    end = 2;
                else
                {
                    /*
 *                   * Unexpected "=" character found while decoding base64
 *                                       * sequence.
 *                                                           */
                    return -1;
                }
            }
            b = 0;
        }
        else
        {
            b = -1;
            if (c > 0 && c < 127)
                b = b64lookup[(unsigned char) c];
            if (b < 0)
            {
                /* invalid symbol found */
                return -1;
            }
        }
        /* add it to buffer */
        buf = (buf << 6) + b;
        pos++;
        if (pos == 4)
        {
            *p++ = (buf >> 16) & 255;
            if (end == 0 || end > 1)
                *p++ = (buf >> 8) & 255;
            if (end == 0 || end > 2)
                *p++ = buf & 255;
            buf = 0;
            pos = 0;
        }
    }
 
    if (pos != 0)
    {
        /*
         * base64 end sequence is invalid.  Input data is missing padding, is
         * truncated or is otherwise corrupted.
         */
        return -1;
    }
 
    return p - dst;
}
