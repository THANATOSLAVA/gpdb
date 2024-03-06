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
    uint16 flags; /* See "components" const variable below. */
    uint32 length;
} multi_container_message_header;

#define IS_MULTI_CONTAINER_MESSAGE(x) ((x->magic) == MULTI_CONTAINER_MESSAGE_HEADER_MAGIC)

#define FORMATTER_GET_BAD_ROW_DATA_LEN(fcinfo) (((FormatterData*) fcinfo->context)->fmt_badrow_len)

#define MESSAGE_HEADER_SIZE sizeof(multi_container_message_header)

#define COMPONENT_HEADER_SIZE sizeof(multi_container_component_header)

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
    const char* prefix; /* Option prefix of this component. */
    int prefix_length; /* string length of prefix */
    uint16 has_component_mask; /* Correspond to has_XXX flag.*/
} component_info;

const component_info components[] =
{
    { "key_", 4, 1 << 1 }, /* key using bit 1 */
    { "value_", 6, 1 << 0 }, /* value using bit 0 */
    { "meta_", 5, 1 << 2 },
    { "header_", 7, 1 << 3 }
};

const int num_components = sizeof(components) / sizeof(component_info);

typedef struct format_state_component {
    int columns;
    int parameter_count;
    formatter_parameter* parameters;
    void* user_data;        /* Set by individual format handler. */
    int component_size;     /* The component's total size. */
    int component_offset;   /* The component's current read position. */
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
/*
 * Create an array of format_state_component to record information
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

        /*
         * Reset count to zero. This is used when fill parameter values below.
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

                /*
                 * XXX_columns is a unique component option, which defines number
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

static inline bool 
is_binary_message(multi_container_component_header component_header)
{
    return component_header.magic == BINARY_MESSAGE_HEADER_MAGIC;
}

/* Check if the header needs to be read. */
bool is_message_processed(format_state_component* states)
{
    bool message_processed_finished = true;
    for (int n = 0; n < num_components; n++)
    {
        if (states[n].component_offset != states[n].component_size &&
            states[n].component_offset != 0)
        {
            message_processed_finished = false;
            break;
        }
    }
    return message_processed_finished;
}

void reset_component_info(format_state_component* states)
{
    for (int i = 0; i < num_components; i++)
    {
        /* Skip the unused component. */
        if (states[i].component_size != -1)
        {
            states[i].component_size = -1;
            states[i].component_offset = 0;
        }
    }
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
    char*       msgbuf;     /* Used to record the current position of the processing data message. */

    formatter_context context;
    FmgrInfo* conv_functions;
    Oid* typioparams;
    MemoryContext per_row_context, old_context;
    int external_encoding;
    FmgrInfo *enc_conversion_proc;
    bool need_read_header;      /* Check is need to read the message header. */
    bool need_recycle = false;  /* Check if the encoded data needs to be recycled. */

    init_formatter_context(&context);

    /* Must be called via the external table format manager. */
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

    external_encoding =  FORMATTER_GET_EXTENCODING(fcinfo);
    enc_conversion_proc = ((FormatterData*) fcinfo->context)->fmt_conversion_proc;

    /* get our input data buf and number of valid bytes in it */
    data_buf = FORMATTER_GET_DATABUF(fcinfo); /* only as read-only data which is received */
    data_len = FORMATTER_GET_DATALEN(fcinfo);
    data_cur = FORMATTER_GET_DATACURSOR(fcinfo);

    /* Just want to move the complete message. */
    data_buf += data_cur;
    
    msgbuf = data_buf;
    need_read_header = is_message_processed(states);

    /* Read the new chunk header */
    if (need_read_header)
    {
        data_len -= data_cur;

        /* 8 bytes header */
        if (data_len < MESSAGE_HEADER_SIZE)
        {
            FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);
        }

        /* This is the chunk header. */
        multi_container_message_header* header = (multi_container_message_header*)data_buf;

        if (!IS_MULTI_CONTAINER_MESSAGE(header))
        {
            /* Skip the whole message */
            FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf, MESSAGE_HEADER_SIZE + header->length);
            ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Not a valid multi container message")));
        }

        size_t payload_len = header->length;

        if (payload_len == 0)
        {
            /* Skip 8 bytes */
            FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf, MESSAGE_HEADER_SIZE);
            ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Zero length multi container data")));
        }

        if (data_len < payload_len + MESSAGE_HEADER_SIZE)
        {
            FORMATTER_RETURN_NOTIFICATION(fcinfo, FMT_NEED_MORE_DATA);
        }

        for (int n = 0; n < num_components; n++)
        {
            states[n].component_size = -1;
            states[n].component_offset = 0;
            states[n].message_len = MESSAGE_HEADER_SIZE + header->length;
            states[n].flags = header->flags;
        }
    }

    /* Move over the message header. */
    if (need_read_header || external_encoding != GetDatabaseEncoding())
    {
        msgbuf += MESSAGE_HEADER_SIZE;
    }

    /* Used to record actual component number. */
    int components_num = 0;
    for (int n = 0; n < num_components; n++)
    {
        if (states[n].flags & components[n].has_component_mask)
        {
            components_num += 1;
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
    int whole_message_len = 0;
    for (int n = 0; n < num_components; n++)
    {
        if (states[n].flags & components[n].has_component_mask)
        {
            whole_message_len = states[n].message_len;

            context.columns = states[n].columns;
            context.user_data = states[n].user_data;
            context.parameter_count = states[n].parameter_count;
            context.parameters = states[n].parameters;

            /*
             * Each component uses only part of the whole table.
             * Adjust structures according to number of used columns so far.
             */
#if GP_VERSION_NUM >= 70000
            /* FIXME: Need a proper way to this */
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

            char* encoded;
            char* input = NULL;
            uint32 component_length = 0;
            multi_container_component_header component_header;
            if (states[n].component_offset == 0)
            {
                /* Need to read component header from current data. */
                component_header = *((multi_container_component_header*)msgbuf);

                msgbuf += COMPONENT_HEADER_SIZE;
                states[n].magic = component_header.magic;
                if (external_encoding == GetDatabaseEncoding() ||
                    is_binary_message(component_header))
                {
                    input = msgbuf;
                    component_length = component_header.length;
                    states[n].component_size = component_header.length;
                }
                else
                {
                    /*
                     * Only transcode the data part of each segment, avoid transcoding the header.
                     * In order to prevent the length from changing between different encodings, the length needs to be reset.
                     * +----+----+--------------+----+-------------+
                     * |MCMH|MCCH|     data     |MCCH|    data     |
                     * +----+----+--------------+----+-------------+
                     *           ^
                     *        msgbuf
                     */
                    encoded = pg_custom_to_server(msgbuf,
                                                  component_header.length,
                                                  external_encoding,
                                                  enc_conversion_proc);
                    if (encoded != msgbuf)
                    {
                        need_recycle = true;
                    }

                    component_length = component_header.length;
                    input = encoded;
                    component_header.length = strlen(input);
                    states[n].component_size = strlen(input);
                }
            }
            else
            {
                /* Only data with multiple keys or values can arrive here. */
                component_header.magic = states[n].magic;

                if (external_encoding != GetDatabaseEncoding() &&
                    !is_binary_message(component_header))
                {
                    /*
                     * Since message_len includes message header and component header, both need to be removed.
                     * (component_size is the encoded length)
                     */
                    component_length = states[n].message_len - MESSAGE_HEADER_SIZE -  COMPONENT_HEADER_SIZE;

                    /* Skip the component header */
                    msgbuf += COMPONENT_HEADER_SIZE;
                    
                    /* Recode for real message data. */
                    encoded = pg_custom_to_server(msgbuf,
                                                  component_length,
                                                  external_encoding,
                                                  enc_conversion_proc);

                    if (encoded != msgbuf)
                    {
                        need_recycle = true;
                    }

                    /* Relocate to unprocessed data location. */
                    input = encoded + states[n].component_offset;
                }
                else
                {
                    input = msgbuf;
                    component_length = states[n].component_size;
                }

                /* setting the current component's data size. */
                component_header.length = states[n].component_size - states[n].component_offset;
            }

            int consumed_size = 0;
            PG_TRY();
            {
                consumed_size = consume_component(&component_header, input, &context);
            }
            PG_CATCH();
            {
                states[n].user_data = context.user_data;
                if (ERRCODE_TO_CATEGORY(elog_geterrcode()) == ERRCODE_DATA_EXCEPTION)
                {
                    /*
                     * The following three cases will move backward a whole data segment:
                     * 1. the message contains multiple components.
                     * 2. the formatter flag is invalid.
                     * 3. data length will change due to encoding.
                     */
                    if (components_num > 1 || context.forware_size == 0 ||
                        external_encoding != GetDatabaseEncoding())
                    {
                        reset_component_info(states);
                        /* Skip the whole message */
                        FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf, whole_message_len);
                    }
                    else
                    {
                        /* Skip the error message */
                        states[n].component_offset += context.forware_size;

                        /* Save the current data cursor */
                        data_cur += (msgbuf - data_buf);
                        FORMATTER_SET_DATACURSOR(fcinfo, data_cur);

                        /* Data error happen in component, treat it as error and skip the error message */
                        FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf, context.forware_size);
                    }
                }

                /* Rethrow for all error types, let outer block in external table handle */
                PG_RE_THROW();
            }
            PG_END_TRY();

            /* The message really needs to be recycled. */
            if (need_recycle)
            {
                pfree(encoded);
            }

            /* Jump to the next component position. */
            if (external_encoding != GetDatabaseEncoding())
            {
                /*
                 * Computing offsets is only required for multiple components.
                 * Because the cursor that needs to be moved in entirety, no deltas need to be computed.
                 */
                if (components_num > 1)
                {
                    msgbuf += component_length;
                }
            }
            else
            {
                if (components_num > 1)
                {
                    msgbuf += component_length;
                }
                else
                {
                    msgbuf += consumed_size;
                }
            }
            
            states[n].component_offset += consumed_size;

            /* Save user data */
            states[n].user_data = context.user_data;
        }

        /*
         * Advance used column counter. A multi format packet can have empty data sources.
         * This results in NULL values in the corresponding external table columns.
         */
        column_offset += states[n].columns;
    }

    /*
     * If the message is encoded, move the data cursor as a whole.
     * Otherwise, move one processed offset at a time.
     */
    bool message_processed = is_message_processed(states);
    if (external_encoding == GetDatabaseEncoding())
    {
        data_cur += (msgbuf - data_buf);
    }
    else
    {
        /*
         * For example, the following case:
         * 
         * We need skip the processed complete data segment to the position of the cursor.
         * 
         * +----+----+----------------+----+----+----------------+----+----+--------------+
         * |MCMH|MCCH| processed data |MCMH|MCCH| processed data |MCMH|MCCH|     data     |
         * +----+----+----------------+----+----+----------------+----+----+--------------+
         *                            ^                          ^
         *                        data_cur   ------------->   data_cur
         */
        if (message_processed)
        {
            data_cur += whole_message_len;
        }
    }

    /* For: multiple keys one value, one key multiple values and multiple keys multiple values. */
    if (!message_processed && components_num > 1)
    {
        FORMATTER_SET_BAD_ROW_DATA(fcinfo, data_buf, whole_message_len);
        reset_component_info(states);
        ereport(ERROR, (errcode(ERRCODE_INVALID_PARAMETER_VALUE), errmsg("Current mode is not supported")));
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
