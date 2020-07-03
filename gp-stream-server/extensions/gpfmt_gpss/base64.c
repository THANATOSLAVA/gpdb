/*-------------------------------------------------------------------------
 * Functions are copied from PostgreSQL src/backend/utils/adt/encode.c
 *
 * Copyright (c) 2001-2016, PostgreSQL Global Development Group
 *-------------------------------------------------------------------------
 */
#include "base64.h"

static const char _base64[] =
"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";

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
