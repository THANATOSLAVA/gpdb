#include "gpfmt_multi_container.h"

/* Do the module magic dance */
//PG_MODULE_MAGIC;
//PG_FUNCTION_INFO_V1(multi_container_import);

Datum multi_container_import(PG_FUNCTION_ARGS);

/*
 * Magic header for avro message
 */

typedef struct {
    uint16 magic;
#ifdef WORDS_BIGENDIAN
    uint16 reserved: 13;
    uint16 has_meta : 1;
    uint16 has_key : 1;
    uint16 has_value : 1;
#else
    uint16 has_value : 1;
    uint16 has_key : 1;
    uint16 has_meta : 1;
    uint16 reserved: 13;
#endif
    uint32 length;
} multi_container_message_header;

#define IS_MULTI_CONTAINER_MESSAGE(x) ((x->magic) == MULTI_CONTAINER_MESSAGE_HEADER_MAGIC)

typedef multi_container_message_header multi_container_component_header;

/*
 * Wire format
 * 4 bytes magic: VKFK
 * 4 bytes length (total_len)
 * 4 bytes magic for kafka key
 * 4 bytes length for kafka key (key_len)
 * key_len bytes payload for kafka key
 * 4 bytes magic for kafka value
 * 4 bytes length for kafka value (value_len)
 * value_len bytes payload for kafka value
 *
 * total_len = key_len + 8 + value_len + 8
 */

typedef struct format_multi_container_state {
    int key_columns;
    int value_columns;

    formatter_parameter* key_parameters;
    int key_parameter_count;

    formatter_parameter* value_parameters;
    int value_parameter_count;

    void* key_user_data;
    void* value_user_data;
} format_multi_container_state;

void init_formatter_context(formatter_context* context)
{
    context->desc = NULL;
    context->values = NULL;
    context->nulls = NULL;
    context->conv_functions = NULL;
    context->typioparams = NULL;
    context->parameters = NULL;
    context->parameter_count = 0;
    context->formatter_context = NULL;
    context->user_data = NULL;
}

const char key_prefix[4] = "key_";
const char value_prefix[6] = "value_";

static format_multi_container_state*
build_multi_container_state(FunctionCallInfo fcinfo)
{
    format_multi_container_state* state = (format_multi_container_state*)palloc(sizeof(format_multi_container_state));
    state->key_user_data = NULL;
    state->value_user_data = NULL;
    state->key_columns = 0;
    state->value_columns = 0;

    state->key_parameter_count = 0;
    state->value_parameter_count = 0;

    int nargs = FORMATTER_GET_NUM_ARGS(fcinfo);
    for (int i = 1; i <= nargs; i++)
    {
        char* key = FORMATTER_GET_NTH_ARG_KEY(fcinfo, i);
        if (strncmp(key, key_prefix, sizeof(key_prefix)) == 0)
        {
            state->key_parameter_count++;
        }
        else if (strncmp(key, value_prefix, sizeof(value_prefix)) == 0)
        {
            state->value_parameter_count++;
        }
    }

    state->key_parameters = palloc(state->key_parameter_count * sizeof(formatter_parameter));
    state->value_parameters = palloc(state->value_parameter_count * sizeof(formatter_parameter));
    int key_parameter_count = 0;
    int value_parameter_count = 0;

    for (int i = 1; i <= nargs; i++)
    {
        char* key = FORMATTER_GET_NTH_ARG_KEY(fcinfo, i);
        char* value = FORMATTER_GET_NTH_ARG_VAL(fcinfo, i);
        if (strncmp(key, key_prefix, sizeof(key_prefix)) == 0)
        {
            key += sizeof(key_prefix);
            if (strcmp(key, "columns") == 0)
            {
                if (sscanf(value, "%d", &state->key_columns) != 1)
                {
                    elog(ERROR, "Invalid value for key_columns: %s", value);
                }
            }
            state->key_parameters[key_parameter_count].key = key;
            state->key_parameters[key_parameter_count].value = value;
            key_parameter_count++;
        }
        else if (strncmp(key, value_prefix, sizeof(value_prefix)) == 0)
        {
            key += sizeof(value_prefix);
            if (strcmp(key, "columns") == 0)
            {
                if (sscanf(value, "%d", &state->value_columns) != 1)
                {
                    elog(ERROR, "Invalid value for value_columns: %s", value);
                }
            }

            state->value_parameters[value_parameter_count].key = key;
            state->value_parameters[value_parameter_count].value = value;
            value_parameter_count++;
        }
    }

    if (state->key_columns == 0 && state->value_columns == 0)
    {
        elog(ERROR, "Must specify either key_columns or value_columns");
    }

    TupleDesc desc = FORMATTER_GET_TUPDESC(fcinfo);
    if (state->key_columns + state->value_columns != desc->natts)
    {
        elog(ERROR, "Incorrect key_columns or value_columns");
    }

    return state;
}

static int
consume_component(multi_container_component_header* header, char* buf, formatter_context* context)
{
    switch(header->magic)
    {
        case CONFLUENT_AVRO_MESSAGE_HEADER_MAGIC:
            consume_confluent_avro(buf, header->length, context);
            break;
        case JSON_MESSAGE_HEADER_MAGIC:
            consume_json(buf, header->length, context);
            break;
        case DELIMITER_MESSAGE_HEADER_MAGIC:
            consume_delimited(buf, header->length, context);
            break;
        case BINARY_MESSAGE_HEADER_MAGIC:
            consume_binary(buf, header->length, context);
            break;
        default:
            ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("unknown formatter magic")));
            break;
    }
    return 0;
}


