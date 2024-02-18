#include <stdio.h>
#include <errno.h>

#include "gpfmt_gpss.h"
#include "gpfmt_avro_common.h"

static char *
calculate_decimal_literal(char *buf, size_t buf_size, int scale);

static void
resolve_complex_value(avro_value_t *value);

void
resolve_decimal(avro_value_t *value)
{
	switch (avro_value_get_type(value))
	{
		case AVRO_BYTES:
		{
			avro_schema_t schema;
			schema = avro_value_get_schema(value);
			avro_logical_schema_t *logical_schema;
			logical_schema = avro_logical_schema(schema);
			if (logical_schema && logical_schema->type == AVRO_DECIMAL)
			{
				// why do we use avro_raw_string_get here instead of avro_value_get_bytes?
				// because if bytes_to_base64 is true, avro_value_get_bytes will return the base64 encoded string,
				// avro_raw_string_get will always return the raw bytes we needed
				const avro_raw_string_t
					   *self    = (const avro_raw_string_t *) (value->self);
				void   *buf     = avro_raw_string_get(self);
				size_t buf_size = avro_raw_string_length(self);

				char *s;
				s = calculate_decimal_literal(buf,
				                              buf_size, logical_schema->scale);
				// clear and free the old value
				avro_value_reset(value);
				// because we treat the value as bytes, not string, so we shouldn't copy the \0
				// if we copy \0 and bytes_to_base64 is true, \0 will be encoded to \x0000
				avro_value_set_bytes(value, s, strlen(s));
				// set bytes will copy s to value, so we can free s now
				free(s);
			}
			return;
		}
		case AVRO_UNION:
		{
			avro_value_t branch;
			avro_value_get_current_branch(value, &branch);
			resolve_decimal(&branch);
			return;
		}
		case AVRO_ARRAY:
		{
			resolve_complex_value(value);
			return;
		}
		case AVRO_MAP:
		{
			resolve_complex_value(value);
			return;
		}
		case AVRO_RECORD:
		{
			resolve_complex_value(value);
			return;
		}
		default:
		{
			return;
		}
	}
}

static char *
int_to_string(int value)
{
	int  length = snprintf(NULL, 0, "%d", value);
	char *s     = malloc(length + 1);// one more for 0-terminator
	snprintf(s, length + 1, "%d", value);
	return s;
}

/**
 * calculate the decimal literal according to buf and scale
 * result = unscaled × 10^(-scale)
 * see: https://avro.apache.org/docs/1.8.1/spec.html#Decimal
 * @param buf stores the unscaled number with byte array format
 * @param buf_size
 * @param scale
 * @return
 */
static char *
calculate_decimal_literal(char *buf, size_t buf_size, int scale)
{
	char *scale_s = int_to_string(scale);

	int   negative = buf[0] < 0 ? 1 : 0;
	mpz_t unscaled;
	mpz_init(unscaled);
	/*
	 if unscaled is negative, it's stored with two's complement, because
	 mpz_import always treat buf as an unsigned number, so we can't import with
	 mpz_import directly, we should calculate its complement(which is the abs value),
	 then multiply -1.

	 how to calculate its complement, there's no directly gmp api, so we flip
	 the buf first, then add 1.

	 e.g. -280000
	 buf:           111110111011101001000000
	 flip buf:      000001000100010110111111 (279999)
	 flip buf+1:    000001000100010111000000 (280000)
	 */
	if (negative)
	{
		size_t i = 0;
		for (; i < buf_size; i++)
		{
			buf[i] = ~buf[i];
		}
	}
	// https://gmplib.org/manual/Integer-Import-and-Export
	mpz_import(unscaled, buf_size, 1, sizeof(char), 0, 0, buf);
	if (negative)
	{
		mpz_add_ui(unscaled, unscaled, 1);
		mpz_neg(unscaled, unscaled);
	}

	char *unscaled_s = mpz_get_str(NULL, 10, unscaled);

	// e.g. 280000e-2\0
	int  length = strlen(unscaled_s) + 2 + strlen(scale_s) + 1;
	char *s     = malloc(length);
	snprintf(s, length, "%se-%s", unscaled_s, scale_s);

	// release resources
	mpz_clear(unscaled);
	free(unscaled_s);
	free(scale_s);
	return s;
}

static void
resolve_complex_value(avro_value_t *value)
{
	// https://avro.apache.org/docs/1.8.1/api/c/index.html#_introduction_to_avro_c
	size_t idx;
	size_t length = 0;
	avro_value_get_size(value, &length);
	for (idx = 0; idx < length; idx++)
	{
		avro_value_t field;
		avro_value_get_by_index(value, idx, &field, NULL);
		resolve_decimal(&field);
	}
}