#include "gpfmt_multi_container.h"
#include "gpfmt_delimiter.h"

static char*
get_delimiter(formatter_context* context)
{
    char* delimiter = NULL;
    for (int i = 1; i < context->parameter_count; i++)
    {
        const char* key = context->parameters[i].key;
        if (strcmp(key, "delimiter") == 0){
            delimiter = context->parameters[i].value;
            break;
        }
    }
    if (delimiter == NULL || delimiter[0] == '\0')
    {
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("kv_delimited: Missing delimiter")));
    }
    return delimiter;

}

static format_delimiter_state*
build_delimiter_state(formatter_context* context)
{
    format_delimiter_state* state = (format_delimiter_state*)context->user_data;
    if (state == NULL)
    {
         MemoryContext old;
         old = MemoryContextSwitchTo(context->formatter_context);
         state = (format_delimiter_state*)palloc(sizeof(format_delimiter_state));
         state->delimiter = get_delimiter(context);
         state->escape = NULL;
         state->quote = NULL;
         state->eol = NULL;
         state->eol_prefix = NULL;
         state->nColumns = context->desc->natts;
         state->quote_delimiter = NULL;
         state->quote_eol = NULL;
         state->length = 0;
         state->situation = WITHOUT_QUOTE;
         state->current_pos = 0;
         state->external_encoding = 0;
         state->enc_conversion_proc = NULL;
         context->user_data = state;
         MemoryContextSwitchTo(old);
    }
    state->conv_functions = context->conv_functions;
    state->desc = context->desc;
    state->typioparams = context->typioparams;
    state->values = context->values;
    state->nulls = context->nulls;
    return state;
}

void
consume_delimited(char* buf, int len, formatter_context* context)
{
    if (context == NULL)
        elog(ERROR, "consume_delimited: Formatter context is NULL");
    format_delimiter_state* state = build_delimiter_state(context);
    unpack_delimited(buf,len,state);
}
