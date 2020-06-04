#include "gpfmt_multi_container.h"

#include "gpfmt_confluent_avro.h"

static char*
getSchemaUrl(formatter_context* context)
{
    StringInfo schema_url = makeStringInfo();
    char  schema_url_key[20];
    int postfix = 0;
    while (true)
    {
        bool found = false;
        for (int i = 1; i < context->parameter_count; i++)
        {
            const char* key = context->parameters[i].key;
            sprintf(schema_url_key, "schema_url_%d", postfix);

            if (strcmp(key, schema_url_key) == 0)
            {
                appendStringInfoString(schema_url, context->parameters[i].value);
                found = true;
                postfix++;
                break;
            }
        }
        if (!found)
            break;
    }

    if (schema_url->len == 0)
        elog(ERROR, "kv_confluent_avro: Missing schema registry url\n");

    return schema_url->data;
}

static bool
get_arg_bytes_to_base64(formatter_context* context)
{
    bool ret = false;
    char *expected_key = "bytes_to_base64";
    for (int i = 1; i < context->parameter_count; i++)
    {
        const char* key = context->parameters[i].key;
        if (strcmp(key, expected_key) == 0)
        {
            const char *val = context->parameters[i].value;
            if (strcmp(val, "1") == 0) {
                ret = true;
            }
            break;
        }
    }
    return ret;
}

static confluent_avro_state*
build_confluent_avro_state(formatter_context* context)
{
    confluent_avro_state *state = (confluent_avro_state *)context->user_data;
    if (state==NULL)
    {
        MemoryContext old;
        old = MemoryContextSwitchTo(context->formatter_context);
        state = (confluent_avro_state*)palloc(sizeof(confluent_avro_state));
        state->schema_url = getSchemaUrl(context);
        state->bytes_to_base64 = get_arg_bytes_to_base64(context);
        context->user_data = state;
        state->serdes = new_serdes(state->schema_url);
        MemoryContextSwitchTo(old);
    }
    state->desc = context->desc;
    state->values = context->values;
    state->nulls = context->nulls;
    return state;

}

void
consume_confluent_avro(char* buf, int len, formatter_context* context)
{
   if (context == NULL)
        elog(ERROR, "consume_confluent_avro: Formatter context is NULL");
    confluent_avro_state *state = build_confluent_avro_state(context);
    unpack_confluent_avro(buf, len, state);
}

