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
#include "utils/jsonapi.h"

/* Do the module magic dance */
PG_MODULE_MAGIC;
PG_FUNCTION_INFO_V1(json_export);
PG_FUNCTION_INFO_V1(json_import);

Datum json_import(PG_FUNCTION_ARGS);
Datum json_export(PG_FUNCTION_ARGS);

/*
 * Magic header for json message
 */
#define JSON_MESSAGE_HEADER_MAGIC  0x4A534F4E  //'JSON'

typedef struct {
    Datum     *values;
    bool      *nulls;
} format_json_state;

typedef struct {
    uint32_t magic;
    uint32_t length;
} json_header;

typedef enum {
    SUCCESS,
    PARSE_FAIL,
    UNKNOWN_TYPE
} UnpackStatus;

/* the null action object used for pure validation */
static JsonSemAction nullSemAction =
{
	NULL, NULL, NULL, NULL, NULL,
	NULL, NULL, NULL, NULL, NULL
};

static Datum
json_conv(void* data, int len)
{
	text	   *result = cstring_to_text_with_len(data, len);
	JsonLexContext *lex;

	/* validate it */
	lex = makeJsonLexContext(result, false);
	pg_parse_json(lex, &nullSemAction);

	/* Internal representation is the same as text, for now */
	PG_RETURN_TEXT_P(result);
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

    return fmt_state;
}

static UnpackStatus
UnpackData(void* ctx, void* data, int len)
{
    format_json_state* myData = (format_json_state*)ctx;
    int index = 0;  //only one column for json

    myData->values[index] = json_conv(data, len);
    myData->nulls[index] = false;

    return SUCCESS;
}

Datum
json_import(PG_FUNCTION_ARGS)
{
    HeapTuple           tuple;
    TupleDesc           tupdesc;
    MemoryContext       m, oldcontext;
    format_json_state           *myData;
    char               *data_buf;
    int                 ncolumns = 0;
    int                 data_cur;
    int                 data_len;
    int                 message_end_cur;

    /* Must be called via the external table format manager */
    if (!CALLED_AS_FORMATTER(fcinfo))
        elog(ERROR, "formatter_import: not called by format manager");

    tupdesc = FORMATTER_GET_TUPDESC(fcinfo);
    ncolumns = tupdesc->natts;
    if (ncolumns != 1 || tupdesc->attrs[0]->atttypid != JSONOID)
        elog(ERROR, "json_import: only support single json column");

    /* Get our internal description of the formatter */
    myData = (format_json_state *) FORMATTER_GET_USER_CTX(fcinfo);
    if (myData == NULL)
    {
        myData = new_format_json_state(fcinfo);
        FORMATTER_SET_USER_CTX(fcinfo, myData);
    }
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
    if (header->magic != (uint32_t)JSON_MESSAGE_HEADER_MAGIC)
    {
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Not a valid json message")));
    }
    if (header->length == 0)
    {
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
    message_end_cur = data_cur + header->length;
    
    //data buffer contains a complete message, set the formatter databuf coursor
    UnpackStatus status = SUCCESS;
    PG_TRY();
    {
        // Get a complete message, unpack to myData->values and myData->nulls
        status = UnpackData(myData, data_buf+data_cur, header->length);
        if (status != SUCCESS) {
            ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("unpack data error")));
        }
    }
    PG_CATCH();
    {
        FORMATTER_SET_DATACURSOR(fcinfo, message_end_cur);
        MemoryContextSwitchTo(oldcontext);
        PG_RE_THROW();
    }
    PG_END_TRY();

    /* ======================================================================= */

    MemoryContextSwitchTo(oldcontext);
    FORMATTER_SET_DATACURSOR(fcinfo, message_end_cur);
    tuple = heap_form_tuple(tupdesc, myData->values, myData->nulls);
    FORMATTER_SET_TUPLE(fcinfo, tuple);
    FORMATTER_RETURN_TUPLE(tuple);
}
