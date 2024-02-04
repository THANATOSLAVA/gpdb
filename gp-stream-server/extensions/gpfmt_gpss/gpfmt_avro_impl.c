#include <stdio.h>
#include <errno.h>

#include "gpfmt_gpss.h"
#include "gpfmt_avro.h"
#include "base64.h"
#include "gpfmt_multi_container.h"

Datum avro_import(PG_FUNCTION_ARGS);
Datum avro_export(PG_FUNCTION_ARGS);

typedef struct {
    /* store the pointer returned by accessor->create_reader() */
    void* reader;
    const avro_accessor* accessor;
    format_avro_params* params;
    Datum     *values;
    bool      *nulls;
} format_avro_state;

typedef struct {
    uint16 magic;
    uint16 flags;
    uint32 length;
} avro_message_header;

/* The returned params should be pfree when destory the state. */
static format_avro_params *
new_params(const formatter_context* context)
{
    format_avro_params *params = palloc0(sizeof(format_avro_params));
    /* parse parameters */
    for (int i = 0; i < context->parameter_count; i++) {
        const char *key = context->parameters[i].key;
        const char *val = context->parameters[i].value;
        if (strcmp(key, "bytes_to_base64") == 0 && (strcmp(val, "1") == 0)) {
            params->bytes_to_base64 = true;
        } else if (strcmp(key, "schema_json_path") == 0) {
            params->schema_json_path = pstrdup(val);
        } else if (strcmp(key, "ignore_deserialize_error") == 0 &&
            strcmp(val, "1") == 0) {
            params->ignore_deserialize_error = true;
        }
    }
    return params;
}

static void
destroy_params(format_avro_params *params)
{
    if (params->schema_json_path) {
        pfree(params->schema_json_path);
    }
    pfree(params);
}

static format_avro_state*
new_format_avro_state(const formatter_context* context, uint16 magic, char* msgbuf, uint32 msglen)
{
    format_avro_params* params = new_params(context);
    void* reader = NULL;
    const avro_accessor* accessor;

    if (magic == AVRO_MESSAGE_HEADER_MAGIC)
    {
        accessor = &avro_accessor_file;
    }
    else if (magic == AVRO_STANDALONE_SCHEMA_MESSAGE_HEADER_MAGIC)
    {
        accessor = &avro_accessor_standalone_schema;
    }
    else
    {
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
                    errmsg("Not a valid avro message. header %d", magic)));
    }

    int err_code = accessor->create_reader(params, msgbuf, msglen, &reader);
    if (err_code != ERRCODE_SUCCESSFUL_COMPLETION)
    {
        destroy_params(params);
        ereport(ERROR, (errcode(err_code), errmsg("Failed to create avro reader: %s", avro_strerror())));
    }

    format_avro_state *fmt_state;
    fmt_state = (format_avro_state *)palloc0(sizeof(format_avro_state));
    fmt_state->reader = reader;
    fmt_state->accessor = accessor;
    fmt_state->params = params;

    if (fmt_state->params->bytes_to_base64)
    {
        set_avro_get_bytes_hook_base64();
    }
    fmt_state->values = context->values;
    fmt_state->nulls = context->nulls;

    return fmt_state;
}

static void
destroy_avro_state(format_avro_state* state)
{
    if (state->params->bytes_to_base64)
    {
        reset_avro_get_bytes_hook_base64();
    }
    state->accessor->destroy_reader(state->reader);
    destroy_params(state->params);
    pfree(state);
}

static bool
unpack_avro(format_avro_state* state)
{
	avro_value_t data;
	int          r = state->accessor->read(state->reader, &data);
	if (r == ENOSPC) /* Avro message reaches EOF */
	{
		destroy_avro_state(state);
		return true;
	}
	if (r != 0)
	{
		destroy_avro_state(state);
		ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
		                errmsg("accessor->read(): %s", avro_strerror())));
	}

	resolve_decimal(&data);

	char* json;
	r = avro_value_to_json(&data, 1, &json);
	avro_value_decref(&data);
	if (r != 0)
	{
		destroy_avro_state(state);
		ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
		                errmsg("accessor->read(): %s", avro_strerror())));
	} /* values & nulls should have one and only one element since we only
	     support a single JSON column. */
	state->values[0] = PointerGetDatum(cstring_to_text(json));
	state->nulls[0]  = false;
	free(json);
	return false;
}