Datum
multi_container_import(PG_FUNCTION_ARGS)
{
    char*       data_buf;
    HeapTuple   tuple;
    size_t      data_cur;
    size_t      data_len;
    size_t      payload_len;

    int         ncolumns;
    TupleDesc   desc;
    Datum*      values;
    bool*       nulls;

    formatter_context context;
    MemoryContext per_row_context, old_context;

    init_formatter_context(&context);

    /* Must be called via the external table format manager */
    if (!CALLED_AS_FORMATTER(fcinfo))
        elog(ERROR, "multi_container_import: not called by format manager");

    format_multi_container_state* state = (format_multi_container_state*)FORMATTER_GET_USER_CTX(fcinfo);
    if (state == NULL)
    {
        state = build_multi_container_state(fcinfo);
        FORMATTER_SET_USER_CTX(fcinfo, state);
    }

    /* get our input data buf and number of valid bytes in it */
    data_buf = FORMATTER_GET_DATABUF(fcinfo);
    data_len = FORMATTER_GET_DATALEN(fcinfo);
    data_cur = FORMATTER_GET_DATACURSOR(fcinfo);

    data_buf += data_cur;
    data_len -= data_cur;

    /* 8 bytes header */
    if (data_len < sizeof(multi_container_message_header))
    {
        FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);
    }

    multi_container_message_header* header = (multi_container_message_header*)data_buf;
    if (!IS_MULTI_CONTAINER_MESSAGE(header))
    {
        FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf, sizeof(header->magic)); /* Skip 4 bytes */
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Not a valid kafka message")));
    }
    payload_len = header->length;

    if (payload_len == 0)
    {
        FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf, sizeof(multi_container_message_header)); /* Skip 8 bytes */
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Zero length kafka kay value data")));
    }

    if (data_len < payload_len + sizeof(multi_container_message_header))
    {
        FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);
    }
    data_cur += sizeof(multi_container_message_header) + payload_len;
    FORMATTER_SET_DATACURSOR(fcinfo, data_cur);

    per_row_context = FORMATTER_GET_PER_ROW_MEM_CTX(fcinfo);
    old_context = MemoryContextSwitchTo(per_row_context);

    desc = FORMATTER_GET_TUPDESC(fcinfo);
    context.conv_functions = FORMATTER_GET_CONVERSION_FUNCS(fcinfo);
    context.typioparams = FORMATTER_GET_TYPIOPARAMS(fcinfo);
    context.formatter_context = old_context;

    ncolumns = desc->natts;
    values = palloc0(sizeof(Datum) * ncolumns);
    nulls = palloc0(sizeof(bool) * ncolumns);
    /* Set nulls as true by default, it will be overridden if not null */
    for (int i = 0; i < ncolumns; i++) {
        nulls[i] = true;
    }

    char* msgbuf = data_buf + sizeof(multi_container_message_header);

    if (header->has_key)
    {
        context.user_data = state->key_user_data;
        context.parameter_count = state->key_parameter_count;
        context.parameters = state->key_parameters;
        context.values = values;
        context.nulls = nulls;
        context.desc = CreateTupleDesc(state->key_columns, true, desc->attrs);

        /* Start consuming key payload. */
        multi_container_component_header* key_header = (multi_container_component_header*)msgbuf;
        msgbuf += sizeof(multi_container_component_header);

        consume_component(key_header, msgbuf, &context);
        msgbuf += key_header->length;

        /* Decrease payload_len, we will check if it matches key value length later. */
        payload_len -= sizeof(multi_container_component_header) + key_header->length;
        state->key_user_data = context.user_data;
    }

    if (header->has_value)
    {
        context.user_data = state->value_user_data;
        context.parameter_count = state->value_parameter_count;
        context.parameters = state->value_parameters;
        context.typioparams += state->key_columns;
        context.conv_functions += state->key_columns;
        context.values = values + state->key_columns;
        context.nulls = nulls + state->key_columns;
        context.desc = CreateTupleDesc(ncolumns - state->key_columns, true,
            desc->attrs + state->key_columns);

        /* Start consuming value payload. */
        multi_container_component_header* value_header = (multi_container_component_header*)msgbuf;
        msgbuf += sizeof(multi_container_component_header);

        consume_component(value_header, msgbuf, &context);
        msgbuf += value_header->length;

        /* Decrease payload_len, we will check if it matches key value length later. */
        payload_len -= sizeof(multi_container_component_header) + value_header->length;
        state->value_user_data = context.user_data;
    }

    if (payload_len != 0)
    {
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("payload length mismatch")));
    }

    /* heap_form_tuple must use upper level MemoryContext */
    MemoryContextSwitchTo(old_context);

    /* Combine key and value columns into tuple */
    tuple = heap_form_tuple(desc, values, nulls);

    FORMATTER_SET_TUPLE(fcinfo, tuple);
    FORMATTER_RETURN_TUPLE(tuple);
}
