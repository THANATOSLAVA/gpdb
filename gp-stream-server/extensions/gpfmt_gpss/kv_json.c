#include "gpfmt_multi_container.h"
#include "gpfmt_json.h"
#ifdef JSONBOID
#include "types/gp_jsonb.h"
#endif

static format_json_state*
build_json_state(formatter_context* context)
{
    format_json_state *state = (format_json_state *)context->user_data;

    if (state == NULL)
    {
        if (context->desc->natts != 1 || (
#ifdef JSONBOID
                    TupleDescAttr(context->desc, 0)->atttypid != JSONBOID &&
                    !checkIsGpjsonbType(TupleDescAttr(context->desc, 0)->atttypid) &&
#endif
                    TupleDescAttr(context->desc, 0)->atttypid != JSONOID))
            elog(ERROR, "consume_json: only support single json/jsonb column");

        MemoryContext old;
        old = MemoryContextSwitchTo(context->formatter_context);
        state = (format_json_state*)palloc(sizeof(format_json_state));
        state->buf = makeStringInfo();
        context->user_data = state;
        MemoryContextSwitchTo(old);
    }
    state->desc = context->desc;
    state->conv_functions = context->conv_functions;
    state->typioparams = context->typioparams;
    state->values = context->values;
    state->nulls = context->nulls;

    return state;
}

void consume_json(char* buf, int len, formatter_context* context)
{
    format_json_state *state = build_json_state(context);
    unpack_json(state, buf, len);
}