void
consume_avro(char* buf, int len, const formatter_context* context, uint16 magic)
{
	if (context == NULL) elog(ERROR, "consume_avro: Formatter context is NULL");
	format_avro_state* state = new_format_avro_state(context, magic, buf, len);
	unpack_avro(state);
}

Datum avro_import(PG_FUNCTION_ARGS)
{
	HeapTuple          tuple;
	TupleDesc          tupdesc;
	format_avro_state* state    = NULL;
	int                ncolumns = 0;
	MemoryContext row_context, old_context; /* Must be called via the external
	                                           table format manager */
	if (!CALLED_AS_FORMATTER(fcinfo))
		elog(ERROR, "avro_import: not called by format manager");
	tupdesc = FORMATTER_GET_TUPDESC(fcinfo);
	if (tupdesc->natts != 1 || TupleDescAttr(tupdesc, 0)->atttypid != JSONOID)
		elog(ERROR, "avro_import: only support single json column");

	/* Get our internal description of the formatter */
	ncolumns = tupdesc->natts;

	while (true)
	{
		/* Make these three to be const. We don't want to change them when
		 * processing.
		 * The data_cur could be non-zero if a bad header has been skipped. */
		const size_t data_cur = FORMATTER_GET_DATACURSOR(fcinfo);
		char* const  data_buf = FORMATTER_GET_DATABUF(fcinfo) + data_cur;
		const size_t data_len = FORMATTER_GET_DATALEN(fcinfo) - data_cur;
		const avro_message_header* header = (avro_message_header*)data_buf;
		state = (format_avro_state*)FORMATTER_GET_USER_CTX(fcinfo);

		/* If state is empty, that means we haven't received a completed package
		 */
		if (state == NULL)
		{
			/* 8 bytes header */
			if (data_len < 8)
			{
				FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);
			}

			/* Check the magic header */
			if (header->magic != AVRO_MESSAGE_HEADER_MAGIC &&
			    header->magic != AVRO_STANDALONE_SCHEMA_MESSAGE_HEADER_MAGIC)
			{
				/* Skip 4 bytes */
				FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf, 4);
				ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
				                errmsg("Not a valid avro message")));
			}
			/* Check the payload size */
			if (header->length == 0)
			{
				/* Skip 8 bytes, the bad header. Hopefully the next 8 bytes are
				 * the correct header. */
				FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf,
				                           sizeof(avro_message_header));
				ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
				                errmsg("Zero length avro file")));
			}
			/* The payload is incomplete */
			if (data_len < header->length + sizeof(avro_message_header))
			{
				FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);
			}

			formatter_context context;
			fcinfo_to_formatter_context(fcinfo, &context);
			PG_TRY();
			{
				state = new_format_avro_state(
				        &context, header->magic,
				        data_buf + sizeof(avro_message_header), header->length);
			}
			PG_CATCH();
			{
				/* Skip the current header + payload */
				FORMATTER_SET_BAD_ROW_DATA(
				        fcinfo, data_buf,
				        sizeof(avro_message_header) + header->length);
				PG_RE_THROW();
			}
			PG_END_TRY();

			FORMATTER_SET_USER_CTX(fcinfo, state);
		}

		row_context = FORMATTER_GET_PER_ROW_MEM_CTX(fcinfo);
		old_context = MemoryContextSwitchTo(row_context);

		bool eof = false;
		PG_TRY();
		{
			eof = unpack_avro(state);
		}
		PG_CATCH();
		{
			/* The bad data will be the whole package. Please notice if a
			 * package contains multiple rows of data, even the first rows has
			 * been formatted correctly, its payload together with the header
			 * will be saved to the error table. */
			FORMATTER_SET_BAD_ROW_DATA(
			        fcinfo, data_buf,
			        sizeof(avro_message_header) + header->length);
			MemoryContextSwitchTo(old_context);
			FORMATTER_SET_USER_CTX(fcinfo, NULL);
			PG_RE_THROW();
		}
		PG_END_TRY();
		MemoryContextSwitchTo(old_context);

		if (eof)
		{
			/* We set the data cursor only if the whole pacakge is processed. */
			FORMATTER_SET_DATACURSOR(
			        fcinfo,
			        data_cur + sizeof(avro_message_header) + header->length);
			FORMATTER_SET_USER_CTX(fcinfo, NULL);
			/* Since there is no more data, this will just finish this format
			 * cycle. */
			continue;
		}

		tuple = heap_form_tuple(tupdesc, state->values, state->nulls);
		FORMATTER_SET_TUPLE(fcinfo, tuple);
		FORMATTER_RETURN_TUPLE(tuple);
	}
}
