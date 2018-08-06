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

/* Do the module magic dance */
PG_MODULE_MAGIC;
PG_FUNCTION_INFO_V1(formatter_export);
PG_FUNCTION_INFO_V1(formatter_import);

Datum formatter_export(PG_FUNCTION_ARGS);
Datum formatter_import(PG_FUNCTION_ARGS);

/*
 * Magic header for delimiter message
 */
#define DELIMITER_MESSAGE_HEADER_MAGIC 'DELI'

typedef struct {
    TupleDesc desc;
    Datum     *values;
    bool      *nulls;
    FmgrInfo   *conv_functions;
    Oid        *typioparams;
    char*      delimiter;
    StringInfo column_buf;
    int        length;
} format_delimiter_state;

typedef struct {
    uint32_t magic;
    uint32_t length;
} delimiter_header;

typedef enum {
    SUCCESS,
    PARSE_FAIL,
    COLUMN_MISMATCH,
    UNPACK_FAIL,
    UNKNOWN_TYPE
} UnpackStatus;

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
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Missing delimiter")));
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

    int ncolumns = desc->natts;
    fmt_state->values  = (Datum*)palloc(sizeof(Datum) * ncolumns);
    fmt_state->nulls   = (bool*)palloc(sizeof(bool) * ncolumns);


    fmt_state->conv_functions = FORMATTER_GET_CONVERSION_FUNCS(fcinfo);
    fmt_state->typioparams = FORMATTER_GET_TYPIOPARAMS(fcinfo);

    fmt_state->delimiter = get_formatter_delimiter(fcinfo);
    fmt_state->column_buf = makeStringInfo();
    return fmt_state;
}

static UnpackStatus
UnpackData(void* ctx, int nColumns, char* data)
{
    format_delimiter_state* myData = (format_delimiter_state*)ctx;
    int   len = myData->length;
    char* start = (char*)data;
    char* location = (char*)data;
    char* end = (char*)data;
    StringInfo buf = myData->column_buf;
    int index = 0;

    while ( (end - (char*)data) < len)
    {
        resetStringInfo(buf);
        end = (char*)data + len;
        if (index >= nColumns)
        {
            return COLUMN_MISMATCH;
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
    if (index < nColumns)
    {
        return COLUMN_MISMATCH;
    }
    return SUCCESS;
}

Datum
formatter_import(PG_FUNCTION_ARGS)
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
        elog(ERROR, "formatter_import: not called by format manager");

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
        elog(ERROR, "formatter_import: unexpected change of output record type");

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
    data_cur += sizeof(delimiter_header);
    if (header->magic != (uint32_t)DELIMITER_MESSAGE_HEADER_MAGIC)
    {
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Not a valid delimiter message")));
    }
    //check if data_buf contains complete message
    if (data_len - data_cur < header->length)
    {
        MemoryContextSwitchTo(oldcontext);
        FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);
    }
    myData->length = header->length;
    //data buffer contains a complete message, set the formatter databuf coursor
    FORMATTER_SET_DATACURSOR(fcinfo, data_cur + header->length);
    UnpackStatus status = SUCCESS;
    PG_TRY();
    {
        // Get a complete message, unpack to myData->values and myData->nulls
        status = UnpackData(myData, ncolumns, data_buf + data_cur);
        if (status != SUCCESS) {
            switch (status) {
                case PARSE_FAIL:
                    ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Parse data failed")));
                case COLUMN_MISMATCH:
                    ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Column mismatch")));
                case UNKNOWN_TYPE:
                    ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Unknown type")));
                default:
                    ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Other error")));
            }
        }
    }
    PG_CATCH();
    {
        MemoryContextSwitchTo(oldcontext);
        PG_RE_THROW();
    }
    PG_END_TRY();

    /* ======================================================================= */
    MemoryContextSwitchTo(oldcontext);
    tuple = heap_form_tuple(tupdesc, myData->values, myData->nulls);
    FORMATTER_SET_TUPLE(fcinfo, tuple);
    FORMATTER_RETURN_TUPLE(tuple);
}
