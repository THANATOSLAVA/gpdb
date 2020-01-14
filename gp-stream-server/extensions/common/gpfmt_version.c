#include "postgres.h"

#include "fmgr.h"
#include "funcapi.h"
#include "utils/builtins.h"

PG_MODULE_MAGIC;
PG_FUNCTION_INFO_V1(gpfmt_version);

/*
 * Returns GPSS version currently in use.
 */
Datum
gpfmt_version(PG_FUNCTION_ARGS)
{
#ifdef GPFMT_VERSION
       PG_RETURN_TEXT_P(cstring_to_text(GPFMT_VERSION));
#else
       PG_RETURN_TEXT_P(cstring_to_text("unknown"));
#endif
}
