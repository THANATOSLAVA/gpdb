
#include "postgres.h"

#include "fmgr.h"
#include "funcapi.h"

#include "access/formatter.h"
#include "catalog/pg_proc.h"
#include "utils/builtins.h"
#include "utils/memutils.h"
#include "utils/typcache.h"
#include "utils/syscache.h"
#include "lib/stringinfo.h"

#include "libserdes/serdes.h"
#include "libserdes/serdes-avro.h"

/* Do the module magic dance */
PG_MODULE_MAGIC;
PG_FUNCTION_INFO_V1(confluent_avro_import);

Datum confluent_avro_import(PG_FUNCTION_ARGS);
/*
 * Magic header for avro message
 */
#define AVRO_MESSAGE_HEADER_MAGIC 'AVRO'

typedef struct {
    int magic;
    int length;
} confluent_avro_message_header;

static char*
get_schema_url(FunctionCallInfo fcinfo)
{
    StringInfo schema_url = makeStringInfo ();
    int nargs = FORMATTER_GET_NUM_ARGS(fcinfo);
    char  schema_url_key[20];
    int postfix = 0;
    while (true)
    {
        bool found = false;
        for (int i = 1; i <= nargs; i++)
        {
            const char* key = FORMATTER_GET_NTH_ARG_KEY(fcinfo, i);
            sprintf(schema_url_key, "schema_url_%d", postfix);

            if (strcmp(key, schema_url_key) == 0)
            {
                appendStringInfoString(schema_url, FORMATTER_GET_NTH_ARG_VAL(fcinfo, i));
                found = true;
                postfix++;
                break;
            }
        }
        if (!found)
            break;
    }

    if (schema_url->len == 0)
        elog(ERROR, "Missing schema registry url\n");

    return schema_url->data;
}

static serdes_t*
new_serdes(FunctionCallInfo fcinfo)
{
    char* schema_registry_url = get_schema_url(fcinfo);
    serdes_conf_t *sconf;
    sconf = serdes_conf_new(NULL, 0,
                            "schema.registry.url", schema_registry_url,
                            NULL);
    char errstr[512];
    serdes_t *serdes = serdes_new(sconf, errstr, sizeof(errstr));
    if (!serdes)
        elog(ERROR, "Failed to create serdes handle: %s\n", errstr);

    return serdes;
}

Datum
confluent_avro_import(PG_FUNCTION_ARGS)
{
    HeapTuple           tuple;
    TupleDesc           tupdesc;
    MemoryContext       currentcontext, oldcontext;
    serdes_t            *serdes;
    char                *data_buf;
    int                 ncolumns = 0;
    size_t              data_cur;
    size_t              data_len;

    /* Must be called via the external table format manager */
    if (!CALLED_AS_FORMATTER(fcinfo))
        elog(ERROR, "confluent_avro_import: not called by format manager");

    tupdesc = FORMATTER_GET_TUPDESC(fcinfo);

    if (tupdesc->natts != 1 || tupdesc->attrs[0]->atttypid != JSONOID)
        elog(ERROR, "confluent_avro_import: only support single json column");

    /* Get our internal description of the formatter */
    ncolumns = tupdesc->natts;

    /* get our input data buf and number of valid bytes in it */
    data_buf = FORMATTER_GET_DATABUF(fcinfo);
    data_len = FORMATTER_GET_DATALEN(fcinfo);
    data_cur = FORMATTER_GET_DATACURSOR(fcinfo);


    if (data_len - data_cur < sizeof(confluent_avro_message_header))
        FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);

    confluent_avro_message_header* header = (confluent_avro_message_header*) (data_buf + data_cur);
    data_cur += sizeof(confluent_avro_message_header);
    if (header->magic != AVRO_MESSAGE_HEADER_MAGIC)
        elog(ERROR, "Not a valid confluent avro message");

    if (header->length == 0)
        elog(ERROR, "Zero length confluent avro message");

    if (data_len - data_cur < header->length)
        FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);

    /*
     * tuple data extraction is done in a separate memory context
     */
    currentcontext = FORMATTER_GET_PER_ROW_MEM_CTX(fcinfo);
    oldcontext = MemoryContextSwitchTo(currentcontext);

    serdes = new_serdes(fcinfo);
    char* msgbuf = data_buf + data_cur;
    int msglen = header->length;
    FORMATTER_SET_DATACURSOR(fcinfo, data_cur +  header->length);
    Datum v;
    PG_TRY();
    {
        //extract avro value
        avro_value_t avro;
        serdes_err_t err;
        char errstr[512];
        serdes_schema_t *schema;
        err = serdes_deserialize_avro(serdes, &avro, &schema,
                msgbuf, msglen,
                errstr, sizeof(errstr));
        if (err)
            ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
                        errmsg("Parse data failed %s", errstr)));
        // avro to json
        char* json;
        if (avro_value_to_json(&avro, 1, &json) != 0)
            ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
                            errmsg("avro_value_to_json: %s", avro_strerror())));

        v = PointerGetDatum(cstring_to_text(json));
        free(json);
    }
    PG_CATCH();
    {
        serdes_destroy(serdes);
        MemoryContextSwitchTo(oldcontext);
        PG_RE_THROW();
    }
    PG_END_TRY();

    /* ======================================================================= */
    serdes_destroy(serdes);
    MemoryContextSwitchTo(oldcontext);
    bool isnull = false;
    tuple = heap_form_tuple(tupdesc, &v, &isnull);
    FORMATTER_SET_TUPLE(fcinfo, tuple);
    FORMATTER_RETURN_TUPLE(tuple);
}
