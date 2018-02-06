/*
 * Greenplum related things are encapsulated in this file.
 *
 * Even FillXXXValue is used by UnpackData in other source file, while it
 * depends on database header files, so put them here also.
 */

extern "C" {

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

} // End of extern "C"

#include "gpfmt_protobuf.h"

/* 
 * Maximum size string to support, affects allocation size of the tuple buffer.
 * Only used for variable length strings.  For strings with a declared typmod
 * we allow that size even if it is larger than this.
 */
#define MAX_FORMAT_STRING 4096

/*
 * Our format converts all NULLs to real values, for floats that value is NaN
 */
#define NULL_FLOAT8_VALUE get_float8_nan()

/*
 * Magic header for gpss message
 */
#define PROTBUF_MESSAGE_HEADER_MAGIC 0x12345678

typedef enum {
    ReadMessageHeader,
    ReadMessage,
    ReadFinish
} FormatterState;

typedef struct {
    FormatterState state;
    TupleDesc desc;
    Datum     *values;
    bool      *nulls;

    StringInfo buffer; // first 8 bytes is protobuf_message_header, remaining is data.

    FmgrInfo   *conv_functions;
    Oid        *typioparams;
} format_protobuf_state;

typedef struct {
    int magic;
    int length;
} protobuf_message_header;

static size_t readHeader(format_protobuf_state* myData, char* buf, size_t len) {
    size_t needed = sizeof(protobuf_message_header) - myData->buffer->len;
    size_t toread = len < needed ? len : needed;
    appendBinaryStringInfo(myData->buffer, buf, toread);
    return toread;
}

static bool isHeaderComplete(format_protobuf_state* myData) {
    return myData->buffer->len >= 8;
}

static protobuf_message_header* getMessageHeader(format_protobuf_state* myData) {
    return (protobuf_message_header*)myData->buffer->data;
}

static char* getMessageBuffer(format_protobuf_state* myData) {
    return myData->buffer->data + sizeof(protobuf_message_header);
}

static size_t getMessageBufferSize(format_protobuf_state* myData) {
    return myData->buffer->len - sizeof(protobuf_message_header);
}

static bool isMessageComplete(format_protobuf_state* myData) {
    protobuf_message_header* header = getMessageHeader(myData);
    return header->length == getMessageBufferSize(myData);
}

static size_t readData(format_protobuf_state* myData, char* buf, size_t len) {
    // Assuming myData->buffer already has sizeof(protobuf_message_header) bytes.
    protobuf_message_header* header = getMessageHeader(myData);
    size_t needed = header->length - getMessageBufferSize(myData);
    size_t toread = len < needed ? len : needed;
    appendBinaryStringInfo(myData->buffer, buf, toread);
    return toread;
}


static void
verify_supported_type(TupleDesc desc)
{
}

static format_protobuf_state* 
new_format_protobuf_state(FunctionCallInfo fcinfo)
{
    format_protobuf_state *fmt_state;
    TupleDesc desc = FORMATTER_GET_TUPDESC(fcinfo);
    verify_supported_type(desc);

    fmt_state = (format_protobuf_state*)palloc(sizeof(format_protobuf_state));
    fmt_state->state = ReadMessageHeader;
    fmt_state->desc = desc;
    
    int ncolumns = desc->natts;
    fmt_state->values  = (Datum*)palloc(sizeof(Datum) * ncolumns);
    fmt_state->nulls   = (bool*)palloc(sizeof(bool) * ncolumns);

    fmt_state->buffer = makeStringInfo();

    fmt_state->conv_functions = FORMATTER_GET_CONVERSION_FUNCS(fcinfo);
    fmt_state->typioparams = FORMATTER_GET_TYPIOPARAMS(fcinfo);    

    return fmt_state;
}

