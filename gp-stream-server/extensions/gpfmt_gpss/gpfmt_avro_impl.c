
#include "postgres.h"

#include "fmgr.h"
#include "funcapi.h"

#include "access/formatter.h"
#include "catalog/pg_proc.h"
#include "utils/builtins.h"
#include "utils/memutils.h"
#include "utils/typcache.h"
#include "utils/syscache.h"

#include "avro.h"

Datum avro_import(PG_FUNCTION_ARGS);
Datum avro_export(PG_FUNCTION_ARGS);
/*
 * Magic header for avro message
 */
#define AVRO_MESSAGE_HEADER_MAGIC 'AVRO'

typedef struct {
    avro_file_reader_t reader;
} format_avro_state;

typedef struct {
    int magic;
    int length;
} avro_message_header;

static format_avro_state*
new_format_avro_state(FunctionCallInfo fcinfo, avro_file_reader_t reader)
{
    format_avro_state *fmt_state;
    fmt_state = (format_avro_state*)palloc(sizeof(format_avro_state));
    fmt_state->reader = reader;
    return fmt_state;
}

static void
destroy_avro_state(format_avro_state* state)
{
    avro_file_reader_close(state->reader);
    pfree(state);
}

Datum
avro_import(PG_FUNCTION_ARGS)
{
    HeapTuple           tuple;
    TupleDesc           tupdesc;
    format_avro_state           *myData;
    char               *data_buf;
    int                 ncolumns = 0;
    size_t                 data_cur;
    size_t                 data_len;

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
        if (avro_datum_to_json(data, 1, &json) != 0)
        {
            destroy_avro_state(myData);
            FORMATTER_SET_USER_CTX(fcinfo, NULL);
            ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("avro_datum_to_json: %s", avro_strerror())));
        }

        Datum v = PointerGetDatum(cstring_to_text(json));
        free(json);

        bool isnull = false;
        tuple = heap_form_tuple(tupdesc, &v, &isnull);

        /* ======================================================================= */

        FORMATTER_SET_TUPLE(fcinfo, tuple);
        FORMATTER_RETURN_TUPLE(tuple);
    }
}
