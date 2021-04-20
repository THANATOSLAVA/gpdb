#include "gpfmt_multi_container.h"
#include "gpfmt_json.h"
#include "types/gp_jsonb.h"

static format_json_state*
build_json_state(formatter_context* context)
{
    format_json_state *state = (format_json_state *)context->user_data;

    if (state == NULL)
    {
        MemoryContext old;
        old = MemoryContextSwitchTo(context->formatter_context);
        state = (format_json_state*)palloc(sizeof(format_json_state));
        state->buf = makeStringInfo();
        context->user_data = state;
        MemoryContextSwitchTo(old);
    }
    state->values = context->values;
    state->nulls = context->nulls;

    return state;
}

void consume_json(char* buf, int len, formatter_context* context)
{
    if (context->desc->natts != 1 || (
#ifdef JSONBOID
            context->desc->attrs[0]->atttypid != JSONBOID &&
            context->desc->attrs[0]->atttypid != gp_jsonb_typeoid() &&
#endif
            context->desc->attrs[0]->atttypid != JSONOID))
        elog(ERROR, "consume_json: only support single json/jsonb column");

    format_json_state *state = build_json_state(context);
    state->desc = context->desc;
    state->conv_functions = context->conv_functions;
    state->typioparams = context->typioparams;
    unpack_json(state, buf, len);
}
