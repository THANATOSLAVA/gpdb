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
#include "gpfmt_confluent_avro.h"

Datum confluent_avro_import(PG_FUNCTION_ARGS);
/*
 * Magic header for avro message
 */
#define CONFLUENT_AVRO_MESSAGE_HEADER_MAGIC 'AVSR'

typedef struct {
    int magic;
    int length;
} confluent_avro_message_header;

static char*
get_schema_url(FunctionCallInfo fcinfo)
{
    StringInfo schema_url = makeStringInfo();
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
        elog(ERROR, "confluent_avro: Missing schema registry url\n");

    return schema_url->data;
}

serdes_t*
new_serdes(char *schema_registry_url)
{
    serdes_conf_t *sconf;
    sconf = serdes_conf_new(NULL, 0,
                            "schema.registry.url", schema_registry_url,
                            NULL);
    char errstr[512];
    serdes_t *serdes = serdes_new(sconf, errstr, sizeof(errstr));
    if (!serdes)
        elog(ERROR, "confluent_avro: Failed to create serdes handle: %s\n", errstr);

    return serdes;
}

static confluent_avro_state*
new_confluent_avro_state(FunctionCallInfo fcinfo){
    confluent_avro_state *fmt_state;
    TupleDesc desc = FORMATTER_GET_TUPDESC(fcinfo);

    fmt_state = (confluent_avro_state*)palloc(sizeof(confluent_avro_state));
    fmt_state->desc = desc;

    int ncolumns = desc->natts;
    fmt_state->values  = (Datum*)palloc(sizeof(Datum) * ncolumns);
    fmt_state->nulls   = (bool*)palloc(sizeof(bool) * ncolumns);
    fmt_state->schema_url =get_schema_url(fcinfo);
    fmt_state->serdes = new_serdes(fmt_state->schema_url);
    return fmt_state;
}

void
unpack_confluent_avro(char *msgbuf, int msglen, confluent_avro_state *state){
    //extract avro value
    avro_value_t avro;
    serdes_err_t err;
    char errstr[512];
    serdes_schema_t *schema;
    PG_TRY();
    {
        err = serdes_deserialize_avro(state->serdes, &avro, &schema,
                                      msgbuf, msglen,
                                      errstr, sizeof(errstr));
        if (err)
            ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
                            errmsg("Deserialize avro data failed, got error from libserdes: %s", errstr)));
        // avro to json
        char *json;
        if (avro_value_to_json(&avro, 1, &json) != 0)
            ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
                            errmsg("avro_value_to_json: %s", avro_strerror())));

        Datum v = PointerGetDatum(cstring_to_text(json));
        free(json);

        state->values[0] = v;
        state->nulls[0] = false;
    }
    PG_CATCH();
    {
        PG_RE_THROW();
    }
    PG_END_TRY();
}

Datum
confluent_avro_import(PG_FUNCTION_ARGS)
{
    HeapTuple             tuple;
    TupleDesc             tupdesc;
    MemoryContext         currentcontext, oldcontext;
    char                  *data_buf;
    size_t                data_cur;
    size_t                data_len;
    confluent_avro_state  *state;

    /* Must be called via the external table format manager */
    if (!CALLED_AS_FORMATTER(fcinfo))
        elog(ERROR, "confluent_avro_import: not called by format manager");

    tupdesc = FORMATTER_GET_TUPDESC(fcinfo);

    if (tupdesc->natts != 1 || tupdesc->attrs[0]->atttypid != JSONOID)
        elog(ERROR, "confluent_avro_import: only support single json column");

    state = (confluent_avro_state *) FORMATTER_GET_USER_CTX(fcinfo);

    if (state == NULL)
    {
        state = new_confluent_avro_state(fcinfo);
        FORMATTER_SET_USER_CTX(fcinfo, state);
    }


    /* get our input data buf and number of valid bytes in it */
    data_buf = FORMATTER_GET_DATABUF(fcinfo);
    data_len = FORMATTER_GET_DATALEN(fcinfo);
    data_cur = FORMATTER_GET_DATACURSOR(fcinfo);

    if (data_len - data_cur < sizeof(confluent_avro_message_header))
        FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);

    confluent_avro_message_header* header = (confluent_avro_message_header*) (data_buf + data_cur);
    if (header->magic != CONFLUENT_AVRO_MESSAGE_HEADER_MAGIC)
    {
        FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf + data_cur, 4); /* Skip 4 bytes */
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Not a valid confluent avro message")));
    }

    if (header->length == 0)
    {
        FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf + data_cur, sizeof(confluent_avro_message_header));
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Zero length confluent avro message")));
    }

    data_cur += sizeof(confluent_avro_message_header);
    if (data_len - data_cur < header->length)
        FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);

    /* Skip header */
    FORMATTER_SET_DATACURSOR(fcinfo, data_cur);
    /*
     * tuple data extraction is done in a separate memory context
     */
    currentcontext = FORMATTER_GET_PER_ROW_MEM_CTX(fcinfo);
    oldcontext = MemoryContextSwitchTo(currentcontext);

    char* msgbuf = data_buf + data_cur;
    int msglen = header->length;

    PG_TRY();
    {
        unpack_confluent_avro(msgbuf, msglen, state);
    }
    PG_CATCH();
    {
        FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf + data_cur, header->length);
        MemoryContextSwitchTo(oldcontext);
        PG_RE_THROW();
    }
    PG_END_TRY();
    FORMATTER_SET_DATACURSOR(fcinfo, data_cur + header->length);

    /* ======================================================================= */

    MemoryContextSwitchTo(oldcontext);
    tuple = heap_form_tuple(tupdesc, state->values, state->nulls);
    FORMATTER_SET_TUPLE(fcinfo, tuple);
    FORMATTER_RETURN_TUPLE(tuple);
}