Datum 
formatter_import(PG_FUNCTION_ARGS)
{
    HeapTuple           tuple;
    TupleDesc           tupdesc;
    MemoryContext       m, oldcontext;
    format_protobuf_state           *myData;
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
    myData = (format_protobuf_state *) FORMATTER_GET_USER_CTX(fcinfo);
    
    if (myData == NULL)
    {
        myData = new_format_protobuf_state(fcinfo);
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
    
    /* =======================================================================
     *                            MAIN FORMATTING CODE
     *
     * Currently this code assumes:
     *  - Homogoneos hardware => No need to convert data to network byte order
     *  - Support for TEXT/VARCHAR/BPCHAR/FLOAT8 only
     *  - Length Prefixed strings
     *  - No end of record tags, checksums, or optimizations for alignment.
     *  - NULL values are cast to some sensible default value (NaN, "")
     *
     * ======================================================================= */

    /*
     * tuple data extraction is done in a separate memory context
     */
    m = FORMATTER_GET_PER_ROW_MEM_CTX(fcinfo);
    oldcontext = MemoryContextSwitchTo(m);

    while(myData->state != ReadFinish)
    {
        size_t remaining = data_len - data_cur;
        
        switch(myData->state)
        {
            case ReadMessageHeader:
            {
                size_t consumed = readHeader(myData, data_buf + data_cur, remaining);
                data_cur += consumed;
                FORMATTER_SET_DATACURSOR(fcinfo, data_cur);

                if (!isHeaderComplete(myData))
                {
                    MemoryContextSwitchTo(oldcontext);
                    FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);
                }

                protobuf_message_header* header = getMessageHeader(myData);
                
                if (header->magic != PROTBUF_MESSAGE_HEADER_MAGIC)
                {
                    ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Not a valid gpss message")));
                }

                enlargeStringInfo(myData->buffer, header->length + sizeof(protobuf_message_header));

                myData->state = ReadMessage;
                break;
            }
            case ReadMessage:
            {
                size_t consumed = readData(myData, data_buf + data_cur, remaining);
                data_cur += consumed;
                FORMATTER_SET_DATACURSOR(fcinfo, data_cur);

                if (isMessageComplete(myData))
                {
                    api::UnpackStatus status = api::SUCCESS;
                    PG_TRY();
                    {
                        // Get a complete message, unpack to myData->values and myData->nulls
                        status = api::UnpackData(myData, ncolumns, getMessageBuffer(myData), getMessageBufferSize(myData));
                        if (status != api::SUCCESS) {
                            switch (status) {
                                case api::PARSE_FAIL:
                                    ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Parse data failed")));
                                case api::COLUMN_MISMATCH:
                                    ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Column mismatch")));
                                case api::UNKNOWN_TYPE:
                                    ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Unknown type")));
                                default:
                                    ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Other error")));
                            }
                        }
                    }
                    PG_CATCH();
                    {
                        myData->state = ReadMessageHeader;
                        resetStringInfo(myData->buffer);
                        PG_RE_THROW();
                    }
                    PG_END_TRY();

                    resetStringInfo(myData->buffer);
                    myData->state = ReadFinish;
                }
                else
                {
                    MemoryContextSwitchTo(oldcontext);
                    FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);
                }
                break;
            }
            default:
                elog(ERROR, "Unknown state");
                break;
        }
    }

    if (myData->state == ReadFinish)
        myData->state = ReadMessageHeader;
    MemoryContextSwitchTo(oldcontext);

    /* ======================================================================= */

    FORMATTER_SET_DATACURSOR(fcinfo, data_cur);
    tuple = heap_form_tuple(tupdesc, myData->values, myData->nulls);
    FORMATTER_SET_TUPLE(fcinfo, tuple);
    FORMATTER_RETURN_TUPLE(tuple);
}

Datum
formatter_export(PG_FUNCTION_ARGS)
{
    elog(ERROR, "Not implemented");
}

/*
 * Below functions depend on database internal type and functions,
 * so put them here.
 */
