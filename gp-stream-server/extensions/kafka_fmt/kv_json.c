#include "gpfmt_kafka.h"

#include "utils/jsonapi.h"

/* the null action object used for pure validation */
static JsonSemAction nullSemAction =
{
	NULL, NULL, NULL, NULL, NULL,
	NULL, NULL, NULL, NULL, NULL
};

static Datum
json_conv(void* data, int len)
{
	text	   *result = cstring_to_text_with_len(data, len);
	JsonLexContext *lex;

	/* validate it */
	lex = makeJsonLexContext(result, false);
	pg_parse_json(lex, &nullSemAction);

	/* Internal representation is the same as text, for now */
	PG_RETURN_TEXT_P(result);
}

void consume_json(char* buf, int len, formatter_context* context)
{
    if (context->desc->natts != 1 || context->desc->attrs[0]->atttypid != JSONOID)
        elog(ERROR, "json_import: only support single json column");

    int index = 0;  //only one column for json

    context->values[index] = json_conv(buf, len);
    context->nulls[index] = false;
}