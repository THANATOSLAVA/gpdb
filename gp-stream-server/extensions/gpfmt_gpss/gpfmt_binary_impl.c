#include "gpfmt_gpss.h"
#include "gpfmt_binary.h"

#include "utils/lsyscache.h"

Datum binary_import(PG_FUNCTION_ARGS);

typedef struct {
    uint16_t magic;
    uint16_t flag;
    uint32_t length;
} binary_header;

static format_binary_state*
new_format_binary_state(FunctionCallInfo fcinfo)
{
    Oid in_func_oid;

    format_binary_state *fmt_state;
    TupleDesc desc = FORMATTER_GET_TUPDESC(fcinfo);
    int ncolumns = desc->natts;
    if (ncolumns != 1 || TupleDescAttr(desc, 0)->atttypid != BYTEAOID)
        elog(ERROR, "binary_import: only support single bytea column is %d", ncolumns);

    fmt_state = (format_binary_state*)palloc(sizeof(format_binary_state));
    fmt_state->values  = (Datum*)palloc(sizeof(Datum) * ncolumns);
    fmt_state->nulls   = (bool*)palloc(sizeof(bool) * ncolumns);
    fmt_state->typioparams = FORMATTER_GET_TYPIOPARAMS(fcinfo);
    fmt_state->desc = desc;

    //get bytearece FmgrInfo
    int index = 0;
    getTypeBinaryInputInfo(TupleDescAttr(desc, index)->atttypid,
                           &in_func_oid, &fmt_state->typioparams[index]);
    fmgr_info(in_func_oid, &fmt_state->conv_function);
    return fmt_state;
}

void
unpack_binary(void* data, int len, format_binary_state* myData)
{
    StringInfo buf = (StringInfo) palloc(sizeof(StringInfoData));
    buf->data = data;
    buf->len = len;
    buf->cursor = 0;
    int index = 0;  //only one column for bytea

    myData->values[index] = ReceiveFunctionCall(&myData->conv_function, buf,
            myData->typioparams[index],
            TupleDescAttr(myData->desc, index)->atttypmod);
    myData->nulls[index] = false;
}

Datum
binary_import(PG_FUNCTION_ARGS)
{

    HeapTuple               tuple;
    MemoryContext           formattercontext, oldcontext;
    format_binary_state     *myData;
    char                    *data_buf;
    int                     data_cur;
    int                     data_len;

    /* Must be called via the external table format manager */
    if (!CALLED_AS_FORMATTER(fcinfo))
        elog(ERROR, "binary_import: not called by format manager");

    /* Get our internal description of the formatter */
    myData = (format_binary_state *) FORMATTER_GET_USER_CTX(fcinfo);
    if (myData == NULL)
    {
        myData = new_format_binary_state(fcinfo);
        FORMATTER_SET_USER_CTX(fcinfo, myData);
    }
    /* get our input data buf and number of valid bytes in it */
    data_buf = FORMATTER_GET_DATABUF(fcinfo);
    data_len = FORMATTER_GET_DATALEN(fcinfo);
    data_cur = FORMATTER_GET_DATACURSOR(fcinfo);

    /* start clean */
    MemSet(myData->values, 0, myData->desc->natts * sizeof(Datum));
    MemSet(myData->nulls, true, myData->desc->natts * sizeof(bool));
    /*
     * tuple data extraction is done in a separate memory context
     */
    formattercontext = FORMATTER_GET_PER_ROW_MEM_CTX(fcinfo);
    oldcontext = MemoryContextSwitchTo(formattercontext);

    //check if data_buf contains complete header
    if (data_len - data_cur < sizeof(binary_header))
    {
        MemoryContextSwitchTo(oldcontext);
        FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);
    }
    //get & check message header
    binary_header* header = (binary_header*)(data_buf + data_cur);
    if (header->magic != (uint16_t)BINARY_MESSAGE_HEADER_MAGIC)
    {
        FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf + data_cur, 4); /* Skip 4 bytes */
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Not a valid binary message")));
    }
    if (header->length == 0)
    {
        FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf + data_cur, sizeof(binary_header)); /* Skip 8 bytes */
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Zero length binary data")));
    }

    //check if data_buf contains complete message
    if (data_len - data_cur < header->length + sizeof(binary_header))
    {
        MemoryContextSwitchTo(oldcontext);
        FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);
    }

    //set data_cur as the beginning of message data
    data_cur += sizeof(binary_header);
    FORMATTER_SET_DATACURSOR(fcinfo, data_cur);

    PG_TRY();
    {
        // Get a complete message, unpack to myData->values and myData->nulls
        unpack_binary(data_buf + data_cur, header->length, myData);
    }
    PG_CATCH();
    {
        MemoryContextSwitchTo(oldcontext);
        FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf + data_cur, header->length);
        PG_RE_THROW();
    }
    PG_END_TRY();

    //data buffer contains a complete message, set the formatter databuf coursor
    FORMATTER_SET_DATACURSOR(fcinfo, data_cur + header->length);

    /* ======================================================================= */

    MemoryContextSwitchTo(oldcontext);
    tuple = heap_form_tuple(myData->desc, myData->values, myData->nulls);
    FORMATTER_SET_TUPLE(fcinfo, tuple);
    FORMATTER_RETURN_TUPLE(tuple);
}
