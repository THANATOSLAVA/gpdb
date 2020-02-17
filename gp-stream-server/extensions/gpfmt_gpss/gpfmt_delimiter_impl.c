#include "postgres.h"

#include "fmgr.h"
#include "funcapi.h"

#include "access/formatter.h"
#include "catalog/pg_proc.h"
#include "utils/builtins.h"
#include "utils/memutils.h"
#include "utils/typcache.h"
#include "utils/syscache.h"
#include "utils/datetime.h"
#include "gpfmt_delimiter.h"

Datum delimited_import(PG_FUNCTION_ARGS);

/*
 * Magic header for delimiter message
 */
#define DELIMITER_MESSAGE_HEADER_MAGIC 'DELI'
typedef struct {
    uint32_t magic;
    uint32_t length;
} delimiter_header;

static char*
get_formatter_delimiter(FunctionCallInfo fcinfo)
{
    char* delimiter = NULL;
    int nargs = FORMATTER_GET_NUM_ARGS(fcinfo);

    for (int i = 1; i <= nargs; i++)
    {
        char* key = FORMATTER_GET_NTH_ARG_KEY(fcinfo, i);
        if (strcmp(key, "delimiter") == 0)
        {
            delimiter = FORMATTER_GET_NTH_ARG_VAL(fcinfo, i);
            break;
        }
    }

    if (delimiter == NULL || delimiter[0] == '\0')
    {
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Missing delimiter option")));
    }
    return delimiter;
}


static format_delimiter_state*
new_format_delimiter_state(FunctionCallInfo fcinfo)
{
    format_delimiter_state *fmt_state;
    TupleDesc desc = FORMATTER_GET_TUPDESC(fcinfo);

    fmt_state = (format_delimiter_state*)palloc(sizeof(format_delimiter_state));
    fmt_state->desc = desc;

    int nColumns = desc->natts;
    fmt_state->values  = (Datum*)palloc(sizeof(Datum) * nColumns);
    fmt_state->nulls   = (bool*)palloc(sizeof(bool) * nColumns);


    fmt_state->conv_functions = FORMATTER_GET_CONVERSION_FUNCS(fcinfo);
    fmt_state->typioparams = FORMATTER_GET_TYPIOPARAMS(fcinfo);

    fmt_state->delimiter = get_formatter_delimiter(fcinfo);

    fmt_state->nColumns = nColumns;
    return fmt_state;
}

void
unpack_delimited(char *data, int len, format_delimiter_state *myData)
{
    char* start = (char*)data;
    char* location = (char*)data;
    char* end = (char*)data;
    StringInfo buf = makeStringInfo();
    int index = 0;

    while ( (end - (char*)data) < len)
    {
        resetStringInfo(buf);
        end = (char*)data + len;
        if (index >= myData->nColumns)
        {
            ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
                errmsg("unpack_delimited: Column mismatch, index:%d >= nColumns:%d", index, myData->nColumns)));
        }
        location = strstr(start, myData->delimiter);
        if (location != NULL && location < end)
        {
            end = location;
        }
        int column_len = end - start;
        if (column_len == 0)
        {
            myData->nulls[index] = true;
        } else {
            appendBinaryStringInfo(buf, start, column_len);
            myData->values[index] = InputFunctionCall(&myData->conv_functions[index],
                    buf->data, myData->typioparams[index], myData->desc->attrs[index]->atttypmod);
            myData->nulls[index] = false;
        }
        index++;
        start = location + strlen(myData->delimiter);
    }
    if (index < myData->nColumns)
    {
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
            errmsg("unpack_delimited: Column mismatch, index:%d < nColumns:%d", index, myData->nColumns)));
    }
}

Datum
delimited_import(PG_FUNCTION_ARGS)
{
    HeapTuple           tuple;
    TupleDesc           tupdesc;
    MemoryContext       m, oldcontext;
    format_delimiter_state           *myData;
    char               *data_buf;
    int                 ncolumns = 0;
    int                 data_cur;
    int                 data_len;

    /* Must be called via the external table format manager */
    if (!CALLED_AS_FORMATTER(fcinfo))
        elog(ERROR, "delimited_import: not called by format manager");

    tupdesc = FORMATTER_GET_TUPDESC(fcinfo);

    /* Get our internal description of the formatter */
    ncolumns = tupdesc->natts;
    myData = (format_delimiter_state *) FORMATTER_GET_USER_CTX(fcinfo);

    if (myData == NULL)
    {
        myData = new_format_delimiter_state(fcinfo);
        FORMATTER_SET_USER_CTX(fcinfo, myData);
    }

    if (myData->desc->natts != ncolumns)
        elog(ERROR, "delimited_import: unexpected change of output record type");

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
    if (data_len - data_cur < sizeof(delimiter_header))
    {
        MemoryContextSwitchTo(oldcontext);
        FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);
    }
    //get message header
    delimiter_header* header = (delimiter_header*)(data_buf + data_cur);
    if (header->magic != (uint32_t)DELIMITER_MESSAGE_HEADER_MAGIC)
    {
        FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf + data_cur, 4); /* Skip 4 bytes */
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Not a valid delimiter message")));
    }
    data_cur += sizeof(delimiter_header);

    //check if data_buf contains complete message
    if (data_len - data_cur < header->length)
    {
        MemoryContextSwitchTo(oldcontext);
        FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);
    }

    FORMATTER_SET_DATACURSOR(fcinfo, data_cur);
    myData->length = header->length;

    PG_TRY();
    {
        // Get a complete message, unpack to myData->values and myData->nulls
        unpack_delimited(data_buf + data_cur, header->length, myData);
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
    tuple = heap_form_tuple(tupdesc, myData->values, myData->nulls);
    FORMATTER_SET_TUPLE(fcinfo, tuple);
    FORMATTER_RETURN_TUPLE(tuple);
}