namespace api{

void FillInt32Value(void* ctx, int index, int32 v)
{
    format_protobuf_state* mydata = (format_protobuf_state*)ctx;
    if (mydata->desc->attrs[index]->atttypid != INT2OID 
        && mydata->desc->attrs[index]->atttypid != INT4OID 
        && mydata->desc->attrs[index]->atttypid != INT8OID) {
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Type of column %s is not Integer", mydata->desc->attrs[index]->attname.data)));
    }
    if(mydata->desc->attrs[index]->atttypid == INT2OID && (v < -32768 || v > 32767)) {
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Smallint overflow, v = %d", v)));
    }
    mydata->values[index] = Int32GetDatum(v);
    mydata->nulls[index] = false;
}
void FillInt64Value(void* ctx, int index, int64 v)
{
    format_protobuf_state* mydata = (format_protobuf_state*)ctx;
    if (mydata->desc->attrs[index]->atttypid != INT2OID 
        && mydata->desc->attrs[index]->atttypid != INT4OID 
        && mydata->desc->attrs[index]->atttypid != INT8OID) {
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Type of column %s is not Integer", mydata->desc->attrs[index]->attname.data)));
    }
    if(mydata->desc->attrs[index]->atttypid == INT2OID && (v < -32768 || v > 32767)) {
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Smallint overflow, v = %lld", v)));
    }
    if(mydata->desc->attrs[index]->atttypid == INT4OID && (v < -2147483648 || v > 2147483647)) {
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Int overflow, v = %lld", v)));
    }
    mydata->values[index] = Int64GetDatum(v);
    mydata->nulls[index] = false;
}
void FillFloatValue(void* ctx, int index, float v)
{
    format_protobuf_state* mydata = (format_protobuf_state*)ctx;
    if(mydata->desc->attrs[index]->atttypid != FLOAT4OID) {
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Type of column %s is not FLOAT4", mydata->desc->attrs[index]->attname.data)));
    }
    mydata->values[index] = Float4GetDatum(v);
    mydata->nulls[index] = false;
}
void FillDoubleValue(void* ctx, int index, double v)
{
    format_protobuf_state* mydata = (format_protobuf_state*)ctx;
    if(mydata->desc->attrs[index]->atttypid != FLOAT8OID) {
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Type of column %s is not FLOAT8", mydata->desc->attrs[index]->attname.data)));
    }
    mydata->values[index] = Float8GetDatum(v);
    mydata->nulls[index] = false;
}
void FillBytesValue(void* ctx, int index, const void* buf, size_t len)
{
    format_protobuf_state* mydata = (format_protobuf_state*)ctx;
    if(mydata->desc->attrs[index]->atttypid != BYTEAOID) {
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Type of column %s is not BYTEA", mydata->desc->attrs[index]->attname.data)));
    }

    uint32 total = len + VARHDRSZ;
    bytea *result = (bytea *)palloc(total);
    memcpy(VARDATA(result), buf, len);
    SET_VARSIZE(result, total); /* actual length */

    mydata->values[index] = PointerGetDatum(result);
    mydata->nulls[index] = false;
}
void FillTimestampValue(void* ctx, int index, int64 second, int32 nano)
{
    format_protobuf_state* mydata = (format_protobuf_state*)ctx;
    if(mydata->desc->attrs[index]->atttypid != TIMESTAMPOID) {
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Type of column %s is not TIMESTAMP", mydata->desc->attrs[index]->attname.data)));
    }

    TimestampTz result = (TimestampTz)second -
        ((POSTGRES_EPOCH_JDATE - UNIX_EPOCH_JDATE) * SECS_PER_DAY);

    result = (result * USECS_PER_SEC) + nano / 1000;
    mydata->values[index] = TimestampGetDatum(result);
    mydata->nulls[index] = false;
}

void FillNullValue(void* ctx, int index)
{
    format_protobuf_state* myData = (format_protobuf_state*)ctx;
    myData->nulls[index] = true;
}

void FillOtherValue(void* ctx, int index, const void* buf, size_t len)
{
    //StringInfo data = makeStringInfo()
    //appendBinaryStringInfo(data, buf, len)
    format_protobuf_state* myData = (format_protobuf_state*)ctx;
    myData->values[index] = InputFunctionCall(&myData->conv_functions[index],
        (char*)buf, myData->typioparams[index], myData->desc->attrs[index]->atttypmod);
    myData->nulls[index] = false;
}

} // End of namespace api

