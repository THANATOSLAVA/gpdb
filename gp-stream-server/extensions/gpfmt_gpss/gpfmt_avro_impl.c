#include "avro.h"
#include "gpfmt_gpss.h"
#include "base64.h"
#include "gpfmt_multi_container.h"
Datum avro_import(PG_FUNCTION_ARGS);
Datum avro_export(PG_FUNCTION_ARGS);

typedef struct {
    avro_file_reader_t reader;
    bool bytes_to_base64;
} format_avro_state;

typedef struct {
    int magic;
    int length;
} avro_message_header;

extern int avro_file_reader_memory(
        const char* buffer, int64_t len, avro_file_reader_t* reader);
static void set_datum_avro_get_bytes_hook(void);
static void reset_datum_avro_get_bytes_hook(void);
static int datum_get_bytes_as_base64(
        const avro_value_iface_t *iface, const void *vself,
        const void **buf, size_t *size);

/* To save the original get_bytes function pointer. */
static get_bytes_fun_p original_get_bytes_fun = NULL;

static format_avro_state*
new_format_avro_state(FunctionCallInfo fcinfo, avro_file_reader_t reader)
{
    formatter_context context;
    fcinfo_to_formatter_context(fcinfo, &context);
    format_avro_state *fmt_state;
    fmt_state = (format_avro_state*)palloc(sizeof(format_avro_state));
    fmt_state->reader = reader;
    fmt_state->bytes_to_base64 = get_arg_bytes_to_base64(&context);
    if (fmt_state->bytes_to_base64)
    {
        set_datum_avro_get_bytes_hook();
    }
    return fmt_state;
}

static void
destroy_avro_state(format_avro_state* state)
{
    if (state->bytes_to_base64)
    {
        reset_datum_avro_get_bytes_hook();
    }
    avro_file_reader_close(state->reader);
    pfree(state);
}

/* Set the get_bytes function pointer so it can be converted
 * to a base64 encoded string. */
static void
set_datum_avro_get_bytes_hook()
{
    avro_value_iface_t*  bytes_iface = avro_datum_class();
    if (!original_get_bytes_fun)
    {
        original_get_bytes_fun = bytes_iface->get_bytes;
    }
    bytes_iface->get_bytes = datum_get_bytes_as_base64;
}

/* Reset the get_bytes function pointer. */
static void
reset_datum_avro_get_bytes_hook()
{
    if (original_get_bytes_fun)
    {
        avro_value_iface_t*  bytes_iface = avro_datum_class();
        bytes_iface->get_bytes = original_get_bytes_fun;
    }
}

/* Similar to the get_bytes_as_base64() in gpfmt_confluent_avro_impl.c,
 * this function is called as the avro get_bytes hook when parsing bytes
 * fields. palloc should be done in the PER_ROW_MEM_CONTEXT and we don't
 * have a proper place to do pfree. */
static int
datum_get_bytes_as_base64(
        const avro_value_iface_t *iface, const void *vself,
        const void **buf, size_t *size)
{
    const void *raw_buf;
    size_t raw_size;
    int ret = original_get_bytes_fun(iface, vself, &raw_buf, &raw_size);
    if (ret)
    {
        return ret;
    }
    *size = base64_enc_len(raw_buf, raw_size);
    char *dst = palloc(*size);
    base64_encode(raw_buf, raw_size, dst);
    *buf = dst;
    return 0;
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
            if (header->magic != AVRO_MESSAGE_HEADER_MAGIC)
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

            avro_file_reader_t reader = NULL;
            avro_file_reader_memory(msgbuf, msglen, &reader);
            if (reader == NULL)
            {
                FORMATTER_SET_BAD_ROW_DATA(fcinfo, msgbuf, msglen); /* Skip msglen bytes, that's size of the body */
                ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Failed to parse avro record: %s", avro_strerror())));
            }

            FORMATTER_SET_DATACURSOR(fcinfo, data_cur + header->length);
            myData = new_format_avro_state(fcinfo, reader);
            FORMATTER_SET_USER_CTX(fcinfo, myData);
        }

        avro_datum_t data;
        int r = avro_file_reader_read(myData->reader, NULL, &data);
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
            ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("avro_file_reader_read: %s", avro_strerror())));
        }

        char* json;
        row_context = FORMATTER_GET_PER_ROW_MEM_CTX(fcinfo);
        old_context = MemoryContextSwitchTo(row_context);
        if (avro_datum_to_json(data, 1, &json) != 0)
        {
            avro_datum_decref(data);
            MemoryContextSwitchTo(old_context);
            destroy_avro_state(myData);
            FORMATTER_SET_USER_CTX(fcinfo, NULL);
            ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("avro_datum_to_json: %s", avro_strerror())));
        }

        Datum v = PointerGetDatum(cstring_to_text(json));
        avro_datum_decref(data);
        MemoryContextSwitchTo(old_context);
        free(json);

        bool isnull = false;
        tuple = heap_form_tuple(tupdesc, &v, &isnull);

        /* ======================================================================= */

        FORMATTER_SET_TUPLE(fcinfo, tuple);
        FORMATTER_RETURN_TUPLE(tuple);
    }
}
