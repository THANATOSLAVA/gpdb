#include "gpfmt_multi_container.h"
#include "gpfmt_binary.h"
#include "utils/lsyscache.h"

static format_binary_state*
build_binary_state(formatter_context* context)
{
    Oid in_func_oid;
    int index = 0;
    format_binary_state *state = (format_binary_state *)context->user_data;

    if (state == NULL)
    {
        MemoryContext old;
        old = MemoryContextSwitchTo(context->formatter_context);
        state = (format_binary_state*)palloc(sizeof(format_binary_state));
        context->user_data = state;
        MemoryContextSwitchTo(old);
    }
    //desc,typioparams,values,nulls are created in PER_ROW_MEM context
    state->desc = context->desc;
    state->typioparams = context->typioparams;
    state->values = context->values;
    state->nulls = context->nulls;
    getTypeBinaryInputInfo(TupleDescAttr(context->desc, index)->atttypid,
            &in_func_oid, &context->typioparams[index]);
    fmgr_info(in_func_oid, &state->conv_function);
    return state;
}

void consume_binary(char* buf, int len, formatter_context* context)
{
    if (context->desc->natts != 1 || TupleDescAttr(context->desc, 0)->atttypid != BYTEAOID)
        elog(ERROR, "consume_binary: only support single bytea column");
    format_binary_state *state = build_binary_state(context);
    unpack_binary(buf, len, state);
}
