#include "gpfmt_multi_container.h"

#include "funcapi.h"
#include "access/formatter.h"
#include "nodes/makefuncs.h"
#include "parser/parse_func.h"
#include "utils/lsyscache.h"

#define FORMATTER_GET_BAD_ROW_DATA_LEN(fcinfo) (((FormatterData*) fcinfo->context)->fmt_badrow_len)

/*
 * lookupCustomFormatter
 *
 * Given a formatter name find the oid of the UDF.
 * Custom formatter is required to have zero arguments
 * and returns record.
 *
 */
static Oid
lookupCustomFormatter(char *formatter_name)
{
    List *funcname = NIL;
    Oid procOid = InvalidOid;
    Oid argList[1];
    Oid returnOid;

    funcname = lappend(funcname, makeString(formatter_name));
    returnOid = RECORDOID;
    procOid = LookupFuncName(funcname, 0, argList, true);

    if (!OidIsValid(procOid))
        ereport(ERROR,
                (errcode(ERRCODE_UNDEFINED_FUNCTION),
                 errmsg("formatter function \"%s\" was not found", formatter_name),
                 errhint("Create it with CREATE FUNCTION.")));

    /* check return type matches */
    if (get_func_rettype(procOid) != returnOid)
        ereport(ERROR,
                (errcode(ERRCODE_INVALID_OBJECT_DEFINITION),
                 errmsg("formatter function \"%s\" has an incorrect return type",
                        formatter_name)));

    /* check allowed volatility */
    if (func_volatile(procOid) != PROVOLATILE_STABLE)
        ereport(ERROR,
                (errcode(ERRCODE_INVALID_FUNCTION_DEFINITION),
                 errmsg("formatter function %s is not declared STABLE",
                        formatter_name)));

    return procOid;
}

typedef struct
{
    FmgrInfo formatter_func;
    List *formatter_params;
    void *user_data;
} custom_formatter_state;

static custom_formatter_state*
build_custom_formatter_state(formatter_context *context)
{
    /* Expect 2 or more parameter
     * 0: num columns
     * 1: formatter name
     * 2~: formatter params
     */
    if (context->parameter_count < 2)
    {
        elog(ERROR, "Invalid parameter count, expect more than 1");
    }

    custom_formatter_state *ctx = palloc0(sizeof(custom_formatter_state));
    if (strcmp(context->parameters[1].key, "func_name") != 0)
    {
        elog(ERROR, "Need func_name");
    }
    char *custom_formatter_name = context->parameters[1].value;
    Oid procOid = lookupCustomFormatter(custom_formatter_name);
    fmgr_info(procOid, &ctx->formatter_func);

    List *l = NIL;
    if (context->parameter_count > 2)
    {
        /* parameters */
        for (int i = 2; i < context->parameter_count; i++)  
        {
            const char* key = context->parameters[i].key;
            const char* value = context->parameters[i].value;
#if GP_VERSION_NUM >= 70000
            l = lappend(l, makeDefElem(pstrdup(key), (Node *) makeString(pstrdup(value)), -1));
#else
            l = lappend(l, makeDefElem(pstrdup(key), (Node *) makeString(pstrdup(value))));
#endif
        }
    }
    ctx->formatter_params = l;
    ctx->user_data = NULL;

    return ctx;
}

/* custom format. convert tuple using user formatter */
int
consume_custom(char *buf, int len, formatter_context *context)
{
    /* We are already in per row memory context here, but custom formatter is
     * supposed to be in a long live context when entered first. */

    MemoryContext per_row_ctx = MemoryContextSwitchTo(context->formatter_context);
    custom_formatter_state *state = context->user_data;
    if (state == NULL)
    {
        state = build_custom_formatter_state(context);
        context->user_data = state;
    }

#if GP_VERSION_NUM >= 70000
    LOCAL_FCINFO(fcinfo, 1);
#else
    FunctionCallInfoData fcinfo_data;
    FunctionCallInfoData *fcinfo = &fcinfo_data;
#endif

    FormatterData formatter;
    memset(&formatter, 0, sizeof(formatter));
    formatter.type = T_FormatterData;
    formatter.fmt_tupDesc = context->desc;
    formatter.fmt_args = state->formatter_params;
    formatter.fmt_conv_funcs = context->conv_functions;
    formatter.fmt_typioparams = context->typioparams;
    formatter.fmt_perrow_ctx = per_row_ctx;
    formatter.fmt_databuf.data = buf;
    formatter.fmt_databuf.len = len;
    formatter.fmt_databuf.maxlen = len;
    formatter.fmt_databuf.cursor = 0;
    formatter.fmt_user_ctx = state->user_data;

    InitFunctionCallInfoData(/* FunctionCallInfoData */ *fcinfo,
                             /* FmgrInfo */ &state->formatter_func,
                             /* nArgs */ 0,
#if GP_VERSION_NUM >= 60000
                             /* collation */ InvalidOid,
#endif
                             /* Call Context */ (Node *)&formatter,
                             /* ResultSetInfo */ NULL);
    PG_TRY();
    {
        (void)FunctionCallInvoke(fcinfo);
    }
    PG_CATCH();
    {
        /* Just save the user data here in case, outer block will handle error */
        state->user_data = formatter.fmt_user_ctx;
        context->forware_size = FORMATTER_GET_BAD_ROW_DATA_LEN(fcinfo);
        PG_RE_THROW();
    }
    PG_END_TRY();

    state->user_data = formatter.fmt_user_ctx;
    /* We already provide the whole kafka key/value message to formatter, if it still wants
     * more data, this message is incomplete;
     */
    if (formatter.fmt_notification == FMT_NEED_MORE_DATA)
    {
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("no more data can be provided to custom formatter")));
    }
    HeapTuple tup = formatter.fmt_tuple;
    heap_deform_tuple(tup, context->desc, context->values, context->nulls);
    MemoryContextSwitchTo(per_row_ctx);

    return formatter.fmt_databuf.cursor == 0 ? len : formatter.fmt_databuf.cursor;
}
