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
    uint16 flags; // See "components" const variable below.
    uint32 length;
} multi_container_message_header;

#define IS_MULTI_CONTAINER_MESSAGE(x) ((x->magic) == MULTI_CONTAINER_MESSAGE_HEADER_MAGIC)

#define FORMATTER_GET_BAD_ROW_DATA_LEN(fcinfo) (((FormatterData*) fcinfo->context)->fmt_badrow_len)

typedef multi_container_message_header multi_container_component_header;

/*
 * Wire format
 * 2 bytes magic: FK
 * 2 bytes flags
 * 4 bytes length of whole row
 * component(key)
 * compoennt(value)
 * 
 * Every component is optional, but must appear in key,value order.
 * This is the same order in server/format/multi_format_container.go
 * 
 * compoenet format
 * 2 bytes magic
 * 2 bytes flags(not used)
 * 4 bytes length of this component payload
 * component payload
 * 
 * total_len = sum(component.length) + 8 * num_component
 * 
 * 
 * To add another data source, add one entry in the components array.
 * 
 */

typedef struct component_info {
    const char* prefix; // Option prefix of this component
    int prefix_length; // string length of prefix
    uint16 has_component_mask; // Correspond to has_XXX flag.
} component_info;

const component_info components[] =
{
    { "key_", 4, 1 << 1 }, // key using bit 1
    { "value_", 6, 1 << 0 }, // value using bit 0
    { "meta_", 5, 1 << 2 }
};

const int num_components = sizeof(components) / sizeof(component_info);

typedef struct format_state_component {
    int columns;
    int parameter_count;
    formatter_parameter* parameters;
    void* user_data; // Set by individual format handler.
    int component_size;     // The component's total size.
    int component_offset;   // The component's current read position.
    size_t message_len;
    uint16 magic;
    uint16 flags;
} format_state_component;

static void init_state_component(format_state_component* sc)
{
    sc->columns = 0;
    sc->parameter_count = 0;
    sc->parameters = NULL;
    sc->user_data = NULL;
    sc->component_size = -1;
    sc->component_offset = 0;
    sc->message_len = 0;
    sc->magic = 0;
    sc->flags = 0;
}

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
    context->columns = 0;
    context->forware_size = 0;
}
/* Create an array of format_state_component to record information
 * about each data source.
 */
static format_state_component*
build_container_state(FunctionCallInfo fcinfo)
{
    void* p = palloc(sizeof(format_state_component) * num_components);
    format_state_component* states = (format_state_component*)p;
    for (int i = 0; i < num_components; i++)
    {
        init_state_component(states + i);
    }

    /* First count how many parameters for each components */
    int nargs = FORMATTER_GET_NUM_ARGS(fcinfo);
    for (int i = 1; i <= nargs; i++)
    {
        char* key = FORMATTER_GET_NTH_ARG_KEY(fcinfo, i);
        for (int n = 0; n < num_components; n++)
        {
            const component_info* info = components + n;
            if (strncmp(key, info->prefix, info->prefix_length) == 0)
            {
                states[n].parameter_count++;
                break;
            }
        }
    }

    /* Allocate space for parameters of each component */
    for (int n = 0; n < num_components; n++)
    {
        states[n].parameters = palloc(sizeof(formatter_parameter) * states[n].parameter_count);

        /* Reset count to zero. This is used when fill parameter values below.
         * It's incremented for each parameter and at the end should reach the same value.
         */ 
        states[n].parameter_count = 0;
    }

    /* Fill parameters values */
    for (int i = 1; i <= nargs; i++)
    {
        char* key = FORMATTER_GET_NTH_ARG_KEY(fcinfo, i);
        char* value = FORMATTER_GET_NTH_ARG_VAL(fcinfo, i);
        for (int n = 0; n < num_components; n++)
        {
            const component_info* info = components + n;
            if (strncmp(key, info->prefix, info->prefix_length) == 0)
            {
                /* Skip the prefix for this component */
                key += info->prefix_length;

                /* XXX_columns is a unique component option, which defines number
                 * of columns this data source has. In single format scenario we
                 * can get it from catalog because it will use the whole table.
                 */
                if (strcmp(key, "columns") == 0)
                {
                    if (sscanf(value, "%d", &states[n].columns) != 1)
                    {
                        elog(ERROR, "Invalid value for %scolumns: %s", info->prefix, value);
                    }
                }

                /* states[n].parameter_count keeps track of how many parameter we filled so far. */
                int count = states[n].parameter_count;
                states[n].parameters[count].key = key;
                states[n].parameters[count].value = value;
                states[n].parameter_count = count + 1;
                break;
            }
        }
    }

    if (states[0].columns == 0 && states[1].columns == 0)
    {
        elog(ERROR, "Must specify either key_columns or value_columns");
    }

    /* Test if columns of all components match external table columns. */
    TupleDesc desc = FORMATTER_GET_TUPDESC(fcinfo);
    int columns = 0;
    for (int n = 0; n < num_components; n++)
    {
        columns += states[n].columns;
    }
    if (columns != desc->natts)
    {
        elog(ERROR, "Column number mismtach, expected %d, got %d",
            desc->natts, columns);
    }

    return states;
}

