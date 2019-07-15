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


typedef struct {
    TupleDesc desc;
    Datum     *values;
    bool      *nulls;

    FmgrInfo   *conv_functions;
    Oid        *typioparams;
} format_protobuf_state;

typedef struct {
    int magic;
    int length;
} protobuf_message_header;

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
    fmt_state->desc = desc;

    int ncolumns = desc->natts;
    fmt_state->values  = (Datum*)palloc(sizeof(Datum) * ncolumns);
    fmt_state->nulls   = (bool*)palloc(sizeof(bool) * ncolumns);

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

    //check if data_buf contains complete header
    if (data_len - data_cur < sizeof(protobuf_message_header))
    {
        MemoryContextSwitchTo(oldcontext);
        FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);
    }

    protobuf_message_header* header = (protobuf_message_header*)(data_buf + data_cur);
    data_cur += sizeof(protobuf_message_header);

    if (header->magic != PROTBUF_MESSAGE_HEADER_MAGIC)
    {
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Not a valid gpss message")));
    }
    //check if data_buf contains complete message
    if (data_len - data_cur < header->length)
    {
        MemoryContextSwitchTo(oldcontext);
        FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);
    }
    FORMATTER_SET_DATACURSOR(fcinfo, data_cur + header->length);
    //UnpackData from the data_buf
    api::UnpackStatus status = api::SUCCESS;
    PG_TRY();
    {
        // Get a complete message, unpack to myData->values and myData->nulls
        status = api::UnpackData(myData, ncolumns, data_buf + data_cur, header->length);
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
Timestamp AddLocalTimeZoneOffset(TimestampTz timestamp)
{
    Timestamp result;
    struct pg_tm tt;
    fsec_t fsec;
    int tz;

    if (TIMESTAMP_NOT_FINITE(timestamp))
        result = timestamp;
    else
    {
        if (timestamp2tm(timestamp, &tz, &tt, &fsec, NULL, NULL) != 0)
            ereport(ERROR,
                (errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
                 errmsg("timestamp2tm: timestamp out of range")));
        if (tm2timestamp(&tt, fsec, NULL, &result) != 0)
            ereport(ERROR,
                (errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
                 errmsg("tm2timestamp: timestamp out of range")));
    }
    return result;
}
void FillTimestampValue(void* ctx, int index, int64 second, int32 nano)
{
    format_protobuf_state* mydata = (format_protobuf_state*)ctx;
    int64 result = second - ((POSTGRES_EPOCH_JDATE - UNIX_EPOCH_JDATE) * SECS_PER_DAY);
    TimestampTz ttz = (TimestampTz)((result * USECS_PER_SEC) + nano / 1000);
    switch(mydata->desc->attrs[index]->atttypid) {
    case TIMESTAMPOID:
        mydata->values[index] = TimestampGetDatum(AddLocalTimeZoneOffset(ttz));
        break;
    case TIMESTAMPTZOID:
        mydata->values[index] = TimestampTzGetDatum(ttz);
        break;
    default:
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Type of column %s is not TIMESTAMP", mydata->desc->attrs[index]->attname.data)));
        break;
    }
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

