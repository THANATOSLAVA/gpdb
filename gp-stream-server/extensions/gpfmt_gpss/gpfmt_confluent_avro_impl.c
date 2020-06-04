#include "gpfmt_gpss.h"

#include "libserdes/serdes.h"
#include "libserdes/serdes-avro.h"

#include "gpfmt_confluent_avro.h"
#include "base64.h"

Datum confluent_avro_import(PG_FUNCTION_ARGS);

typedef struct {
    uint16_t magic;
    uint16_t flag;
    uint32_t length;
} confluent_avro_message_header;

typedef int (*get_bytes_fun_p)(const avro_value_iface_t *iface, const void *self, const void **buf, size_t *size);

static int get_bytes_as_base64(const avro_value_iface_t *iface, const void *self, const void **buf, size_t *size);
static inline get_bytes_fun_p set_avro_get_bytes_hook(confluent_avro_state *state);
static inline void reset_avro_get_bytes_hook(get_bytes_fun_p old_get_bytes_ptr);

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

/* TODO: There is a same name get_arg_bytes_to_base64 function in kv_confluent_avro.c
 * which is doing almost the same thing. But they take different input arguments. They
 * should be merged eventually as well as the get_schema_url. */
static bool
get_arg_bytes_to_base64(FunctionCallInfo fcinfo)
{
    int nargs = FORMATTER_GET_NUM_ARGS(fcinfo);
    bool ret = false;
    char *expected_key = "bytes_to_base64";
    for (int i = 1; i <= nargs; i++)
    {
        const char* key = FORMATTER_GET_NTH_ARG_KEY(fcinfo, i);
        if (strcmp(key, expected_key) == 0)
        {
            const char *val = FORMATTER_GET_NTH_ARG_VAL(fcinfo, i);
            if (strcmp(val, "1") == 0)
            {
                ret = true;
            }
            break;
        }
    }
    return ret;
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
    fmt_state->schema_url = get_schema_url(fcinfo);
    fmt_state->bytes_to_base64 = get_arg_bytes_to_base64(fcinfo);
    fmt_state->serdes = new_serdes(fmt_state->schema_url);
    return fmt_state;
}

/* Function to replace the default avro avro_generic_bytes_get.
 * When converting avro to json, the function pointer of get_bytes will called to
 * return the bytes data as a string if possible. By replacing the function pointer
 * the byte data will be encoded into a base64 string. This wouldn't be a feasible
 * solution in multi-thread situation. But since PG is using a single thread model,
 * doing this is safe and easy. */
static int
get_bytes_as_base64(const avro_value_iface_t *iface, const void *vself,
        const void **buf, size_t *size)
{
    const avro_raw_string_t  *self = (const avro_raw_string_t *) vself;
    const char* src = avro_raw_string_get(self);
    size_t src_len = avro_raw_string_length(self);
    size_t len = base64_enc_len(src, src_len);
    if (buf != NULL)
    {
        /* We don't have a suitable place to do pfree. So let the
         * MemoryContext handle the dealloc. */
        char* dst = palloc(len);
        base64_encode(src, src_len, dst);
        *buf = dst;
    }
    if (size != NULL)
    {
        *size = len;
    }
    return 0;
}

/* Replace the default avro get_bytes function pointer if the bytes_to_base64 is true.
 * The return value is the old get_bytes function pointer. Returns NULL if the pointer
 * is not replaced. */
static inline get_bytes_fun_p set_avro_get_bytes_hook(confluent_avro_state *state)
{
    void *old_get_bytes_ptr = NULL;
    if (state->bytes_to_base64)
    {
        avro_value_iface_t*  bytes_iface = avro_generic_bytes_class();
        old_get_bytes_ptr = bytes_iface->get_bytes;
        bytes_iface->get_bytes = get_bytes_as_base64;
    }
    return old_get_bytes_ptr;
}

/* Reset the get_bytes function pointer to the given argument if it is not NULL. */
static inline void reset_avro_get_bytes_hook(get_bytes_fun_p old_get_bytes_ptr)
{
    if (old_get_bytes_ptr)
    {
        avro_value_iface_t*  bytes_iface = avro_generic_bytes_class();
        bytes_iface->get_bytes = old_get_bytes_ptr;
    }
}

void
unpack_confluent_avro(char *msgbuf, int msglen, confluent_avro_state *state){
    //extract avro value
    avro_value_t avro = {NULL, NULL};
    serdes_err_t err;
    char errstr[512];
    char *json = NULL;
    serdes_schema_t *schema;
    get_bytes_fun_p old_get_bytes_ptr = NULL;

    PG_TRY();
    {
        old_get_bytes_ptr = set_avro_get_bytes_hook(state);
        err = serdes_deserialize_avro(state->serdes, &avro, &schema,
                                      msgbuf, msglen,
                                      errstr, sizeof(errstr));
        if (err)
            ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
                            errmsg("Deserialize avro data failed, got error from libserdes: %s", errstr)));
        // avro to json
        if (avro_value_to_json(&avro, 1, &json) != 0)
            ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
                            errmsg("avro_value_to_json: %s", avro_strerror())));

        Datum v = PointerGetDatum(cstring_to_text(json));

        state->values[0] = v;
        state->nulls[0] = false;
    }
    PG_CATCH();
    {
        if (avro.iface && avro.self) avro_value_decref(&avro);
        if (json) free(json);
        reset_avro_get_bytes_hook(old_get_bytes_ptr);
        PG_RE_THROW();
    }
    PG_END_TRY();
    if (avro.iface && avro.self) avro_value_decref(&avro);
    if (json) free(json);
    reset_avro_get_bytes_hook(old_get_bytes_ptr);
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
