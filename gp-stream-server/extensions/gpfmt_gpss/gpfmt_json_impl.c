#include "gpfmt_gpss.h"
#include "utils/json.h"
#ifdef JSONBOID
#include "utils/jsonb.h"
#include "types/gp_jsonb.h"
#endif
#include "types/gp_json.h"
#include "gpfmt_json.h"

Datum json_import(PG_FUNCTION_ARGS);
Datum json_export(PG_FUNCTION_ARGS);

static Datum
json_conv(const format_json_state *state)
{
    char *data = state->buf->data;
    int index = 0;

    return InputFunctionCall(&state->conv_functions[index],
            data, state->typioparams[index],
            TupleDescAttr(state->desc, index)->atttypmod);
}

static format_json_state*
new_format_json_state(FunctionCallInfo fcinfo)
{
    format_json_state *fmt_state;
    TupleDesc desc = FORMATTER_GET_TUPDESC(fcinfo);

    fmt_state = (format_json_state*)palloc(sizeof(format_json_state));

    int ncolumns = desc->natts;
    fmt_state->values  = (Datum*)palloc(sizeof(Datum) * ncolumns);
    fmt_state->nulls   = (bool*)palloc(sizeof(bool) * ncolumns);
    fmt_state->buf = makeStringInfo();
    fmt_state->desc = desc;
    fmt_state->conv_functions = FORMATTER_GET_CONVERSION_FUNCS(fcinfo);
    fmt_state->typioparams = FORMATTER_GET_TYPIOPARAMS(fcinfo);
    fmt_state->external_encoding = FORMATTER_GET_EXTENCODING(fcinfo);
    fmt_state->enc_conversion_proc = ((FormatterData*) fcinfo->context)->fmt_conversion_proc;
    return fmt_state;
}

JsonUnpackStatus
unpack_json(void* ctx, void* data, int len)
{
    format_json_state* myData = (format_json_state*)ctx;
    int index = 0;  //only one column for json
    resetStringInfo(myData->buf);
    appendBinaryStringInfo(myData->buf, data, len);

    myData->values[index] = json_conv(myData);
    myData->nulls[index] = false;

    resetStringInfo(myData->buf);

    return SUCCESS;
}

Datum
json_import(PG_FUNCTION_ARGS)
{
    HeapTuple           tuple;
    TupleDesc           tupdesc;
    MemoryContext       m, oldcontext;
    format_json_state  *myData;
    char               *data_buf;
    int                 ncolumns = 0;
    int                 data_cur;
    int                 data_len;

    /* Must be called via the external table format manager */
    if (!CALLED_AS_FORMATTER(fcinfo))
        elog(ERROR, "json_import: not called by format manager");

    /* Get our internal description of the formatter */
    myData = (format_json_state *) FORMATTER_GET_USER_CTX(fcinfo);
    if (myData == NULL)
    {
        myData = new_format_json_state(fcinfo);
        FORMATTER_SET_USER_CTX(fcinfo, myData);
        tupdesc = myData->desc;
        ncolumns = tupdesc->natts;
        if (ncolumns != 1 || (
#ifdef JSONBOID
                    TupleDescAttr(tupdesc, 0)->atttypid != JSONBOID &&
                    !checkIsGpjsonbType(TupleDescAttr(tupdesc, 0)->atttypid) &&
#endif
                    TupleDescAttr(tupdesc, 0)->atttypid != JSONOID &&
                    !checkIsGpjsonType(TupleDescAttr(tupdesc, 0)->atttypid)
		    ))
            elog(ERROR, "json_import: only support single json/jsonb/gp_jsonb column");
    }
    tupdesc = myData->desc;
    /* get our input data buf and number of valid bytes in it */
    data_buf = FORMATTER_GET_DATABUF(fcinfo);
    data_len = FORMATTER_GET_DATALEN(fcinfo);
    data_cur = FORMATTER_GET_DATACURSOR(fcinfo);

    /* start clean */
    MemSet(myData->values, 0, ncolumns * sizeof(Datum));
    MemSet(myData->nulls, true, ncolumns * sizeof(bool));
    /*
     * tuple data extraction is done in a separate memory context
     */
    m = FORMATTER_GET_PER_ROW_MEM_CTX(fcinfo);
    oldcontext = MemoryContextSwitchTo(m);

    //check if data_buf contains complete header
    if (data_len - data_cur < sizeof(json_header))
    {
        MemoryContextSwitchTo(oldcontext);
        FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);
    }
    //get & check message header
    json_header* header = (json_header*)(data_buf + data_cur);
    if (header->magic != (uint16_t)JSON_MESSAGE_HEADER_MAGIC)
    {
        FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf + data_cur, 4); /* Skip 4 bytes */
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Not a valid json message")));
    }
    if (header->length == 0)
    {
        FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf + data_cur, sizeof(json_header)); /* Skip 8 bytes */
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Zero length json data")));
    }
    //set data_cur as the beginning of message data
    data_cur += sizeof(json_header);
    //check if data_buf contains complete message
    if (data_len - data_cur < header->length)
    {
        MemoryContextSwitchTo(oldcontext);
        FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);
    }
    FORMATTER_SET_DATACURSOR(fcinfo, data_cur);
    
    //data buffer contains a complete message, set the formatter databuf coursor
    JsonUnpackStatus status = SUCCESS;
    PG_TRY();
    {
        // Convert input data encoding to server encoding
        char *encoded = data_buf + data_cur;
        int len = header->length;

        if (myData->external_encoding != GetDatabaseEncoding())
        {
            encoded = pg_custom_to_server(data_buf + data_cur,
                                          header->length,
                                          myData->external_encoding,
                                          myData->enc_conversion_proc);
            len = strlen(encoded);
            status = unpack_json(myData, encoded, len);
            // Make sure the conversion actually happened.
            if (encoded != data_buf + data_cur)
            {
                // Memory needs to be released after encoding conversion.
                pfree(encoded);
            }
        }
        else
        {
            status = unpack_json(myData, encoded, len);
        }

        if (status != SUCCESS) {
            ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("unpack json data error")));
        }
    }
    PG_CATCH();
    {
        FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf + data_cur, header->length);
        MemoryContextSwitchTo(oldcontext);
        PG_RE_THROW();
    }
    PG_END_TRY();

    /* ======================================================================= */

    MemoryContextSwitchTo(oldcontext);
    FORMATTER_SET_DATACURSOR(fcinfo, data_cur + header->length);
    tuple = heap_form_tuple(tupdesc, myData->values, myData->nulls);
    FORMATTER_SET_TUPLE(fcinfo, tuple);
    FORMATTER_RETURN_TUPLE(tuple);
}
