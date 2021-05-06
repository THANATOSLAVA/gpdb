#include "postgres.h"
#include "utils/guc.h"

static bool gpload_prefer_custom_text = false;
/* Add guc for gpload to enable switch to text_in custom format */
void
_PG_init(void)
{
        /* Define custom GUC variables */
        DefineCustomBoolVariable("dataflow.prefer_custom_text",
                        gettext_noop("Enable gpload switching from gpdb6 text format into gpdb5 text format."),
                        NULL,
                        &gpload_prefer_custom_text,
                        false,
                        PGC_USERSET,
                        0,
                        NULL,
                        NULL,
                        NULL);
}