static int
consume_component(multi_container_component_header* header, char* buf, formatter_context* context)
{
    int result = header->length;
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
        case CUSTOM_MESSAGE_HEADER_MAGIC:
            result = consume_custom(buf, header->length, context);
            break;
        case AVRO_MESSAGE_HEADER_MAGIC:
        case AVRO_STANDALONE_SCHEMA_MESSAGE_HEADER_MAGIC:
            consume_avro(buf, header->length, context, header->magic);
            break;
        default:
            ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE),
                            errmsg("unknown formatter magic 0x%x", header->magic)));
            break;
    }
    return result;
}

Datum
multi_container_import(PG_FUNCTION_ARGS)
{
    char*       data_buf;
    HeapTuple   tuple;
    size_t      data_cur;
    size_t      data_len;
    int         ncolumns;
    TupleDesc   desc;
    Datum*      values;
    bool*       nulls;

    formatter_context context;
    FmgrInfo* conv_functions;
    Oid* typioparams;
    MemoryContext per_row_context, old_context;

    init_formatter_context(&context);

    /* Must be called via the external table format manager */
    if (!CALLED_AS_FORMATTER(fcinfo))
    {
        elog(ERROR, "multi_container_import: not called by format manager");
    }

    format_state_component* states = (format_state_component*)FORMATTER_GET_USER_CTX(fcinfo);
    if (states == NULL)
    {
        states = build_container_state(fcinfo);
        FORMATTER_SET_USER_CTX(fcinfo, states);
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

    bool read_chunk_header = true;
    char* msgbuf = data_buf;
    for (int n = 0; n < num_components; n++)
    {
        if (states[n].component_offset != states[n].component_size && states[n].component_offset != 0)
        {
            read_chunk_header = false;
            break;
        }
    }

    // Read the new chunk header
    if (read_chunk_header)
    {
        // This is the chunk header.
        multi_container_message_header* header = (multi_container_message_header*)data_buf;

        if (!IS_MULTI_CONTAINER_MESSAGE(header))
        {
            FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf, sizeof(multi_container_message_header) + header->length); /* Skip the whole message */
            ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Not a valid multi container message")));
        }

        size_t payload_len = header->length;

        if (payload_len == 0)
        {
            FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf, sizeof(multi_container_message_header)); /* Skip 8 bytes */
            ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Zero length multi container data")));
        }

        if (data_len < payload_len + sizeof(multi_container_message_header))
        {
            FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);
        }

        msgbuf += sizeof(multi_container_message_header);
        data_cur += sizeof(multi_container_message_header);
        for (int n = 0; n < num_components; n++)
        {
            states[n].component_size = -1;
            states[n].component_offset = 0;
            states[n].message_len = sizeof(multi_container_message_header) + header->length;
            states[n].flags = header->flags;
        }
    }

    per_row_context = FORMATTER_GET_PER_ROW_MEM_CTX(fcinfo);
    old_context = MemoryContextSwitchTo(per_row_context);

    desc = FORMATTER_GET_TUPDESC(fcinfo);

    conv_functions = FORMATTER_GET_CONVERSION_FUNCS(fcinfo);
    typioparams = FORMATTER_GET_TYPIOPARAMS(fcinfo);
    context.formatter_context = old_context;

    ncolumns = desc->natts;
    values = palloc0(sizeof(Datum) * ncolumns);
    nulls = palloc0(sizeof(bool) * ncolumns);
    /* Set nulls as true by default, it will be overridden if not null. */
    for (int i = 0; i < ncolumns; i++) {
        nulls[i] = true;
    }

    context.values = values;
    context.nulls = nulls;

    int column_offset = 0;
    for (int n = 0; n < num_components; n++)
    {
        if (states[n].flags & components[n].has_component_mask)
        {
            // When the component have process successfully.
            // key and value message size is not match.
            // This is a case of a key with multiple values.
            if (states[n].component_offset == states[n].component_size)
            {
                int remains = 0;
                for (int i = 0; i < num_components; i++)
                {
                    // skip the unused component.
                    if (states[i].component_size != -1)
                    {
                        remains += (states[i].component_size - states[i].component_offset);
                        states[i].component_size = -1;
                        states[i].component_offset = 0;
                    }
                }

                FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf, remains); /* Skip the remain message */
                ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Current mode is not supported")));
            }

            context.columns = states[n].columns;
            context.user_data = states[n].user_data;
            context.parameter_count = states[n].parameter_count;
            context.parameters = states[n].parameters;

            /* Each component uses only part of the whole table.
             * Adjust structures according to number of used columns so far. */
#if GP_VERSION_NUM >= 70000
            // FIXME: Need a proper way to this
            Form_pg_attribute attrs[states[n].columns];
            for (int i = 0; i < states[n].columns; i++) {
                attrs[i] = &desc->attrs[column_offset+i];
            }
            context.desc = CreateTupleDesc(states[n].columns, attrs);
#else
            context.desc = CreateTupleDesc(states[n].columns, false, desc->attrs + column_offset);
#endif
            context.values = values + column_offset;
            context.nulls = nulls + column_offset;
            context.conv_functions = conv_functions + column_offset;
            context.typioparams = typioparams + column_offset;

            // /* Start consuming component payload. */

            // setting the current component's data size.
            multi_container_component_header component_header;
            if (states[n].component_offset == 0)
            {
                /* Start consuming component payload. */
                component_header = *((multi_container_component_header*)msgbuf);
                msgbuf += sizeof(multi_container_component_header);
                data_cur += sizeof(multi_container_component_header);

                states[n].magic = component_header.magic;
                states[n].component_size = component_header.length;
            } else
            {
                component_header.length = states[n].component_size - states[n].component_offset;
                component_header.magic = states[n].magic;
            }

            int consumed_size = 0;
            PG_TRY();
            {
                consumed_size = consume_component(&component_header, msgbuf, &context);
            }
            PG_CATCH();
            {
                states[n].user_data = context.user_data;
                if (ERRCODE_TO_CATEGORY(elog_geterrcode()) == ERRCODE_DATA_EXCEPTION)
                {
                    // not key-only and value-only
                    if (((states[n].flags != 1 && states[n].flags != 2) || context.forware_size == 0))
                    {
                        for (int i = 0; i < num_components; i++)
                        {
                            states[i].component_size = -1;
                            states[i].component_offset = 0;
                        }
                        FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf, states[n].message_len); /* Skip the whole message */
                    } else
                    {
                        states[n].component_offset += context.forware_size;
                        FORMATTER_SET_DATACURSOR(fcinfo, data_cur);
                        /* Data error happen in component, treat it as error and skip the error message */
                        FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf, context.forware_size);
                    }
                }

                /* Rethrow for all error types, let outer block in external table handle */
                PG_RE_THROW();
            }
            PG_END_TRY();

            msgbuf += consumed_size;
            data_cur += consumed_size;
            states[n].component_offset += consumed_size;

            /* Save user data */
            states[n].user_data = context.user_data;
        }

        /* Advance used column counter. A multi format packet can have empty data sources.
         * This results in NULL values in the corresponding external table columns.
         */
        column_offset += states[n].columns;
    }

    FORMATTER_SET_DATACURSOR(fcinfo, data_cur);

    /* heap_form_tuple must use upper level MemoryContext */
    MemoryContextSwitchTo(old_context);

    /* Every component has filled some columns and finally we get the whole tuple. */
    tuple = heap_form_tuple(desc, values, nulls);

    FORMATTER_SET_TUPLE(fcinfo, tuple);
    FORMATTER_RETURN_TUPLE(tuple);
}

void fcinfo_to_formatter_context(FunctionCallInfo fcinfo, formatter_context* context)
{
    init_formatter_context(context);
    context->desc = FORMATTER_GET_TUPDESC(fcinfo);
    context->columns = context->desc->natts;
    context->conv_functions = FORMATTER_GET_CONVERSION_FUNCS(fcinfo);
    context->typioparams = FORMATTER_GET_TYPIOPARAMS(fcinfo);

    int nargs = FORMATTER_GET_NUM_ARGS(fcinfo);
    context->parameter_count = nargs;
    context->parameters = palloc(sizeof(formatter_parameter) * nargs);
    for (int i = 0; i < nargs; i++)
    {
        /* FORMATTER_GET_NTH_ARG_KEY expects index starts from 1 */
        context->parameters[i].key = FORMATTER_GET_NTH_ARG_KEY(fcinfo, i + 1);
        context->parameters[i].value = FORMATTER_GET_NTH_ARG_VAL(fcinfo, i + 1);
    }

    context->formatter_context = CurrentMemoryContext;
    context->values = (Datum*)palloc(sizeof(Datum) * context->columns);
    context->nulls = (bool*)palloc(sizeof(bool) * context->columns);
}
