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
} format_avro_state;

typedef struct {
    int magic;
    int length;
} avro_message_header;


/* The returned params should be pfree when destory the state. */
static format_avro_params *
new_params(FunctionCallInfo fcinfo)
{
    format_avro_params *params = palloc0(sizeof(format_avro_params));
    formatter_context context;
    fcinfo_to_formatter_context(fcinfo, &context);
    /* parse parameters */
    for (int i = 0; i < context.parameter_count; i++) {
        const char *key = context.parameters[i].key;
        const char *val = context.parameters[i].value;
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

static format_avro_state *
new_format_avro_state(format_avro_params *params, const avro_accessor *accessor,
    avro_file_reader_t reader)
{
    format_avro_state *fmt_state;
    fmt_state = (format_avro_state *)palloc0(sizeof(format_avro_state));
    fmt_state->reader = reader;
    fmt_state->accessor = accessor;
    fmt_state->params = params;

    if (fmt_state->params->bytes_to_base64) {
        set_avro_get_bytes_hook_base64();
    }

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

Datum
avro_import(PG_FUNCTION_ARGS)
{
    HeapTuple           tuple;
    TupleDesc           tupdesc;
    format_avro_state   *myData;
    char                *data_buf;
    int                 ncolumns = 0;
    size_t              data_cur;
    size_t              data_len;
    MemoryContext       row_context, old_context;

    /* Must be called via the external table format manager */
    if (!CALLED_AS_FORMATTER(fcinfo))
        elog(ERROR, "avro_import: not called by format manager");

    tupdesc = FORMATTER_GET_TUPDESC(fcinfo);

    if (tupdesc->natts != 1 || tupdesc->attrs[0]->atttypid != JSONOID)
        elog(ERROR, "avro_import: only support single json column");

    /* Get our internal description of the formatter */
    ncolumns = tupdesc->natts;
    myData = (format_avro_state *) FORMATTER_GET_USER_CTX(fcinfo);

    while (true)
    {
        if (myData == NULL)
        {
            const avro_accessor* accessor = NULL;
            /* get our input data buf and number of valid bytes in it */
            data_buf = FORMATTER_GET_DATABUF(fcinfo);
            data_len = FORMATTER_GET_DATALEN(fcinfo);
            data_cur = FORMATTER_GET_DATACURSOR(fcinfo);

            data_buf += data_cur;
            data_len -= data_cur;

            /* 8 bytes header */
            if (data_len < 8)
            {
                FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);
            }

            avro_message_header* header = (avro_message_header*)data_buf;
            if (header->magic == AVRO_MESSAGE_HEADER_MAGIC)
            {
                accessor = &avro_accessor_file;
            }
            else if (header->magic == AVRO_STANDALONE_SCHEMA_MESSAGE_HEADER_MAGIC)
            {
                accessor = &avro_accessor_standalone_schema;
            }
            else
            {
                FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf, sizeof(header->magic)); /* Skip 4 bytes */
                ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Not a valid avro message")));
            }

            if (header->length == 0)
            {
                FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf, sizeof(avro_message_header)); /* Skip 8 bytes */
                ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Zero length avro file")));
            }

            if (data_len < header->length + sizeof(avro_message_header))
            {
                FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);
            }

            data_cur += sizeof(avro_message_header);
            FORMATTER_SET_DATACURSOR(fcinfo, data_cur); /* Skip header */

            data_buf += sizeof(avro_message_header);
            char* msgbuf = data_buf;
            int msglen = header->length;
            format_avro_params* params = new_params(fcinfo);
            void* reader = NULL;
            int err_code = accessor->create_reader(params, msgbuf, msglen, &reader);
            if (err_code != ERRCODE_SUCCESSFUL_COMPLETION)
            {
                destroy_params(params);
                FORMATTER_SET_BAD_ROW_DATA(fcinfo, msgbuf, msglen); /* Skip msglen bytes, that's size of the body */
                ereport(ERROR, (errcode(err_code), errmsg("Failed to create avro reader: %s", avro_strerror())));
            }
            myData = new_format_avro_state(params, accessor, reader);

            FORMATTER_SET_DATACURSOR(fcinfo, data_cur + header->length);
            FORMATTER_SET_USER_CTX(fcinfo, myData);
        }

        avro_value_t  data;
        int r = myData->accessor->read(myData->reader, &data);
        if (r == ENOSPC) /* Avro message reaches EOF */
        {
            destroy_avro_state(myData);
            myData = NULL;
            FORMATTER_SET_USER_CTX(fcinfo, NULL);
            continue;
        }

        if (r != 0)
        {
            destroy_avro_state(myData);
            FORMATTER_SET_USER_CTX(fcinfo, NULL);
            ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("accessor->read(): %s", avro_strerror())));
        }

        char* json;
        row_context = FORMATTER_GET_PER_ROW_MEM_CTX(fcinfo);
        old_context = MemoryContextSwitchTo(row_context);
        r = avro_value_to_json(&data, 1, &json);
        avro_value_decref(&data);
        if (r != 0)
        {
            MemoryContextSwitchTo(old_context);
            destroy_avro_state(myData);
            FORMATTER_SET_USER_CTX(fcinfo, NULL);
            ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("accessor->read(): %s", avro_strerror())));
        }

        Datum v = PointerGetDatum(cstring_to_text(json));
        MemoryContextSwitchTo(old_context);
        free(json);

        bool isnull = false;
        tuple = heap_form_tuple(tupdesc, &v, &isnull);

        /* ======================================================================= */

        FORMATTER_SET_TUPLE(fcinfo, tuple);
        FORMATTER_RETURN_TUPLE(tuple);
    }
}
